package cli

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/flownative/minka-cli/internal/fakeapi"
)

const sectionedNotes = "Coordinator of the board\n\n## Running\n\n- MNK-1 with Bruno\n\n## Done\n\n- MNK-2\n- MNK-3\n"

// withNotes puts a version of the notes into Bruno's console, past the CLI.
func (e *testEnv) withNotes(body, session string) {
	console := e.fixture.Board.Consoles[e.fixture.Bruno.ID]
	at := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
	if len(console.Notes) > 0 {
		at = console.Notes[0].WrittenAt.Add(time.Second)
	}
	console.Notes = append([]*fakeapi.CoordinatorNotesVersion{{Body: body, AuthorID: e.fixture.Bruno.ID, Session: session, WrittenAt: at}}, console.Notes...)
}

func (e *testEnv) notesInForce() string {
	return e.versionsOfTheNotes()[0].Body
}

func sectionShownOf(t *testing.T, env envelope) notesSectionShown {
	t.Helper()
	var shown notesSectionShown
	if err := json.Unmarshal(env.Data, &shown); err != nil {
		t.Fatalf("data is no section: %v: %s", err, env.Data)
	}
	return shown
}

func TestOneSectionOfTheNotesIsReadAlone(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID
	e.withNotes(sectionedNotes, "minka-13k")

	env, r := e.runJSON("", "boards", "coordinator", "notes", "show", board, "--section", "Done")
	expectCode(t, r, ExitOK)
	if shown := sectionShownOf(t, env); shown.Heading != "Done" || shown.Body != "- MNK-2\n- MNK-3" || shown.Chars != 15 || shown.UpdatedAt == nil {
		t.Errorf("the section: %s", env.Data)
	}

	env, r = e.runJSON("", "boards", "coordinator", "notes", "show", board, "--outline")
	expectCode(t, r, ExitOK)
	var outline notesOutline
	if err := json.Unmarshal(env.Data, &outline); err != nil || outline.PreambleChars != 24 || len(outline.Sections) != 2 ||
		outline.Sections[0] != (notesOutlineSection{Heading: "Running", Chars: 18}) || outline.Chars != len(sectionedNotes) || strings.Contains(string(env.Data), "MNK") {
		t.Errorf("the outline: %v: %s", err, env.Data)
	}

	r = e.run("", "boards", "coordinator", "notes", "show", board, "--section", "Running", "--styled")
	expectCode(t, r, ExitOK)
	if r.stdout != "- MNK-1 with Bruno\n" {
		t.Errorf("the text view: %q", r.stdout)
	}

	env, r = e.runJSON("", "boards", "coordinator", "notes", "show", board, "--section", "Missing")
	expectCode(t, r, ExitNotFound)
	if !strings.Contains(env.Hint, "--outline") {
		t.Errorf("a missing section: %q", env.Hint)
	}
	expectCode(t, e.run("", "boards", "coordinator", "notes", "show", board, "--section", "Done", "--outline"), ExitUsage)
}

// Set and append change one section, send no --expect of the caller's and
// answer only the time and the size of that section.
func TestASectionIsReplacedOrExtendedAndTheRestLeftAsItStands(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID
	e.withNotes(sectionedNotes, "minka-13k")
	read := *e.versionsOfTheNotes()[0]

	env, r := e.runJSON("## Running\n\n- MNK-4 with Clara\n", "boards", "coordinator", "notes", "section", "set", board, "Running", "-", "--session", "minka-13k")
	expectCode(t, r, ExitOK)
	if got := e.notesInForce(); got != "Coordinator of the board\n\n## Running\n\n- MNK-4 with Clara\n\n## Done\n\n- MNK-2\n- MNK-3\n" {
		t.Errorf("the notes after set: %q", got)
	}
	if sent := e.notesWrites()[0]; sent["expectedUpdatedAt"] != timestampOf(read.WrittenAt) {
		t.Errorf("the write expected %v", sent["expectedUpdatedAt"])
	}
	if written := writtenOf(t, env); written.Section != "Running" || written.Chars != 18 || written.UpdatedAt == nil || strings.Contains(string(env.Data), "MNK") {
		t.Errorf("the answer: %s", env.Data)
	}

	env, r = e.runJSON("- MNK-5\n- MNK-6\n", "boards", "coordinator", "notes", "section", "append", board, "Done", "-", "--keep", "3", "--session", "minka-13k")
	expectCode(t, r, ExitOK)
	if got := e.notesInForce(); !strings.HasSuffix(got, "## Done\n\n- MNK-3\n- MNK-5\n- MNK-6\n") || !strings.Contains(got, "MNK-4 with Clara") {
		t.Errorf("the notes after append: %q", got)
	}
	if !strings.Contains(env.Summary, "Extended") {
		t.Errorf("summary %q", env.Summary)
	}

	env, r = e.runJSON("Bruno decides", "boards", "coordinator", "notes", "section", "set", board, "Waiting", "-", "--session", "minka-13k")
	expectCode(t, r, ExitOK)
	if got := e.notesInForce(); !strings.HasSuffix(got, "- MNK-6\n\n## Waiting\n\nBruno decides\n") || !strings.Contains(env.Summary, "Added") {
		t.Errorf("an added section: %q, %q", got, env.Summary)
	}
}

