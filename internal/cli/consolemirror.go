package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/flownative/minka-cli/internal/claimnote"
	"github.com/flownative/minka-cli/internal/config"
	"github.com/flownative/minka-cli/internal/work"
	"github.com/spf13/cobra"
)

const (
	// maxConsoleEntryLength is the most characters Minka takes in an entry,
	// counted after a line break of two characters has become one. A closing
	// message that is longer is cut to fit.
	maxConsoleEntryLength = 20000

	// cutMark is what a text that was cut ends in.
	cutMark = "…"

	// mirrorTimeout bounds everything the end of a turn does here: reading
	// the input, reading a transcript, the notes and the request. A session
	// waits for it before it is idle, so an input that never ends or a host
	// that does not answer may hold it up for a moment and no longer.
	mirrorTimeout = 10 * time.Second

	// mirrorGrace is how long the command waits, once its time is up, for
	// what it was doing to say how it ended. A request that ran out of time
	// says so within it; a read that hangs is left behind.
	mirrorGrace = 500 * time.Millisecond

	// neverFails marks a command that exits 0 whatever happens, a mistake in
	// its own command line and a fault of minka included.
	neverFails = "neverFails"

	// claimNoteWait is how long a claim or a release waits for another minka
	// that is writing the notes.
	claimNoteWait = 5 * time.Second

	// maxHookInputBytes bounds what is read of the input of a hook, which
	// carries a closing message of any length among other things.
	maxHookInputBytes = 8 << 20

	// transcriptTail is how much of the end of a transcript is searched for
	// the last text of the assistant.
	transcriptTail = 1 << 20

	mirrorKind = "status"

	// stopEvent is how Claude Code names the end of a turn of the main
	// conversation in the input of a hook.
	stopEvent = "Stop"
)

// claudeSession is the Claude Code session a command was typed in, empty
// where it was typed in none.
func (a *app) claudeSession() string {
	if named := a.getenv(sessionVariable); work.IsSession(named) {
		return named
	}
	return ""
}

func (a *app) claimNotesPath() (string, error) {
	path, err := config.Path(a.getenv)
	if err != nil {
		return "", err
	}
	return claimnote.Path(path), nil
}

// agentKind is how Minka names an agent among the kinds of a person.
const agentKind = "agent"

// noteTheClaim remembers that the Claude Code session of this command claimed
// the board, under which name and with which token, so that the end of its
// turns can be told from every other session's, and so that it can name
// itself when it writes the coordination notes.
//
// Only the claim of an agent is noted. What a session says would go into the
// console of a human as that human's own word, ring their agents at the end
// of every turn, and go on doing so after the claim is gone, since an owner
// writes at any time. Such a claim, and one from outside any session, takes
// the note of the board out: whoever coordinates it now is nobody the end of a
// turn is to be matched with. What it answers are notices: a claim stands
// whether or not it could be noted.
func (a *app) noteTheClaim(s *session, board, name, kind string) []string {
	path, err := a.claimNotesPath()
	if err == nil {
		ctx, cancel := context.WithTimeout(a.ctx, claimNoteWait)
		defer cancel()
		if session := a.claudeSession(); session != "" && kind == agentKind {
			err = claimnote.Keep(ctx, path, s.key, board, session, name, s.reader, a.now())
			if err == nil && a.mirrorIsOn() {
				return []string{mirrorNotice}
			}
		} else {
			err = claimnote.Forget(ctx, path, s.key, board)
		}
	}
	if err != nil {
		return []string{"the claim stands, but this machine could not note which Claude Code session made it, so no closing message of the session is mirrored into the console: " + err.Error()}
	}
	return nil
}

// mirrorNotice tells whoever claims a board from inside a session what
// follows from it, since nothing else would: the mirror needs no step of
// theirs and says nothing when it runs.
const mirrorNotice = "the closing message of each turn of this session is mirrored into the coordinator console of the board as a status; minka config set console.mirror false switches that off"

// mirrorIsOn says whether closing messages are mirrored on this machine. A
// configuration that cannot be read counts as one that says no.
func (a *app) mirrorIsOn() bool {
	_, file, err := a.loadConfig()
	return err == nil && file.Console.Mirrors()
}

