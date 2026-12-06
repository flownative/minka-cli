package claimnote

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var moment = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)

func notesAt(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "minka", "console-claims.json")
}

func boardsOf(t *testing.T, path, session string) []Claim {
	t.Helper()
	claims, err := Of(path, session)
	if err != nil {
		t.Fatal(err)
	}
	return claims
}

func keep(t *testing.T, path, account, board, session string) {
	t.Helper()
	if err := Keep(t.Context(), path, account, board, session, "name of "+session, "token-1", moment); err != nil {
		t.Fatal(err)
	}
}

// A board has one note per account: the claim of another session replaces it,
// and the session that held it is no longer found there.
func TestALaterClaimReplacesTheNote(t *testing.T) {
	path := notesAt(t)
	keep(t, path, "work", "board-1", "first")
	keep(t, path, "work", "board-2", "first")
	keep(t, path, "other", "board-1", "first")
	keep(t, path, "work", "board-1", "second")

	first := boardsOf(t, path, "first")
	if len(first) != 2 || first[0].Account != "other" || first[0].Board != "board-1" || first[1].Account != "work" || first[1].Board != "board-2" {
		t.Errorf("the first session is noted for %+v", first)
	}
	if second := boardsOf(t, path, "second"); len(second) != 1 || second[0].Board != "board-1" || second[0].Account != "work" {
		t.Errorf("the second session is noted for %+v", second)
	}
}

// What was mirrored belongs to the session of the note: a claim renewed keeps
// it, and the claim of another session starts without it.
func TestWhatWasMirroredStaysWithTheSessionOfTheNote(t *testing.T) {
	path := notesAt(t)
	keep(t, path, "work", "board-1", "first")
	if err := Mirrored(t.Context(), path, "work", "board-1", "first", "digest", moment); err != nil {
		t.Fatal(err)
	}
	keep(t, path, "work", "board-1", "first")
	if got := boardsOf(t, path, "first"); len(got) != 1 || got[0].Note.Mirrored != "digest" {
		t.Fatalf("a claim renewed lost what was mirrored: %+v", got)
	}

	// The same session with another token is another claim.
	if err := Keep(t.Context(), path, "work", "board-1", "first", "name of first", "token-2", moment); err != nil {
		t.Fatal(err)
	}
	if got := boardsOf(t, path, "first"); len(got) != 1 || got[0].Note.Mirrored != "" || got[0].Note.Reader != "token-2" {
		t.Fatalf("a claim with another token kept what was mirrored: %+v", got)
	}

	keep(t, path, "work", "board-1", "second")
	if got := boardsOf(t, path, "second"); len(got) != 1 || got[0].Note.Mirrored != "" {
		t.Errorf("another session took over what was mirrored: %+v", got)
	}
	if err := Mirrored(t.Context(), path, "work", "board-1", "first", "late", moment); err != nil {
		t.Fatal(err)
	}
	if got := boardsOf(t, path, "second"); got[0].Note.Mirrored != "" {
		t.Errorf("a session that lost the note wrote into it: %+v", got)
	}
}

// Forget takes a note out whoever it names, ForgetOf only the note of the
// session it was told, and neither writes a file where nothing was noted.
func TestForgettingTakesOutTheNoteItMeans(t *testing.T) {
	path := notesAt(t)
	if err := Forget(t.Context(), path, "work", "board-1"); err != nil {
		t.Fatal(err)
	}
	if !Untouched(path) {
		t.Fatal("forgetting where nothing was noted wrote a file")
	}

	keep(t, path, "work", "board-1", "second")
	if err := ForgetOf(t.Context(), path, "work", "board-1", "first"); err != nil {
		t.Fatal(err)
	}
	if len(boardsOf(t, path, "second")) != 1 {
		t.Fatal("the note of another session was taken out")
	}
	if err := ForgetOf(t.Context(), path, "work", "board-1", "second"); err != nil {
		t.Fatal(err)
	}
	if len(boardsOf(t, path, "second")) != 0 {
		t.Fatal("the note of the session stayed")
	}

	keep(t, path, "work", "board-1", "second")
	if err := Forget(t.Context(), path, "work", "board-1"); err != nil {
		t.Fatal(err)
	}
	if len(boardsOf(t, path, "second")) != 0 {
		t.Fatal("the note stayed")
	}
}

// A file that holds no notes is said to be unreadable by whoever reads it, and
// written anew by the next claim.
func TestAFileThatCannotBeReadIsWrittenAnewByAClaim(t *testing.T) {
	path := notesAt(t)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{half"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Of(path, "first"); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("reading it answered %v", err)
	}
	if err := Forget(t.Context(), path, "work", "board-1"); !errors.Is(err, ErrUnreadable) {
		t.Fatalf("forgetting answered %v", err)
	}
	keep(t, path, "work", "board-1", "first")
	if len(boardsOf(t, path, "first")) != 1 {
		t.Fatal("the claim was not noted")
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the notes lie there as %v, %v", info, err)
	}
}

