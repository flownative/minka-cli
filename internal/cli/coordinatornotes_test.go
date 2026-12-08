package cli

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/flownative/minka-cli/internal/claimnote"
	"github.com/flownative/minka-cli/internal/fakeapi"
)

// notesWrites are the bodies of the writes of the coordination notes the CLI
// sent, with every field as it went out.
func (e *testEnv) notesWrites() []map[string]any {
	e.t.Helper()
	var bodies []map[string]any
	for _, r := range e.server.Requests() {
		if r.Method != http.MethodPut || !strings.HasSuffix(r.Path, "/coordinator/notes") {
			continue
		}
		var body map[string]any
		if err := json.Unmarshal(r.Body, &body); err != nil {
			e.t.Fatal(err)
		}
		bodies = append(bodies, body)
	}
	return bodies
}

// versionsOfTheNotes are the versions the fake keeps for Bruno's console,
// the newest first.
func (e *testEnv) versionsOfTheNotes() []*fakeapi.CoordinatorNotesVersion {
	return e.fixture.Board.Consoles[e.fixture.Bruno.ID].Notes
}

// inSession runs a command from inside a Claude Code session.
func (e *testEnv) inSession(session, stdin string, args ...string) (envelope, result) {
	e.t.Helper()
	e.vars[sessionVariable] = session
	defer delete(e.vars, sessionVariable)
	return e.runJSON(stdin, args...)
}

func writtenOf(t *testing.T, env envelope) notesWritten {
	t.Helper()
	var written notesWritten
	if err := json.Unmarshal(env.Data, &written); err != nil {
		t.Fatalf("data is no answer of a write: %v: %s", err, env.Data)
	}
	return written
}

func notesOf(t *testing.T, env envelope) api.CoordinatorNotes {
	t.Helper()
	var notes api.CoordinatorNotes
	if err := json.Unmarshal(env.Data, &notes); err != nil {
		t.Fatalf("data is no notes: %v: %s", err, env.Data)
	}
	return notes
}

// show hands over Minka's answer and names the write that follows from it:
// --expect none before the first version, the updatedAt after it. set sends
// the text as written, the expectation as null or as given, and the session.
func TestTheNotesAreReadAndWrittenAgainstTheVersionThatWasRead(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID

	env, r := e.runJSON("", "boards", "coordinator", "notes", "show", board)
	expectCode(t, r, ExitOK)
	var fields map[string]any
	if err := json.Unmarshal(env.Data, &fields); err != nil || len(fields) != 4 || fields["body"] != "" || fields["updatedAt"] != nil {
		t.Fatalf("data before the first version: %v: %s", err, env.Data)
	}
	if got := commandOf(env, "set"); got != "minka boards coordinator notes set "+board+" - --expect none" {
		t.Errorf("the first write is named as %q", got)
	}

	const text = "## Running\r\n\n- **MNK-12** waits for Bruno  \n"
	env, r = e.runJSON(text, "boards", "coordinator", "notes", "set", board, "-", "--expect", "none", "--session", "minka-13k")
	expectCode(t, r, ExitOK)
	if got := writtenOf(t, env); got.UpdatedAt == nil || got.Chars != 43 || got.Section != "" || strings.Contains(string(env.Data), "body") {
		t.Fatalf("a write answers more or less than its time and size: %s", env.Data)
	}
	env, r = e.runJSON("", "boards", "coordinator", "notes", "show", board)
	expectCode(t, r, ExitOK)
	written := notesOf(t, env)
	if written.Body != "## Running\n\n- **MNK-12** waits for Bruno  \n" || written.UpdatedAt == nil || written.Session == nil || *written.Session != "minka-13k" ||
		written.UpdatedBy == nil || written.UpdatedBy.Kind != "agent" {
		t.Fatalf("the notes as written: %s", env.Data)
	}
	sent := e.notesWrites()[0]
	if expectation, named := sent["expectedUpdatedAt"]; len(sent) != 3 || sent["body"] != text || !named || expectation != nil || sent["session"] != "minka-13k" {
		t.Errorf("the write went out as %v", sent)
	}
	next := "minka boards coordinator notes set " + board + " - --expect " + *written.UpdatedAt
	if commandOf(env, "set") != next || commandOf(env, "show") == "" || commandOf(env, "history") == "" {
		t.Errorf("a write names %+v", env.Breadcrumbs)
	}

	env, r = e.runJSON("", "boards", "coordinator", "notes", "show", board)
	expectCode(t, r, ExitOK)
	if notesOf(t, env).Body != written.Body || commandOf(env, "set") != next || !strings.Contains(env.Summary, "minka-13k") {
		t.Errorf("show after a write: %q, %+v", env.Summary, env.Breadcrumbs)
	}

	env, r = e.runJSON("", "boards", "coordinator", "notes", "set", board, "Second", "--expect", *written.UpdatedAt, "--session", "minka-13k")
	expectCode(t, r, ExitOK)
	if sent := e.notesWrites()[1]; sent["expectedUpdatedAt"] != *written.UpdatedAt || sent["body"] != "Second" {
		t.Errorf("the second write went out as %v", sent)
	}

	// The text view keeps the text alone on standard output.
	r = e.run("", "boards", "coordinator", "notes", "show", board, "--styled")
	expectCode(t, r, ExitOK)
	second := *notesOf(t, env).UpdatedAt
	if r.stdout != "Second\n" || !strings.Contains(r.stderr, "To write over it: --expect "+second) || !strings.Contains(r.stderr, "session minka-13k") {
		t.Errorf("stdout %q, stderr %q", r.stdout, r.stderr)
	}
}