func TestATextThatWouldStartAnotherSectionOrIsEmptyIsNotSent(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID
	e.withNotes(sectionedNotes, "minka-13k")
	for _, args := range [][]string{
		{"set", board, "Running", "- a\n## Other\n- b"},
		{"set", board, "Running", " \n"},
		{"append", board, "Done", ""},
		{"append", board, "Done", "- a", "--keep", "-1"},
		{"set", board, "", "- a"},
	} {
		r := e.run("", append(append([]string{"boards", "coordinator", "notes", "section"}, args...), "--session", "minka-13k", "--json")...)
		expectCode(t, r, ExitUsage)
	}
	if len(e.notesWrites()) != 0 {
		t.Errorf("sent %v", e.notesWrites())
	}
	expectCode(t, e.run("", "boards", "coordinator", "notes", "section", "set", board, "Running", " ", "--allow-empty", "--session", "minka-13k", "--json"), ExitOK)
	if !strings.Contains(e.notesInForce(), "## Running\n\n## Done") {
		t.Errorf("the emptied section: %q", e.notesInForce())
	}
}

// Two sessions write different sections at the same time: the second write
// goes onto the notes the first left, and both changes stand.
func TestAWriteOfAnotherSectionMeanwhileIsKept(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID
	e.withNotes(sectionedNotes, "minka-13k")
	other := strings.Replace(sectionedNotes, "- MNK-1 with Bruno", "- MNK-1 merged", 1)
	e.server.BeforeWritingCoordinatorNotes = func(*fakeapi.Console) {
		e.server.BeforeWritingCoordinatorNotes = nil
		e.withNotes(other, "planning")
	}

	env, r := e.runJSON("- MNK-7", "boards", "coordinator", "notes", "section", "append", board, "Done", "-", "--session", "minka-13k")
	expectCode(t, r, ExitOK)
	if got := e.notesInForce(); got != strings.Replace(other, "- MNK-3\n", "- MNK-3\n- MNK-7\n", 1) {
		t.Errorf("the notes: %q", got)
	}
	writes := e.notesWrites()
	if len(writes) != 2 || writes[1]["expectedUpdatedAt"] != timestampOf(e.versionsOfTheNotes()[1].WrittenAt) {
		t.Errorf("the writes: %v", writes)
	}
	if writtenOf(t, env).Section != "Done" {
		t.Errorf("the answer: %s", env.Data)
	}
	if len(e.versionsOfTheNotes()) != 3 {
		t.Errorf("versions: %d", len(e.versionsOfTheNotes()))
	}
}