// noteTheWrite marks that the Claude Code session of this command wrote into
// the console of a board itself, where it is the session that claimed the
// board. The closing message of the turn is then not mirrored on top of it:
// one voice per turn. What it answers are notices: an entry stands whether
// or not it could be marked.
func (a *app) noteTheWrite(s *session, board string) []string {
	session := a.claudeSession()
	if session == "" {
		return nil
	}
	path, err := a.claimNotesPath()
	if err == nil {
		ctx, cancel := context.WithTimeout(a.ctx, claimNoteWait)
		defer cancel()
		_, err = claimnote.Wrote(ctx, path, s.key, board, session, s.reader)
	}
	if err != nil {
		return []string{"the entry stands, but this machine could not note that the session wrote it, so the closing message of this turn may be mirrored into the console as well: " + err.Error()}
	}
	return nil
}

// forgetTheClaim takes the notes of a board out once the board is released,
// under whatever account they stand. The account a board was claimed with may
// go by another name here than the one it is released with, a profile there
// and a token of the environment here, and a note left behind would send
// every closing message of its session to a board that refuses it. The ID of
// a board belongs to one host, so no other host's board is meant.
func (a *app) forgetTheClaim(board string) []string {
	path, err := a.claimNotesPath()
	if err == nil {
		ctx, cancel := context.WithTimeout(a.ctx, claimNoteWait)
		defer cancel()
		err = claimnote.ForgetBoard(ctx, path, board)
	}
	if err != nil {
		return []string{"the board is released, but the note of the Claude Code session that claimed it could not be taken out on this machine: " + err.Error()}
	}
	return nil
}

// stopHookInput is what Claude Code hands a hook at the end of a turn, as far
// as the mirror reads it.
type stopHookInput struct {
	SessionID            string          `json:"session_id"`
	Event                string          `json:"hook_event_name"`
	AgentID              json.RawMessage `json:"agent_id"`
	LastAssistantMessage *string         `json:"last_assistant_message"`
	TranscriptPath       string          `json:"transcript_path"`
}

// isOfASubagent says whether the hook fired inside a subagent, whose closing
// message is a report to the session that started it and nothing for the
// person behind the console.
func (h stopHookInput) isOfASubagent() bool {
	named := bytes.TrimSpace(h.AgentID)
	return len(named) > 0 && !bytes.Equal(named, []byte("null"))
}

// mirroredBoard is what became of the closing message on one board.
type mirroredBoard struct {
	board    string
	account  string
	mirrored bool
	seq      int
	reason   string
	// forgotten says that the note of the board was taken out, because Minka
	// said there is nothing behind it any more.
	forgotten bool
}

// mirrored is what the end of a turn came to.
type mirrored struct {
	reason  string // why nothing was looked at, empty where the boards say it
	session string
	cut     bool
	removed int
	boards  []mirroredBoard
}

func (m mirrored) any() bool {
	for _, board := range m.boards {
		if board.mirrored {
			return true
		}
	}
	return false
}

func (a *app) newBoardsConsoleMirrorCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "mirror",
		Short: "Write the closing message of a Claude Code turn into the consoles of the boards its session claimed",
		Long: `Writes what a Claude Code session said at the end of a turn into the
coordinator console of every board the session claimed, as an entry of the
kind status. It is made to run as a hook at the end of every turn, which the
mod of 'minka hooks install' does: it reads the input of Claude Code's Stop
hook on stdin, the session from session_id and the text from
last_assistant_message. Only where the input carries no such field at all,
the text is what the assistant wrote since the last prompt and since its last
tool call in the file transcript_path names, which has to be a regular file.

It does so unless the setting console.mirror is false; a person switches it
off for a machine with:

  minka config set console.mirror false

A turn in which the session wrote into the console of a board itself, with
'minka boards console write', mirrors nothing into that console: the turn has
had its say there. The turn after it is mirrored again.

Which session coordinates which board, 'minka boards coordinator claim' notes
on this machine when an agent runs it inside a Claude Code session, per
account and board, with a digest of the token; a later claim of the board
replaces the note, a release removes it. A session without a note mirrors
nothing and asks nothing of Minka, and so does the input of a subagent. An
account that signs in with another token than the one that claimed mirrors
nothing and loses the note. The same text is never mirrored twice in a row
for a session and board, and a text that is sent again goes out with the
identifier it had, so that it is one entry.

A text longer than the 20,000 characters Minka takes is cut and ends in "…".
Control characters other than tabs and line breaks and invisible format
characters, which Minka refuses, are taken out, and a run of joiners or
variation selectors is shortened to its first.

It exits 0 and says nothing unless asked with --json, --quiet or on a
terminal: the end of a turn is no place to fail, and what a hook prints there
Claude Code reads as its answer. That holds for every refusal, for a fault
inside minka, for an interrupt, a termination and a quit signal, and for a
mistake in what follows the name of the command; a flag in front of the name
that minka does not know is refused like on any command. It gives up ten
seconds after it started, on an input that does not end as on a host that
does not answer. Asked, it says in data what it did: mirrored,
reason, session, cut, removedCharacters, and per board boardId, account,
mirrored, seq, reason and noteRemoved. A board whose console is gone, or that
is gone itself, loses its note; a claim that has lapsed keeps it, since the
next wait renews the claim.

` + consoleHelp,
		Example:     `  minka boards console mirror --json < hook-input.json`,
		Args:        requireArgs(),
		Annotations: map[string]string{neverFails: "true"},
		RunE: func(*cobra.Command, []string) error {
			done := a.mirrorWithinItsTime()
			if a.nobodyIsListening() {
				return nil
			}

			boards := []map[string]any{}
			for _, board := range done.boards {
				entry := map[string]any{"boardId": board.board, "account": board.account, "mirrored": board.mirrored, "reason": board.reason, "noteRemoved": board.forgotten, "seq": nil}
				if board.mirrored {
					entry["seq"] = board.seq
				}
				boards = append(boards, entry)
			}
			summary := mirrorSummary(done)
			return a.ok(success{
				data: map[string]any{"mirrored": done.any(), "reason": done.reason, "session": nullable(done.session),
					"cut": done.cut, "removedCharacters": done.removed, "boards": boards},
				summary: summary,
				text:    func(w io.Writer) { fmt.Fprintf(w, "%s.\n", summary) },
			})
		},
	}
}

func mirrorSummary(done mirrored) string {
	if done.reason != "" {
		return "Mirrored nothing: " + done.reason
	}
	count := 0
	var reasons []string
	for _, board := range done.boards {
		if board.mirrored {
			count++
			continue
		}
		reasons = append(reasons, board.board+": "+board.reason)
	}
	summary := "Mirrored the closing message into the coordinator console of " + plural(count, "board", "boards")
	if count == 0 {
		summary = "Mirrored nothing"
	}
	if len(reasons) > 0 {
		summary += "; " + strings.Join(reasons, "; ")
	}
	return summary
}

// mirrorWithinItsTime mirrors the turn and answers when that is done or its
// time is up, whichever comes first. Reading the input and a transcript
// cannot be told to stop, so they are left behind where they hang; the
// command ends, and the process with it. A fault of minka in there is an
// outcome like any other.
func (a *app) mirrorWithinItsTime() mirrored {
	ctx, cancel := context.WithTimeout(a.ctx, a.mirrorWait)
	defer cancel()
	outcome := make(chan mirrored, 1)
	go func() {
		defer func() {
			if recover() != nil {
				outcome <- mirrored{reason: "minka failed in itself; nothing more was done"}
			}
		}()
		outcome <- a.mirrorTheTurn(ctx)
	}()

	select {
	case done := <-outcome:
		return done
	case <-ctx.Done():
	}
	select {
	case done := <-outcome:
		return done
	case <-time.After(mirrorGrace):
		return mirrored{reason: fmt.Sprintf("gave up after %s", a.mirrorWait)}
	}
}