// The safeguard: a write names the version it replaces. Without --expect, or
// with one Minka cannot read, nothing is sent.
func TestAWriteOfTheNotesNeedsAnExpectation(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID
	env, r := e.runJSON("", "boards", "coordinator", "notes", "set", board, "Plan", "--session", "minka-13k")
	expectCode(t, r, ExitUsage)
	if !strings.Contains(env.Error, "give --expect") {
		t.Errorf("a write without --expect: %q", env.Error)
	}
	for _, args := range [][]string{
		{"Plan", "--session", "minka-13k"},
		{"Plan", "--session", "minka-13k", "--expect", "yesterday"},
		{"Plan", "--session", "minka-13k", "--expect", ""},
		{"Plan", "--session", "minka-13k", "--expect", "2026-12-06T10:15:02.1234567Z"},
	} {
		env, r := e.runJSON("", append([]string{"boards", "coordinator", "notes", "set", board}, args...)...)
		expectCode(t, r, ExitUsage)
		if !strings.Contains(env.Hint, "minka boards coordinator notes show "+board) {
			t.Errorf("%v: hint %q", args, env.Hint)
		}
	}
	if sent := e.notesWrites(); len(sent) != 0 {
		t.Errorf("a write without an expectation went out: %v", sent)
	}
}

// The safeguard: --session takes only a name a board keeps. An empty one, one
// of more than 64 characters and one with a format or control character are
// refused before any request, as a claim refuses them.
func TestTheSessionOfAWriteIsANameABoardKeeps(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID
	for _, session := range []string{"", strings.Repeat("a", 65), "plan​ning", "plan\nning"} {
		env, r := e.runJSON("", "boards", "coordinator", "notes", "set", board, "Plan", "--expect", "none", "--session", session)
		expectCode(t, r, ExitUsage)
		if !strings.Contains(env.Error, "--session takes the name the board was claimed with") {
			t.Errorf("--session %q: %q", session, env.Error)
		}
	}
	if sent := e.notesWrites(); len(sent) != 0 {
		t.Errorf("a write under a name no board keeps went out: %v", sent)
	}
	// A name of 64 characters is one, and Minka says that it holds no claim.
	env, r := e.runJSON("", "boards", "coordinator", "notes", "set", board, "Plan", "--expect", "none", "--session", strings.Repeat("a", 64))
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "coordinatorNotesClaimMissing" {
		t.Errorf("a name of 64 characters: %v", env.Meta)
	}
}

