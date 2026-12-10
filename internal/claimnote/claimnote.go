// Package claimnote remembers which Claude Code session claimed a board, so
// that what such a session says at the end of a turn can be told from what
// every other session on the machine says.
//
// The notes lie in one file beside the configuration, per account and board.
// An account is a profile, or a host where no profile stands for the account.
// A board has one note per account, as it has one coordinator per account: a
// later claim replaces the note of an earlier one. A note names the token the
// claim was made with, by a digest and never by the token, so that it stands
// for that token alone whatever the account is called later. Beside the
// session a note keeps the name the session coordinates the board under, so
// that the session can say who it is where Minka asks, and never says who
// another session is. It keeps a digest of the text mirrored last, so that a turn that
// ended without a new text does not mirror the previous one again, and the
// identifier of a text on its way, so that sending it again is the same entry.
package claimnote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/flownative/minka-cli/internal/localfile"
)

// File is the notes as they lie on disk.
type File struct {
	Accounts map[string]map[string]*Note `json:"accounts"` // account, board
}

// Note is the session that claimed a board last, and what was mirrored for it.
type Note struct {
	Session string `json:"session"`

	// Name is the name the session coordinates the board under, as its claim
	// sent it; empty in a note from before names were kept.
	Name string `json:"name,omitempty"`

	// Reader names the token the claim was made with, without the token.
	Reader  string    `json:"reader"`
	NotedAt time.Time `json:"notedAt"`

	// Mirrored is the digest of the text mirrored last for this session, empty
	// where none was.
	Mirrored   string    `json:"mirrored,omitempty"`
	MirroredAt time.Time `json:"mirroredAt,omitzero"`

	// Sending is the text that went out last without an answer that it
	// arrived, nil where the last one arrived.
	Sending *Attempt `json:"sending,omitempty"`

	// Wrote says that the session wrote into the console itself since the
	// end of its last turn, so that the turn has had its say there.
	Wrote bool `json:"wrote,omitempty"`
}

// Attempt is a text on its way: its digest, and the identifier it is sent
// with every time it is sent.
type Attempt struct {
	Digest        string `json:"digest"`
	ClientEntryID string `json:"clientEntryId"`
}

// ErrNoNote means that the note a session wanted to write into is not its
// own any more.
var ErrNoNote = errors.New("the claim is not noted for this session any more")

// Claim is a note together with the account and the board it stands for.
type Claim struct {
	Account string
	Board   string
	Note    Note
}

// ErrUnreadable means that the file is there but holds no notes this package
// can read. Keep writes such a file anew.
var ErrUnreadable = errors.New("the notes cannot be read")

// Path is where the notes lie: beside the configuration file, so that they
// belong to the machine and not to the directory a command was started in.
func Path(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), "console-claims.json")
}