// The safeguard: a write of the same section meanwhile is never written
// over. Sabotage: comparing only whether the section is there lets it pass.
func TestAWriteOfTheSameSectionMeanwhileStopsWithIt(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID
	e.withNotes(sectionedNotes, "minka-13k")
	other := strings.Replace(sectionedNotes, "- MNK-3\n", "- MNK-3\n- MNK-8\n", 1)
	e.server.BeforeWritingCoordinatorNotes = func(*fakeapi.Console) {
		e.server.BeforeWritingCoordinatorNotes = nil
		e.withNotes(other, "planning")
	}

	env, r := e.runJSON("- MNK-7", "boards", "coordinator", "notes", "section", "append", board, "Done", "-", "--session", "minka-13k")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != apiCodeCoordinatorNotesChanged || !strings.Contains(env.Hint, "section set "+board+" 'Done' -") {
		t.Errorf("the refusal: %+v, %q", env.Meta, env.Hint)
	}
	if shown := sectionShownOf(t, env); shown.Body != "- MNK-2\n- MNK-3\n- MNK-8" || shown.UpdatedAt == nil {
		t.Errorf("the section as it stands: %s", env.Data)
	}
	if e.notesInForce() != other || len(e.notesWrites()) != 1 {
		t.Errorf("written: %q, %d writes", e.notesInForce(), len(e.notesWrites()))
	}

	e.server.BeforeWritingCoordinatorNotes = func(*fakeapi.Console) {
		e.server.BeforeWritingCoordinatorNotes = nil
		e.withNotes(sectionedNotes, "planning")
	}
	r = e.run("- MNK-7", "boards", "coordinator", "notes", "section", "set", board, "Done", "-", "--session", "minka-13k", "--styled")
	expectCode(t, r, ExitValidation)
	if r.stdout != "- MNK-2\n- MNK-3\n" {
		t.Errorf("the text view: %q", r.stdout)
	}
}

func TestNotesThatKeepChangingElsewhereStopAfterThreeWrites(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID
	e.withNotes(sectionedNotes, "minka-13k")
	others := 0
	e.server.BeforeWritingCoordinatorNotes = func(*fakeapi.Console) {
		others++
		e.withNotes(strings.Replace(sectionedNotes, "with Bruno", fmt.Sprintf("with Bruno %d", others), 1), "planning")
	}

	env, r := e.runJSON("- MNK-7", "boards", "coordinator", "notes", "section", "append", board, "Done", "-", "--session", "minka-13k")
	expectCode(t, r, ExitValidation)
	if !strings.Contains(env.Error, "kept changing elsewhere") || strings.Contains(env.Error, "was written since") || env.Meta["apiCode"] != apiCodeCoordinatorNotesChanged {
		t.Errorf("the refusal: %q, %+v", env.Error, env.Meta)
	}
	if !strings.Contains(env.Hint, "send the command again") {
		t.Errorf("the hint: %q", env.Hint)
	}
	if shown := sectionShownOf(t, env); shown.Body != "- MNK-2\n- MNK-3" {
		t.Errorf("the section as it stands: %s", env.Data)
	}
	if len(e.notesWrites()) != sectionWriteAttempts || strings.Contains(e.notesInForce(), "MNK-7") {
		t.Errorf("%d writes, in force %q", len(e.notesWrites()), e.notesInForce())
	}
}

func TestNotesLongerThanTheLimitNameTheirLargestSections(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID
	e.withNotes(sectionedNotes, "minka-13k")

	env, r := e.runJSON(strings.Repeat("- long line\n", 10), "boards", "coordinator", "notes", "section", "set", board, "Waiting", "-", "--session", "minka-13k", "--size-limit", "100")
	expectCode(t, r, ExitOK)
	if !strings.Contains(env.Notice, "more than 100") || !strings.Contains(env.Notice, `the largest sections: "Waiting" (119), "Running" (18), "Done" (15)`) {
		t.Errorf("notice %q", env.Notice)
	}
	env, r = e.runJSON("- a", "boards", "coordinator", "notes", "section", "set", board, "Waiting", "-", "--session", "minka-13k")
	expectCode(t, r, ExitOK)
	if strings.Contains(env.Notice, "characters") {
		t.Errorf("a notice below the limit: %q", env.Notice)
	}
	env, r = e.runJSON(strings.Repeat("x", 8001), "boards", "coordinator", "notes", "set", board, "-", "--expect", *writtenOf(t, env).UpdatedAt, "--session", "minka-13k")
	expectCode(t, r, ExitOK)
	if !strings.Contains(env.Notice, "8001 characters, more than 8000") {
		t.Errorf("the default limit: %q", env.Notice)
	}
}

// timestampOf writes a time of the fake as its answers carry it.
func timestampOf(at time.Time) string {
	return at.UTC().Format("2006-01-02T15:04:05.000000Z")
}