// The safeguard: a text that is empty or only white space is not sent unless
// --allow-empty asks for it, which then goes out as allowEmpty.
func TestEmptyNotesAreNotSentUnlessAskedFor(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID
	expectCode(t, e.run("", "boards", "coordinator", "notes", "set", board, "Plan", "--expect", "none", "--session", "minka-13k", "--json"), ExitOK)
	updatedAt := fakeapiTime(e.versionsOfTheNotes()[0])

	for _, text := range []string{"", "\n", " \t\r\n", "\ufeff"} {
		env, r := e.runJSON(text, "boards", "coordinator", "notes", "set", board, "-", "--expect", updatedAt, "--session", "minka-13k")
		expectCode(t, r, ExitUsage)
		if !strings.Contains(env.Hint, "--allow-empty") || !strings.Contains(env.Error, "nothing was sent") {
			t.Errorf("%q: %q, hint %q", text, env.Error, env.Hint)
		}
	}
	if sent := e.notesWrites(); len(sent) != 1 || e.versionsOfTheNotes()[0].Body != "Plan" {
		t.Fatalf("an empty text went out: %v", sent)
	}

	env, r := e.runJSON("", "boards", "coordinator", "notes", "set", board, "-", "--expect", updatedAt, "--session", "minka-13k", "--allow-empty")
	expectCode(t, r, ExitOK)
	if sent := e.notesWrites()[1]; sent["allowEmpty"] != true || sent["body"] != "" {
		t.Errorf("the empty write went out as %v", sent)
	}
	if written := writtenOf(t, env); written.Chars != 0 || written.UpdatedAt == nil {
		t.Errorf("the emptied notes: %s", env.Data)
	}
}

func fakeapiTime(version *fakeapi.CoordinatorNotesVersion) string {
	return version.WrittenAt.UTC().Format("2006-01-02T15:04:05.000000Z")
}

// Notes written since they were read are left as they stand and handed over
// with the updatedAt to expect next, under the exit code of a conflict over
// the notes of a card.
func TestNotesWrittenSinceTheyWereReadAreHandedOver(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID
	expectCode(t, e.run("", "boards", "coordinator", "notes", "set", board, "## Plan", "--expect", "none", "--session", "minka-13k", "--json"), ExitOK)
	standing := fakeapiTime(e.versionsOfTheNotes()[0])

	env, r := e.runJSON("", "boards", "coordinator", "notes", "set", board, "Mine", "--expect", "none", "--session", "minka-13k")
	expectCode(t, r, ExitValidation)
	if env.Code != CodeValidation || env.Meta["apiCode"] != "coordinatorNotesChanged" || env.Retryable {
		t.Errorf("envelope %+v", env)
	}
	if current := notesOf(t, env); current.Body != "## Plan" || current.UpdatedAt == nil || *current.UpdatedAt != standing || current.Session == nil {
		t.Errorf("data %s", env.Data)
	}
	if !strings.Contains(env.Hint, "minka boards coordinator notes set "+board+" - --expect "+standing) {
		t.Errorf("hint %q", env.Hint)
	}
	if versions := e.versionsOfTheNotes(); len(versions) != 1 {
		t.Errorf("the conflict wrote: %d versions", len(versions))
	}

	r = e.run("", "boards", "coordinator", "notes", "set", board, "Mine", "--expect", "2020-01-01T00:00:00Z", "--session", "minka-13k", "--styled")
	expectCode(t, r, ExitValidation)
	if r.stdout != "## Plan\n" || !strings.Contains(r.stderr, "written since they were read") || !strings.Contains(r.stderr, "--expect "+standing) {
		t.Errorf("stdout:\n%s\nstderr:\n%s", r.stdout, r.stderr)
	}
}