// mirrorTheTurn writes the closing message of a turn into the console of
// every board the session of the turn claimed, and says what it did.
//
// Nothing it meets is a failure of the command. It runs at the end of every
// turn of every session on the machine, so it looks at the cheapest thing
// first and asks Minka only for a session whose claim is noted: the setting,
// then the input, then the notes, and the transcript only after all of them.
func (a *app) mirrorTheTurn(ctx context.Context) mirrored {
	_, file, err := a.loadConfig()
	if err != nil {
		return mirrored{reason: "the configuration cannot be read, so console.mirror counts as off"}
	}
	if !file.Console.Mirrors() {
		return mirrored{reason: "console.mirror is off; switch it on with: minka config set console.mirror true"}
	}

	if a.stdinIsTerminal() {
		return mirrored{reason: "the input of the hook is read from stdin, and stdin is a terminal"}
	}
	content, err := io.ReadAll(io.LimitReader(a.stdin, maxHookInputBytes+1))
	if err != nil || len(content) > maxHookInputBytes {
		return mirrored{reason: "the input of the hook cannot be read or is longer than this command reads"}
	}
	var input stopHookInput
	if err := json.Unmarshal(content, &input); err != nil {
		return mirrored{reason: "stdin holds no input of a hook"}
	}
	done := mirrored{}
	if work.IsSession(input.SessionID) {
		done.session = input.SessionID
	}
	switch {
	case input.isOfASubagent():
		done.reason = "the turn is a subagent's"
		return done
	case input.Event != "" && input.Event != stopEvent:
		done.reason = "the hook is not the one of the end of a turn"
		return done
	case done.session == "":
		done.reason = "the input of the hook names no session"
		return done
	}

	path, err := a.claimNotesPath()
	if err != nil || claimnote.Untouched(path) {
		done.reason = "no claim of this session is noted on this machine"
		return done
	}
	claims, err := claimnote.Of(path, done.session)
	if err != nil {
		done.reason = "the notes of the claims on this machine cannot be read"
		return done
	}
	if len(claims) == 0 {
		done.reason = "no claim of this session is noted on this machine"
		return done
	}

	// The turn is over for every board the session wrote into itself,
	// whatever becomes of its closing message.
	spoke := map[string]bool{}
	for _, claim := range claims {
		if claim.Note.Wrote {
			spoke[claim.Account+"\x00"+claim.Board] = true
			_ = claimnote.TurnEnded(ctx, path, claim.Account, claim.Board, done.session)
		}
	}

	// What the input says the assistant said last is what it said, where it
	// says nothing as well. Only an input that does not carry the field at
	// all leaves the transcript to say it.
	text := ""
	switch {
	case input.LastAssistantMessage != nil:
		text = *input.LastAssistantMessage
	case input.TranscriptPath != "":
		text = a.readTranscript(input.TranscriptPath)
	}
	text, done.removed, done.cut = asAConsoleEntry(text)
	if strings.TrimSpace(text) == "" {
		done.reason = "the turn ended without a text"
		return done
	}
	sum := sha256.Sum256([]byte(text))
	digest := hex.EncodeToString(sum[:])

	for _, claim := range claims {
		if spoke[claim.Account+"\x00"+claim.Board] {
			done.boards = append(done.boards, mirroredBoard{board: claim.Board, account: claim.Account,
				reason: "the session wrote into this console itself in this turn, so its closing message is not mirrored on top"})
			continue
		}
		done.boards = append(done.boards, a.mirrorOnto(ctx, path, claim, done.session, text, digest))
	}
	return done
}

// mirrorOnto writes the text into the console of one board, with the account
// that claimed it and only while that account signs in with the token that
// claimed: a note stands for a token, and a profile that was signed in anew,
// or another one that took its name, is somebody else.
//
// The digest of a text is kept only once Minka has taken the text, so a text
// that did not arrive is tried again at the end of the next turn that brings
// nothing new, with the identifier of the first try: where that try arrived
// and only its answer was lost, the second writes nothing.
func (a *app) mirrorOnto(ctx context.Context, path string, claim claimnote.Claim, session, text, digest string) mirroredBoard {
	board := mirroredBoard{board: claim.Board, account: claim.Account}
	if claim.Note.Mirrored == digest {
		board.reason = "the same text was mirrored last"
		return board
	}
	s, err := a.sessionForKey(claim.Account)
	if err != nil {
		board.reason = "not signed in with " + claim.Account
		return board
	}
	if s.reader != claim.Note.Reader {
		board.reason = claim.Account + " signs in with another token than the one that claimed the board"
		board.forgotten = claimnote.ForgetOf(ctx, path, claim.Account, claim.Board, session) == nil
		return board
	}
	id, err := claimnote.Send(ctx, path, claim.Account, claim.Board, session, digest, newClientEntryID())
	if err != nil {
		// Sent without its identifier written down, a text whose answer got
		// lost would stand in the console twice.
		board.reason = "nothing was sent, because the notes of the claims on this machine could not be written"
		return board
	}
	entry, err := s.client.WriteConsoleEntry(ctx, api.BoardConsole(claim.Board), text, mirrorKind, id, "")
	if err != nil {
		refusal := consoleRefusal(s, err, boardPlace(claim.Board))
		board.reason = refusal.Message
		if refusal.APICode != "" {
			board.reason += " (" + refusal.APICode + ")"
		}
		if theNoteIsStale(err, refusal) {
			board.forgotten = claimnote.ForgetOf(ctx, path, claim.Account, claim.Board, session) == nil
		}
		return board
	}
	board.mirrored, board.seq = true, entry.Value.Seq
	if err := claimnote.Mirrored(ctx, path, claim.Account, claim.Board, session, digest, a.now()); err != nil {
		board.reason = "mirrored, but that could not be noted, so the same text may be mirrored once more"
	}
	return board
}