// A text is sent with the identifier it was sent with last for as long as no
// answer said that it arrived. Another text, and the same one after it
// arrived, get the fresh one.
func TestATextOnItsWayKeepsItsIdentifier(t *testing.T) {
	path := notesAt(t)
	keep(t, path, "work", "board-1", "first")
	send := func(session, digest, fresh string) (string, error) {
		return Send(t.Context(), path, "work", "board-1", session, digest, fresh)
	}

	if id, err := send("first", "digest-a", "id-1"); err != nil || id != "id-1" {
		t.Fatalf("the first try goes out with %q, %v", id, err)
	}
	if id, err := send("first", "digest-a", "id-2"); err != nil || id != "id-1" {
		t.Errorf("the same text again goes out with %q, %v", id, err)
	}
	if id, err := send("first", "digest-b", "id-3"); err != nil || id != "id-3" {
		t.Errorf("another text goes out with %q, %v", id, err)
	}
	if id, err := send("first", "digest-a", "id-4"); err != nil || id != "id-4" {
		t.Errorf("the first text after another goes out with %q, %v", id, err)
	}

	if err := Mirrored(t.Context(), path, "work", "board-1", "first", "digest-a", moment); err != nil {
		t.Fatal(err)
	}
	if id, err := send("first", "digest-a", "id-5"); err != nil || id != "id-5" {
		t.Errorf("a text that arrived goes out anew with %q, %v", id, err)
	}

	if id, err := send("second", "digest-a", "id-6"); !errors.Is(err, ErrNoNote) || id != "" {
		t.Errorf("a session without the note sends with %q, %v", id, err)
	}
}

// Only the session of the note, with the token of the note, marks that it
// wrote; the end of its turn takes the mark away, and nobody else's does.
func TestOnlyTheSessionOfTheNoteMarksThatItWrote(t *testing.T) {
	path := notesAt(t)
	if marked, err := Wrote(t.Context(), path, "work", "board-1", "first", "token-1"); marked || err != nil || !Untouched(path) {
		t.Fatalf("a write where nothing was noted marked %t, %v", marked, err)
	}
	keep(t, path, "work", "board-1", "first")
	wrote := func() bool { return boardsOf(t, path, "first")[0].Note.Wrote }

	for name, write := range map[string][4]string{
		"another session": {"work", "board-1", "second", "token-1"},
		"another token":   {"work", "board-1", "first", "token-2"},
		"another board":   {"work", "board-2", "first", "token-1"},
		"another account": {"other", "board-1", "first", "token-1"},
	} {
		if marked, err := Wrote(t.Context(), path, write[0], write[1], write[2], write[3]); marked || err != nil || wrote() {
			t.Errorf("%s marked the note: %t, %v", name, marked, err)
		}
	}
	if marked, err := Wrote(t.Context(), path, "work", "board-1", "first", "token-1"); !marked || err != nil || !wrote() {
		t.Fatalf("the session of the note did not mark it: %t, %v", marked, err)
	}

	if err := TurnEnded(t.Context(), path, "work", "board-1", "second"); err != nil || !wrote() {
		t.Errorf("the end of another session's turn took the mark away: %v", err)
	}
	if err := TurnEnded(t.Context(), path, "work", "board-1", "first"); err != nil || wrote() {
		t.Errorf("the end of the turn left the mark: %v", err)
	}
}

// A release takes the note of its board out for every account and leaves
// every other board as it was.
func TestAReleaseOfABoardLeavesOtherBoardsAndAccounts(t *testing.T) {
	path := notesAt(t)
	if err := ForgetBoard(t.Context(), path, "board-1"); err != nil || !Untouched(path) {
		t.Fatalf("a release where nothing was noted wrote a file: %v", err)
	}
	keep(t, path, "work", "board-1", "first")
	keep(t, path, "work", "board-2", "first")
	keep(t, path, "other", "board-1", "second")

	if err := ForgetBoard(t.Context(), path, "board-1"); err != nil {
		t.Fatal(err)
	}
	left := append(boardsOf(t, path, "first"), boardsOf(t, path, "second")...)
	if len(left) != 1 || left[0].Account != "work" || left[0].Board != "board-2" {
		t.Errorf("after the release the notes are %+v", left)
	}
}

// A note names the session as it coordinates the board, a renewed claim
// under another name keeps the newer one, and the note of a board is found
// whichever session it names.
func TestANoteKeepsTheNameTheSessionCoordinatesUnder(t *testing.T) {
	path := notesAt(t)
	if _, found, err := For(path, "work", "board-1"); found || err != nil {
		t.Fatalf("a note where nothing was noted: %v, %v", found, err)
	}
	keep(t, path, "work", "board-1", "first")
	if err := Mirrored(t.Context(), path, "work", "board-1", "first", "digest", moment); err != nil {
		t.Fatal(err)
	}
	if err := Keep(t.Context(), path, "work", "board-1", "first", "renamed", "token-1", moment); err != nil {
		t.Fatal(err)
	}
	note, found, err := For(path, "work", "board-1")
	if err != nil || !found || note.Session != "first" || note.Name != "renamed" || note.Mirrored != "digest" {
		t.Errorf("the renewed note: %+v, %v, %v", note, found, err)
	}
	keep(t, path, "work", "board-1", "second")
	if note, _, _ := For(path, "work", "board-1"); note.Session != "second" || note.Name != "name of second" {
		t.Errorf("the note of the session that took over: %+v", note)
	}
	if _, found, _ := For(path, "other", "board-1"); found {
		t.Error("the note is found under another account")
	}
}