// Without --session the name is the one this Claude Code session claimed the
// board with, as its claim noted it.
func TestTheSessionOfAWriteIsTheOneOfThisSessionsClaim(t *testing.T) {
	e := withAMirror(t)
	board := e.fixture.Board.ID

	env, r := e.inSession(coordinatingSession, "", "boards", "coordinator", "notes", "set", board, "Plan", "--expect", "none")
	expectCode(t, r, ExitOK)
	if sent := e.notesWrites(); len(sent) != 1 || sent[0]["session"] != "minka-coordinator" {
		t.Fatalf("the write went out as %v", sent)
	}
	if version := e.versionsOfTheNotes()[0]; version.Session != "minka-coordinator" || writtenOf(t, env).UpdatedAt == nil {
		t.Errorf("the notes name %q: %s", version.Session, env.Data)
	}

	// --session wins over the note.
	_, r = e.inSession(coordinatingSession, "", "boards", "coordinator", "notes", "set", board, "Other", "--expect", "none", "--session", "by-hand")
	expectCode(t, r, ExitValidation)
	if sent := e.notesWrites(); sent[1]["session"] != "by-hand" {
		t.Errorf("--session went out as %v", sent[1]["session"])
	}
}

// The safeguard: a session that another one took over from never sends the
// name of its successor. Its note is gone, so it stops before any request,
// and it does not ask the board who holds it now.
func TestADisplacedSessionNeverWritesUnderTheNameOfItsSuccessor(t *testing.T) {
	e := withAMirror(t)
	board := e.fixture.Board.ID
	expectCode(t, e.run("", "boards", "coordinator", "notes", "set", board, "The plan of the first", "--expect", "none", "--session", "minka-coordinator", "--json"), ExitOK)
	standing := fakeapiTime(e.versionsOfTheNotes()[0])

	e.vars[sessionVariable] = anotherSession
	expectCode(t, e.run("", "boards", "coordinator", "claim", board, "--session", "the-successor", "--json"), ExitOK)
	delete(e.vars, sessionVariable)
	before := len(e.server.Requests())

	env, r := e.inSession(coordinatingSession, "", "boards", "coordinator", "notes", "set", board, "From the displaced session", "--expect", standing)
	expectCode(t, r, ExitUsage)
	if !strings.Contains(env.Error, "another Claude Code session has claimed the board") || !strings.Contains(env.Hint, "minka boards coordinator notes show "+board) {
		t.Errorf("%q, hint %q", env.Error, env.Hint)
	}
	if asked := e.server.Requests()[before:]; len(asked) != 0 {
		t.Errorf("the displaced session asked Minka: %+v", asked)
	}
	if versions := e.versionsOfTheNotes(); len(versions) != 1 || versions[0].Body != "The plan of the first" {
		t.Errorf("the displaced session wrote: %+v", versions[0])
	}

	// Under its own name Minka refuses it, and the hint does not send it to
	// claim the board back unasked.
	env, r = e.inSession(coordinatingSession, "", "boards", "coordinator", "notes", "set", board, "From the displaced session", "--expect", standing, "--session", "minka-coordinator")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "coordinatorNotesClaimMissing" || !strings.HasPrefix(env.Hint, "Nothing was written.") || !strings.Contains(env.Hint, "that session's to write") {
		t.Errorf("%v, hint %q", env.Meta, env.Hint)
	}

	// The successor writes without naming itself.
	_, r = e.inSession(anotherSession, "", "boards", "coordinator", "notes", "set", board, "From the successor", "--expect", standing)
	expectCode(t, r, ExitOK)
	if versions := e.versionsOfTheNotes(); versions[0].Session != "the-successor" {
		t.Errorf("the successor wrote as %q", versions[0].Session)
	}
}