// theNoteIsStale says whether a refusal means that there is nothing behind a
// note any more: Minka knows no console of the account on the board, or no
// such board. A claim that has lapsed is no such refusal, since a wait renews
// it, and neither is the page of anything in front of Minka, which says
// nothing about the board.
func theNoteIsStale(err error, refusal *Error) bool {
	if refusal.APICode == apiCodeConsoleNotOpened {
		return true
	}
	var apiErr *api.Error
	return refusal.Code == CodeNotFound && errors.As(err, &apiErr) && apiErr.Body != nil
}

// asAConsoleEntry makes a text one Minka takes as an entry, and says how many
// characters it took out and whether it cut the text: a closing message is
// written for a chat, and one odd character in it is no reason to lose it.
//
// Line breaks become the one Minka stores, so that the length is counted as
// Minka counts it. What Minka refuses goes: a control character other than
// tab and line break, a format character other than a joiner, a supplement
// variation selector, and of a run of joiners or of variation selectors all
// but the first.
func asAConsoleEntry(text string) (entry string, removed int, cut bool) {
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(strings.ToValidUTF8(text, ""))
	var b strings.Builder
	var last rune
	for _, r := range text {
		switch {
		case unicode.Is(unicode.Cc, r) && r != '\t' && r != '\n':
		case unicode.Is(unicode.Cf, r) && !isJoiner(r):
		case r >= 0xe0100 && r <= 0xe01ef:
		case isJoiner(r) && isJoiner(last):
		case isVariationSelector(r) && isVariationSelector(last):
		default:
			b.WriteRune(r)
			last = r
			continue
		}
		removed++
	}
	entry = b.String()
	if utf8.RuneCountInString(entry) > maxConsoleEntryLength {
		runes := []rune(entry)
		entry = string(runes[:maxConsoleEntryLength-utf8.RuneCountInString(cutMark)]) + cutMark
		cut = true
	}
	return entry, removed, cut
}

// lastAssistantText is the closing message of the turn a transcript ends in:
// the text the assistant of the main conversation wrote since the last line
// of the user, a prompt or the result of a tool, and since its own last call
// of a tool, empty where there is none. The text of an
// earlier turn is not what this one said, and neither is a sentence the
// assistant wrote on its way to a tool. It reads the end of the file and no
// more: a transcript grows with the session, and the closing message of a
// turn stands at its end.
//
// Only a regular file is opened. Anything else, such as a pipe nobody writes
// to, would keep the one who opens it waiting.
func lastAssistantText(path string) string {
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	start := max(info.Size()-transcriptTail, 0)
	content, err := io.ReadAll(io.NewSectionReader(file, start, transcriptTail))
	if err != nil {
		return ""
	}
	if start > 0 {
		// The first line is likely the end of one that began before.
		_, content, _ = bytes.Cut(content, []byte("\n"))
	}

	last := ""
	for line := range bytes.SplitSeq(content, []byte("\n")) {
		var entry struct {
			Type        string `json:"type"`
			IsSidechain bool   `json:"isSidechain"`
			Message     struct {
				Content json.RawMessage `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &entry) != nil || entry.IsSidechain {
			continue
		}
		// Whatever a user's line carries, a prompt or the result of a
		// tool, what the assistant wrote before it was not its last word.
		if entry.Type == "user" {
			last = ""
		}
		if entry.Type != "assistant" {
			continue
		}
		var blocks []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if json.Unmarshal(entry.Message.Content, &blocks) != nil {
			continue
		}
		var texts []string
		calls := false
		for _, block := range blocks {
			switch block.Type {
			case "text":
				texts = append(texts, block.Text)
			case "tool_use":
				calls = true
			}
		}
		if calls {
			last = ""
		} else if said := strings.Join(texts, "\n"); strings.TrimSpace(said) != "" {
			last = said
		}
	}
	return last
}