// Untouched says that no claim was ever noted on this machine. It is what the
// end of a turn asks first, so that the common case costs one look at the
// directory.
func Untouched(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// Of are the boards a session's claims are noted for, sorted by account and
// board. It takes no lock: the file is only ever replaced whole.
func Of(path, session string) ([]Claim, error) {
	file, err := read(path)
	if err != nil {
		return nil, err
	}
	var claims []Claim
	for account, boards := range file.Accounts {
		for board, note := range boards {
			if note != nil && note.Session == session {
				claims = append(claims, Claim{Account: account, Board: board, Note: *note})
			}
		}
	}
	slices.SortFunc(claims, func(a, b Claim) int {
		return strings.Compare(a.Account+"\x00"+a.Board, b.Account+"\x00"+b.Board)
	})
	return claims, nil
}

// For is the note of an account and a board, whichever session it names, and
// whether there is one. It takes no lock: the file is only ever replaced
// whole.
func For(path, account, board string) (Note, bool, error) {
	file, err := read(path)
	if err != nil {
		return Note{}, false, err
	}
	note := file.Accounts[account][board]
	if note == nil {
		return Note{}, false, nil
	}
	return *note, true, nil
}

// Keep notes that a session claimed a board for an account under a name and
// with the token reader names, in place of whatever was noted for the account
// and the board before. A claim renewed by the same session with the same token keeps what
// was mirrored for it. A file that cannot be read is written anew: what it
// held is lost either way.
func Keep(ctx context.Context, path, account, board, session, name, reader string, now time.Time) error {
	return change(ctx, path, true, func(file *File) bool {
		boards := file.Accounts[account]
		if boards == nil {
			boards = map[string]*Note{}
			file.Accounts[account] = boards
		}
		if noted := boards[board]; noted != nil && noted.Session == session && noted.Reader == reader {
			noted.Name, noted.NotedAt = name, now.UTC()
			return true
		}
		boards[board] = &Note{Session: session, Name: name, Reader: reader, NotedAt: now.UTC()}
		return true
	})
}

// Forget takes the note of an account and a board out, whichever session it
// names. Where nothing was ever noted it writes nothing.
func Forget(ctx context.Context, path, account, board string) error {
	return forget(ctx, path, account, board, func(*Note) bool { return true })
}

// ForgetOf takes the note of an account and a board out where it still names
// the session, so that a note another session has written meanwhile stays.
func ForgetOf(ctx context.Context, path, account, board, session string) error {
	return forget(ctx, path, account, board, func(note *Note) bool { return note.Session == session })
}

// ForgetBoard takes the notes of a board out for every account, whichever
// sessions they name, and leaves every other board. Where nothing was ever
// noted it writes nothing.
func ForgetBoard(ctx context.Context, path, board string) error {
	if Untouched(path) {
		return nil
	}
	return change(ctx, path, false, func(file *File) bool {
		gone := false
		for account, boards := range file.Accounts {
			if boards[board] == nil {
				continue
			}
			delete(boards, board)
			if len(boards) == 0 {
				delete(file.Accounts, account)
			}
			gone = true
		}
		return gone
	})
}

func forget(ctx context.Context, path, account, board string, meant func(*Note) bool) error {
	if Untouched(path) {
		return nil
	}
	return change(ctx, path, false, func(file *File) bool {
		note := file.Accounts[account][board]
		if note == nil || !meant(note) {
			return false
		}
		delete(file.Accounts[account], board)
		if len(file.Accounts[account]) == 0 {
			delete(file.Accounts, account)
		}
		return true
	})
}

// Wrote marks that a session wrote into the console of a board itself, where
// the note of the board names that session and the token it wrote with, and
// answers whether it did. Anybody else's write marks nothing, and where
// nothing was ever noted nothing is written.
func Wrote(ctx context.Context, path, account, board, session, reader string) (bool, error) {
	if Untouched(path) {
		return false, nil
	}
	marked := false
	err := change(ctx, path, false, func(file *File) bool {
		note := file.Accounts[account][board]
		if note == nil || note.Session != session || note.Reader != reader {
			return false
		}
		marked = true
		if note.Wrote {
			return false
		}
		note.Wrote = true
		return true
	})
	return marked && err == nil, err
}

// TurnEnded takes the mark of Wrote away, where the note still names the
// session: the turn the session wrote in is over, and the next one speaks
// for itself again, whatever it says. What was mirrored last is forgotten
// with the mark, since a turn that was passed over stands between that text
// and the next, which is then no repeat of it. The mirror calls it for every
// board of a coordinator the session wrote into through one of them.
func TurnEnded(ctx context.Context, path, account, board, session string) error {
	return change(ctx, path, false, func(file *File) bool {
		note := file.Accounts[account][board]
		if note == nil || note.Session != session || !note.Wrote && note.Mirrored == "" {
			return false
		}
		note.Wrote, note.Mirrored = false, ""
		return true
	})
}

// Send answers the identifier a text goes out with, and writes it down
// before the text goes: the one the same text was sent with last where that
// try got no answer, else fresh. A text that arrived the first time and was
// answered by nothing is then the same entry when it is sent again, and
// another text is another entry. Where the note is not the session's any
// more it answers ErrNoNote, and nothing is to be sent.
func Send(ctx context.Context, path, account, board, session, digest, fresh string) (string, error) {
	id := ""
	err := change(ctx, path, false, func(file *File) bool {
		note := file.Accounts[account][board]
		if note == nil || note.Session != session {
			return false
		}
		if note.Sending != nil && note.Sending.Digest == digest {
			id = note.Sending.ClientEntryID
			return false
		}
		id = fresh
		note.Sending = &Attempt{Digest: digest, ClientEntryID: fresh}
		return true
	})
	if err == nil && id == "" {
		err = ErrNoNote
	}
	return id, err
}

// Mirrored writes down the digest of the text that was mirrored for a
// session, where the note still names that session.
func Mirrored(ctx context.Context, path, account, board, session, digest string, now time.Time) error {
	return change(ctx, path, false, func(file *File) bool {
		note := file.Accounts[account][board]
		if note == nil || note.Session != session {
			return false
		}
		note.Mirrored, note.MirroredAt, note.Sending = digest, now.UTC(), nil
		return true
	})
}

// change reads the notes under the lock, lets apply change them, and writes
// them where it says it did. It waits for the lock as long as the context
// allows; a holder keeps it for one read and one write of this file and never
// across a request. Only anew writes a file that could not be read.
func change(ctx context.Context, path string, anew bool, apply func(*File) bool) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	held, err := localfile.Acquire(ctx, filepath.Join(dir, "console-claims.lock"))
	if err != nil {
		return err
	}
	defer held.Release()

	file, err := read(path)
	if anew && errors.Is(err, ErrUnreadable) {
		file, err = &File{Accounts: map[string]map[string]*Note{}}, nil
	}
	if err != nil {
		return err
	}
	if !apply(file) {
		return nil
	}
	content, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding the notes: %w", err)
	}
	return localfile.Write(path, ".console-claims-*.json", append(content, '\n'))
}

func read(path string) (*File, error) {
	file := &File{}
	content, err := os.ReadFile(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, fmt.Errorf("reading %s: %w", path, err)
	default:
		if err := json.Unmarshal(content, file); err != nil {
			return nil, fmt.Errorf("reading %s: %w: %w", path, ErrUnreadable, err)
		}
	}
	if file.Accounts == nil {
		file.Accounts = map[string]map[string]*Note{}
	}
	return file, nil
}