// The safeguard: where no claim of this session is noted, nothing is sent
// and the error names --session and the claim: outside any session, in a
// session that claimed nothing, after a release, with another token, and for
// a note that holds no name.
func TestWithoutANoteOfItsClaimASessionHasToNameItself(t *testing.T) {
	e := withAMirror(t)
	board := e.fixture.Board.ID
	set := []string{"boards", "coordinator", "notes", "set", board, "Plan", "--expect", "none"}
	refused := func(name, session string) {
		t.Helper()
		before := len(e.server.Requests())
		env, r := e.inSession(session, "", set...)
		expectCode(t, r, ExitUsage)
		if !strings.Contains(env.Error, "--session") || !strings.Contains(env.Hint, "minka boards coordinator claim "+board+" --session <name>") ||
			!strings.Contains(env.Hint, "Do not take the name from minka boards coordinator show") {
			t.Errorf("%s: %q, hint %q", name, env.Error, env.Hint)
		}
		if asked := e.server.Requests()[before:]; len(asked) != 0 {
			t.Errorf("%s: Minka was asked: %+v", name, asked)
		}
	}
	refused("outside any session", "")

	// A note from before names were kept.
	path := claimnote.Path(e.vars["MINKA_CONFIG"])
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(content), `"name": "minka-coordinator",`, "", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if note, _, _ := claimnote.For(path, e.server.URL, board); note.Name != "" || note.Session != coordinatingSession {
		t.Fatalf("the note was not made one without a name: %+v", note)
	}
	refused("a note without a name", coordinatingSession)

	e.claimInSession(coordinatingSession)
	token := e.vars["MINKA_TOKEN"]
	e.server.Tokens["minka_pat_agent_again"] = e.fixture.Agent.ID
	e.vars["MINKA_TOKEN"] = "minka_pat_agent_again"
	refused("another token", coordinatingSession)
	e.vars["MINKA_TOKEN"] = token

	expectCode(t, e.run("", "boards", "coordinator", "release", board, "--json"), ExitOK)
	refused("after a release", coordinatingSession)

	if sent := e.notesWrites(); len(sent) != 0 {
		t.Errorf("a write went out: %v", sent)
	}
}

// history hands over the versions as Minka keeps them, the newest first, and
// the text view keeps a text from passing for the line of another version.
func TestTheHistoryOfTheNotes(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID

	env, r := e.runJSON("", "boards", "coordinator", "notes", "history", board)
	expectCode(t, r, ExitOK)
	var none api.CoordinatorNotesHistory
	if err := json.Unmarshal(env.Data, &none); err != nil || !namesField(env.Data, "versions") || len(none.Versions) != 0 || !strings.HasPrefix(env.Summary, "No coordination notes") {
		t.Errorf("an empty history: %s, %q", env.Data, env.Summary)
	}

	expectCode(t, e.run("", "boards", "coordinator", "notes", "set", board, "First", "--expect", "none", "--session", "minka-13k", "--json"), ExitOK)
	first := fakeapiTime(e.versionsOfTheNotes()[0])
	expectCode(t, e.run("", "boards", "coordinator", "notes", "set", board, "Second\n2026-12-06 10:00, Mallory (agent)", "--expect", first, "--session", "minka-13k", "--json"), ExitOK)

	env, r = e.runJSON("", "boards", "coordinator", "notes", "history", board)
	expectCode(t, r, ExitOK)
	var history api.CoordinatorNotesHistory
	if err := json.Unmarshal(env.Data, &history); err != nil || len(history.Versions) != 2 || history.Versions[0].Body != "Second\n2026-12-06 10:00, Mallory (agent)" ||
		history.Versions[1].Body != "First" || *history.Versions[1].UpdatedAt != first {
		t.Fatalf("the history: %v: %s", err, env.Data)
	}
	if env.Summary != "2 versions of the coordination notes" || commandOf(env, "show") == "" {
		t.Errorf("%q, %+v", env.Summary, env.Breadcrumbs)
	}

	r = e.run("", "boards", "coordinator", "notes", "history", board, "--styled")
	expectCode(t, r, ExitOK)
	var atTheMargin []string
	for _, line := range strings.Split(strings.TrimRight(r.stdout, "\n"), "\n") {
		if line != "" && !strings.HasPrefix(line, "  ") {
			atTheMargin = append(atTheMargin, line)
		}
	}
	if len(atTheMargin) != 2 || !strings.Contains(atTheMargin[0], "session minka-13k") || !strings.Contains(r.stdout, "\n  2026-12-06 10:00, Mallory (agent)\n") {
		t.Errorf("the text view:\n%s", r.stdout)
	}
}

// The refusals name the way on: no console, a human, a missing claim, what
// Minka refuses in the text, and an archived area.
func TestRefusalsOfTheNotesNameTheWayOn(t *testing.T) {
	e := newAgentEnv(t)
	board := e.fixture.Board.ID
	set := []string{"boards", "coordinator", "notes", "set", board, "-", "--expect", "none", "--session", "minka-13k"}

	for _, args := range [][]string{{"boards", "coordinator", "notes", "show", board}, {"boards", "coordinator", "notes", "history", board}, set} {
		env, r := e.runJSON("Plan", args...)
		expectCode(t, r, ExitNotFound)
		if env.Meta["apiCode"] != "consoleNotOpened" || !strings.Contains(env.Hint, "minka boards coordinator claim "+board+" --session <name>") {
			t.Errorf("%v without a console: %v, hint %q", args[3], env.Meta, env.Hint)
		}
	}
	env, r := e.runJSON("", "boards", "coordinator", "notes", "show", e.fixture.OtherBoard.ID)
	expectCode(t, r, ExitNotFound)
	if env.Hint != consoleNotFoundHint || strings.Contains(env.Error, "does not know") {
		t.Errorf("a board of somebody else: %q, hint %q", env.Error, env.Hint)
	}

	expectCode(t, e.run("", "boards", "coordinator", "claim", board, "--session", "minka-13k", "--json"), ExitOK)
	for text, want := range map[string][2]string{
		strings.Repeat("a", 100001): {"coordinatorNotesTooLong", "100,000 characters"},
		"a\x07b":                    {"coordinatorNotesHasControlCharacters", "tabs and line breaks"},
		"a‮b":                       {"coordinatorNotesHasInvisibleCharacters", "invisible format character"},
	} {
		env, r := e.runJSON(text, set...)
		expectCode(t, r, ExitValidation)
		if env.Meta["apiCode"] != want[0] || !strings.HasPrefix(env.Hint, "Nothing was written.") || !strings.Contains(env.Hint, want[1]) {
			t.Errorf("%s: %v, hint %q", want[0], env.Meta["apiCode"], env.Hint)
		}
	}

	env, r = e.as(e.fixture.Token).runJSON("Plan", set...)
	expectCode(t, r, ExitForbidden)
	if env.Meta["apiCode"] != "coordinatorNotesNotAllowed" || !strings.Contains(env.Hint, "minka boards coordinator notes show "+board) || !strings.Contains(env.Hint, "minka boards console write "+board) {
		t.Errorf("a human: %v, hint %q", env.Meta, env.Hint)
	}
	if _, r := e.runJSON("", "boards", "coordinator", "notes", "show", board); r.code != ExitOK {
		t.Errorf("the owner reading exits %d", r.code)
	}
	e.as(e.fixture.AgentToken)

	expectCode(t, e.run("", "boards", "coordinator", "release", board, "--json"), ExitOK)
	env, r = e.runJSON("Plan", set...)
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "coordinatorNotesClaimMissing" || !strings.Contains(env.Hint, "minka boards coordinator claim "+board+" --session <name>") || env.Retryable {
		t.Errorf("no claim: %v, hint %q", env.Meta, env.Hint)
	}
	if _, r := e.runJSON("", "boards", "coordinator", "notes", "show", board); r.code != ExitOK {
		t.Errorf("reading without a claim exits %d", r.code)
	}

	expectCode(t, e.run("", "boards", "coordinator", "claim", board, "--session", "minka-13k", "--json"), ExitOK)
	e.fixture.Area.Archived = true
	env, r = e.runJSON("Plan", set...)
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "areaArchived" || !strings.Contains(env.Hint, "minka areas list --archived") {
		t.Errorf("an archived area: %v, hint %q", env.Meta, env.Hint)
	}
	if len(e.versionsOfTheNotes()) != 0 {
		t.Errorf("a refusal wrote: %+v", e.versionsOfTheNotes()[0])
	}
}

// A Minka that has the console and no notes is told apart from a board that
// is not there, and from a Minka without the console.
func TestAMinkaWithoutTheNotes(t *testing.T) {
	e := withAConsole(t)
	board := e.fixture.Board.ID
	e.server.KnowsNoCoordinatorNotes = true
	for _, args := range [][]string{
		{"show", board}, {"history", board}, {"set", board, "Plan", "--expect", "none", "--session", "minka-13k"},
	} {
		env, r := e.runJSON("", append([]string{"boards", "coordinator", "notes"}, args...)...)
		expectCode(t, r, ExitNotFound)
		if !strings.HasSuffix(env.Error, "does not know the coordination notes yet") || env.Hint != coordinatorNotesUnknownHint || env.Retryable {
			t.Errorf("%v: %q, hint %q", args, env.Error, env.Hint)
		}
	}

	env, r := e.runJSON("", "boards", "coordinator", "claim", board, "--session", "another", "--json")
	expectCode(t, r, ExitOK)
	if namesField(env.Data, "notes") || commandOf(env, "notes") != "" || strings.Contains(env.Notice, "coordination notes") {
		t.Errorf("a claim on a Minka without notes names them: %s, notice %q", env.Data, env.Notice)
	}
}

// A claim carries what Minka says about the notes, and where there are any,
// a notice and a breadcrumb name the command that reads them.
func TestAClaimNamesTheNotesTheLastSessionLeft(t *testing.T) {
	e := newAgentEnv(t)
	board := e.fixture.Board.ID

	env, r := e.runJSON("", "boards", "coordinator", "claim", board, "--session", "minka-a")
	expectCode(t, r, ExitOK)
	var claim map[string]any
	if err := json.Unmarshal(env.Data, &claim); err != nil {
		t.Fatal(err)
	}
	if notes, named := claim["notes"]; !named || notes != nil || commandOf(env, "notes") != "" || strings.Contains(env.Notice, "coordination notes") {
		t.Errorf("a claim of a board without notes: %v, notice %q", claim["notes"], env.Notice)
	}

	expectCode(t, e.run("", "boards", "coordinator", "notes", "set", board, "Plan", "--expect", "none", "--session", "minka-a", "--json"), ExitOK)
	env, r = e.runJSON("", "boards", "coordinator", "claim", board, "--session", "minka-b")
	expectCode(t, r, ExitOK)
	var named struct{ Notes map[string]any }
	if err := json.Unmarshal(env.Data, &named); err != nil || named.Notes["session"] != "minka-a" || named.Notes["updatedAt"] == nil || named.Notes["body"] != nil {
		t.Errorf("the notes of a claim: %v: %s", err, env.Data)
	}
	show := "minka boards coordinator notes show " + board
	if commandOf(env, "notes") != show+" --json" || !strings.Contains(env.Notice, show) || !strings.Contains(env.Notice, "session minka-a") {
		t.Errorf("the claim names %q, notice %q", commandOf(env, "notes"), env.Notice)
	}
	if commandOf(env, "wait") == "" || commandOf(env, "release") == "" {
		t.Errorf("the claim lost a breadcrumb: %+v", env.Breadcrumbs)
	}
	if entries := e.entriesOfTheConsole(); len(entries) != 1 || entries[0].Text != "Session minka-b takes over from minka-a." {
		t.Errorf("the takeover is noted as %+v", entries)
	}
}
