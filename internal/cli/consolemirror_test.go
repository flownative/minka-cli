package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/flownative/minka-cli/internal/claimnote"
	"github.com/flownative/minka-cli/internal/fakeapi"
	"github.com/flownative/minka-cli/internal/readmark"
	"github.com/flownative/minka-cli/mod"
	"github.com/spf13/cobra"
)

const (
	coordinatingSession = "0b1f6a52-9c1e-4d1b-8a51-6f0f3c2d7e10"
	anotherSession      = "5d2c8e77-3a4b-4f60-9e12-b7a8c9d0e1f2"
)

// claimInSession claims the board of the fixture from inside a Claude Code
// session, and leaves the environment as that of a hook, which names none.
func (e *testEnv) claimInSession(session string) {
	e.t.Helper()
	e.vars[sessionVariable] = session
	defer delete(e.vars, sessionVariable)
	expectCode(e.t, e.run("", "boards", "coordinator", "claim", e.fixture.Board.ID, "--session", "minka-coordinator", "--json"), ExitOK)
}

// withAMirror is the agent of the fixture with the board claimed from inside
// a Claude Code session, on a machine where nobody set anything.
func withAMirror(t *testing.T) *testEnv {
	t.Helper()
	e := newAgentEnv(t)
	e.claimInSession(coordinatingSession)
	return e
}

// writeInSession writes an entry into the console of the fixture's board with
// the command, from inside a Claude Code session, or outside any where the
// session is empty.
func (e *testEnv) writeInSession(session string, args ...string) envelope {
	e.t.Helper()
	if session != "" {
		e.vars[sessionVariable] = session
		defer delete(e.vars, sessionVariable)
	}
	env, r := e.runJSON("", append([]string{"boards", "console", "write", e.fixture.Board.ID}, args...)...)
	expectCode(e.t, r, ExitOK)
	return env
}

// textsOfTheConsole are the texts of the entries, the oldest first.
func (e *testEnv) textsOfTheConsole() string {
	var texts []string
	for _, entry := range e.entriesOfTheConsole() {
		texts = append(texts, entry.Text)
	}
	return strings.Join(texts, " | ")
}

// stopInput is what Claude Code hands a hook at the end of a turn.
func stopInput(session, text string, more map[string]any) string {
	input := map[string]any{"session_id": session, "hook_event_name": "Stop", "stop_hook_active": false, "last_assistant_message": text}
	for name, value := range more {
		input[name] = value
	}
	content, _ := json.Marshal(input)
	return string(content)
}

// stopInputWithoutText is the input of a hook that does not say what the
// assistant said last, so that the transcript has to.
func stopInputWithoutText(session, transcript string) string {
	content, _ := json.Marshal(map[string]any{"session_id": session, "hook_event_name": "Stop", "transcript_path": transcript})
	return string(content)
}

// mirror runs the mirror as somebody who asks what it did.
func (e *testEnv) mirror(input string) map[string]any {
	e.t.Helper()
	env, r := e.runJSON(input, "boards", "console", "mirror")
	expectCode(e.t, r, ExitOK)
	if !env.OK {
		e.t.Fatalf("the mirror failed: %s", r.stdout)
	}
	return decode(e.t, env.Data)
}

func boardsOfAMirror(data map[string]any) []map[string]any {
	var boards []map[string]any
	for _, board := range data["boards"].([]any) {
		boards = append(boards, board.(map[string]any))
	}
	return boards
}

// consoleWrites are the entries the CLI sent to a console.
func (e *testEnv) consoleWrites() []map[string]any {
	e.t.Helper()
	var bodies []map[string]any
	for _, r := range e.server.WritingRequests() {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.Path, "/console") {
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

func (e *testEnv) notedFor(session string) []claimnote.Claim {
	e.t.Helper()
	claims, err := claimnote.Of(claimnote.Path(e.vars["MINKA_CONFIG"]), session)
	if err != nil {
		e.t.Fatal(err)
	}
	return claims
}

func (e *testEnv) entriesOfTheConsole() []*fakeapi.ConsoleEntry {
	return e.fixture.Board.Consoles[e.fixture.Bruno.ID].Entries
}

// The closing message of a turn of the session that claimed the board goes
// into the console as a status, with an identifier of its own, written by the
// account that claimed.
func TestTheClosingMessageOfTheCoordinatingSessionIsMirrored(t *testing.T) {
	e := withAMirror(t)
	data := e.mirror(stopInput(coordinatingSession, "Moved MNK-12 to review.\n\nNext: MNK-13.", nil))

	boards := boardsOfAMirror(data)
	if data["mirrored"] != true || data["session"] != coordinatingSession || len(boards) != 1 {
		t.Fatalf("data %v", data)
	}
	if boards[0]["boardId"] != e.fixture.Board.ID || boards[0]["mirrored"] != true || boards[0]["seq"] != float64(1) {
		t.Errorf("the board says %v", boards[0])
	}
	writes := e.consoleWrites()
	if len(writes) != 1 {
		t.Fatalf("%d entries were sent", len(writes))
	}
	if writes[0]["text"] != "Moved MNK-12 to review.\n\nNext: MNK-13." || writes[0]["kind"] != "status" {
		t.Errorf("the entry was sent as %v", writes[0])
	}
	if id, _ := writes[0]["clientEntryId"].(string); !uuidPattern.MatchString(id) {
		t.Errorf("the entry carried the identifier %q", id)
	}
	entries := e.entriesOfTheConsole()
	if len(entries) != 1 || entries[0].AuthorID != e.fixture.Agent.ID || entries[0].Kind != "status" || entries[0].Session != "minka-coordinator" {
		t.Errorf("the console holds %+v", entries)
	}
}

// The safeguard: the end of a turn of a session whose claim is not noted asks
// nothing of Minka, whatever it says. Every session on the machine runs this.
func TestASessionWithoutANoteAsksNothingOfMinka(t *testing.T) {
	e := withAMirror(t)
	before := len(e.server.Requests())

	data := e.mirror(stopInput(anotherSession, "Done with something else.", nil))
	if data["mirrored"] != false || !strings.Contains(data["reason"].(string), "no claim of this session") {
		t.Errorf("data %v", data)
	}
	if got := len(e.server.Requests()); got != before {
		t.Errorf("%d requests went out for a session that coordinates nothing", got-before)
	}

	// A machine on which nothing was ever claimed has not even the notes.
	fresh := newAgentEnv(t)
	data = fresh.mirror(stopInput(coordinatingSession, "Done.", nil))
	if data["mirrored"] != false || len(fresh.server.Requests()) != 0 {
		t.Errorf("data %v, %d requests", data, len(fresh.server.Requests()))
	}
}

// The mirror is on where nobody set anything: the session of an agent that
// claimed a board mirrors without a step anybody has to remember.
//
// The safeguard: switched off, nothing is mirrored and nothing is asked of
// Minka, until it is switched on again.
func TestTheMirrorIsOnUnlessItIsSwitchedOff(t *testing.T) {
	e := withAMirror(t)
	env, r := e.runJSON("", "config", "get", "console.mirror")
	expectCode(t, r, ExitOK)
	if decode(t, env.Data)["value"] != true {
		t.Errorf("unset, the setting reads %s", env.Data)
	}
	if data := e.mirror(stopInput(coordinatingSession, "Done.", nil)); data["mirrored"] != true {
		t.Fatalf("with nothing set the mirror says %v", data)
	}

	env, r = e.runJSON("", "config", "set", "console.mirror", "false")
	expectCode(t, r, ExitOK)
	if decode(t, env.Data)["value"] != false {
		t.Errorf("the setting reads %s", env.Data)
	}
	before := len(e.server.Requests())
	data := e.mirror(stopInput(coordinatingSession, "Done again.", nil))
	if data["mirrored"] != false || !strings.Contains(data["reason"].(string), "console.mirror is off") {
		t.Errorf("switched off, the mirror says %v", data)
	}
	if got := len(e.server.Requests()); got != before {
		t.Errorf("%d requests went out with the mirror off", got-before)
	}

	expectCode(t, e.run("", "config", "set", "console.mirror", "true", "--json"), ExitOK)
	if data := e.mirror(stopInput(coordinatingSession, "Done again.", nil)); data["mirrored"] != true {
		t.Errorf("switched on again, the mirror says %v", data)
	}
	expectCode(t, e.run("", "config", "set", "console.mirror", "yes", "--json"), ExitUsage)
}

// The safeguard: the closing message of a subagent is a report to the session
// that started it and never goes into the console; nor does the input of a
// hook of another event, whose text is no closing message.
func TestTheInputOfASubagentOrOfAnotherEventMirrorsNothing(t *testing.T) {
	e := withAMirror(t)
	for name, input := range map[string]string{
		"a subagent":        stopInput(coordinatingSession, "Report of a subagent.", map[string]any{"agent_id": "agent-abc123", "agent_type": "Explore"}),
		"a subagent's stop": stopInput(coordinatingSession, "Report.", map[string]any{"hook_event_name": "SubagentStop", "agent_id": "def456"}),
		"a failed turn":     stopInput(coordinatingSession, "API Error: Rate limit reached", map[string]any{"hook_event_name": "StopFailure"}),
	} {
		if data := e.mirror(input); data["mirrored"] != false || len(boardsOfAMirror(data)) != 0 {
			t.Errorf("%s: data %v", name, data)
		}
	}
	if writes := e.consoleWrites(); len(writes) != 0 {
		t.Errorf("entries were sent: %v", writes)
	}
	// A hook that names no agent, as null, is the main conversation's.
	if data := e.mirror(stopInput(coordinatingSession, "Done.", map[string]any{"agent_id": nil})); data["mirrored"] != true {
		t.Errorf("data %v", data)
	}
}

// The safeguard: a turn that ended without a new text does not mirror the
// previous one again. A new text goes in, and so does the old one after it.
func TestTheSameTextIsNotMirroredTwiceInARow(t *testing.T) {
	e := withAMirror(t)
	e.mirror(stopInput(coordinatingSession, "One.", nil))
	data := e.mirror(stopInput(coordinatingSession, "One.", nil))
	if boards := boardsOfAMirror(data); data["mirrored"] != false || len(boards) != 1 || !strings.Contains(boards[0]["reason"].(string), "same text") {
		t.Errorf("the second end of a turn says %v", data)
	}
	if len(e.consoleWrites()) != 1 {
		t.Fatalf("%d entries were sent for one text", len(e.consoleWrites()))
	}

	e.mirror(stopInput(coordinatingSession, "Two.", nil))
	e.mirror(stopInput(coordinatingSession, "One.", nil))
	var texts []string
	for _, entry := range e.entriesOfTheConsole() {
		texts = append(texts, entry.Text)
	}
	if strings.Join(texts, " ") != "One. Two. One." {
		t.Errorf("the console holds %v", texts)
	}

	// A claim renewed by the same session does not forget what it mirrored.
	e.claimInSession(coordinatingSession)
	if data := e.mirror(stopInput(coordinatingSession, "One.", nil)); data["mirrored"] != false {
		t.Errorf("after a renewed claim the same text went in again: %v", data)
	}
}

// A text that did not arrive counts as not mirrored: the end of the next turn
// sends it again, even where that turn said nothing new.
func TestATextThatDidNotArriveIsSentAgain(t *testing.T) {
	e := withAMirror(t)
	e.server.FailNextWriteWith("/console", http.StatusBadGateway)
	if data := e.mirror(stopInput(coordinatingSession, "One.", nil)); data["mirrored"] != false {
		t.Fatalf("data %v", data)
	}
	if data := e.mirror(stopInput(coordinatingSession, "One.", nil)); data["mirrored"] != true {
		t.Errorf("data %v", data)
	}
	if entries := e.entriesOfTheConsole(); len(entries) != 1 {
		t.Errorf("the console holds %d entries", len(entries))
	}
}

// The safeguard: the note follows the claim. The claim of another session
// replaces it, a claim from outside any session and a release remove it.
func TestTheNoteFollowsTheClaim(t *testing.T) {
	e := withAMirror(t)
	if noted := e.notedFor(coordinatingSession); len(noted) != 1 || noted[0].Board != e.fixture.Board.ID || noted[0].Account != e.server.URL {
		t.Fatalf("the claim is noted as %+v", noted)
	}

	e.claimInSession(anotherSession)
	if len(e.notedFor(coordinatingSession)) != 0 || len(e.notedFor(anotherSession)) != 1 {
		t.Fatalf("after the claim of another session: %+v, %+v", e.notedFor(coordinatingSession), e.notedFor(anotherSession))
	}
	if data := e.mirror(stopInput(coordinatingSession, "From the old session.", nil)); data["mirrored"] != false {
		t.Errorf("the session that handed over still mirrors: %v", data)
	}
	if data := e.mirror(stopInput(anotherSession, "From the new session.", nil)); data["mirrored"] != true {
		t.Errorf("the session that took over does not mirror: %v", data)
	}

	expectCode(t, e.run("", "boards", "coordinator", "release", e.fixture.Board.ID, "--json"), ExitOK)
	if len(e.notedFor(anotherSession)) != 0 {
		t.Fatalf("a release left the note: %+v", e.notedFor(anotherSession))
	}
	before := len(e.server.Requests())
	if data := e.mirror(stopInput(anotherSession, "After the release.", nil)); data["mirrored"] != false || len(e.server.Requests()) != before {
		t.Errorf("after a release: %v, %d requests", data, len(e.server.Requests())-before)
	}

	e.claimInSession(coordinatingSession)
	expectCode(t, e.run("", "boards", "coordinator", "claim", e.fixture.Board.ID, "--session", "at-a-terminal", "--json"), ExitOK)
	if len(e.notedFor(coordinatingSession)) != 0 {
		t.Errorf("a claim from outside any session left the note: %+v", e.notedFor(coordinatingSession))
	}
}

// A claim stands whether or not it could be noted: notes that cannot be
// written are a notice.
func TestNotesThatCannotBeWrittenAreANoticeOfTheClaim(t *testing.T) {
	e := newAgentEnv(t)
	notes := claimnote.Path(e.vars["MINKA_CONFIG"])
	if err := os.MkdirAll(notes, 0o700); err != nil {
		t.Fatal(err)
	}
	e.vars[sessionVariable] = coordinatingSession
	env, r := e.runJSON("", "boards", "coordinator", "claim", e.fixture.Board.ID, "--session", "minka-coordinator")
	expectCode(t, r, ExitOK)
	if !env.OK || !strings.Contains(env.Notice, "the claim stands") || !strings.Contains(env.Notice, "could not note") {
		t.Errorf("the claim says %q", env.Notice)
	}
	if e.fixture.Board.Coordinators[e.fixture.Agent.ID] == nil {
		t.Error("the board was not claimed")
	}

	env, r = e.runJSON("", "boards", "coordinator", "release", e.fixture.Board.ID)
	expectCode(t, r, ExitOK)
	if !strings.Contains(env.Notice, "the board is released") {
		t.Errorf("the release says %q", env.Notice)
	}
}

// The safeguard: the end of a turn is no place to fail. Whatever the mirror
// meets, it exits 0, and unless it is asked it prints nothing, since Claude
// Code reads what a hook prints as its answer.
func TestTheMirrorNeverFailsAndSaysNothingUnasked(t *testing.T) {
	input := stopInput(coordinatingSession, "Done.", nil)
	cases := map[string]struct {
		prepare func(e *testEnv)
		input   string
		reason  string
	}{
		"mirrored":             {func(*testEnv) {}, input, ""},
		"no console":           {func(e *testEnv) { e.fixture.Board.Consoles = nil }, input, "consoleNotOpened"},
		"a Minka without one":  {func(e *testEnv) { e.server.KnowsNoConsole = true }, input, "does not know the coordinator console"},
		"the claim lapsed":     {func(e *testEnv) { delete(e.fixture.Board.Coordinators, e.fixture.Agent.ID) }, input, "consoleClaimMissing"},
		"an archived area":     {func(e *testEnv) { e.fixture.Area.Archived = true }, input, "areaArchived"},
		"a failing server":     {func(e *testEnv) { e.server.FailNextWriteWith("/console", http.StatusBadGateway) }, input, "Bad Gateway"},
		"no server":            {func(e *testEnv) { e.server.Close() }, input, ""},
		"a revoked token":      {func(e *testEnv) { delete(e.server.Tokens, e.fixture.AgentToken) }, input, ""},
		"another token":        {func(e *testEnv) { e.vars["MINKA_TOKEN"] = e.fixture.Token }, input, "another token"},
		"an argument too many": {func(*testEnv) {}, input, ""},
		"not signed in":        {func(e *testEnv) { delete(e.vars, "MINKA_TOKEN") }, input, "not signed in"},
		"no input":             {func(*testEnv) {}, "", "no input of a hook"},
		"input that is none":   {func(*testEnv) {}, "{half", "no input of a hook"},
		"no session":           {func(*testEnv) {}, `{"last_assistant_message": "Done."}`, "names no session"},
		"an odd session":       {func(*testEnv) {}, stopInput("../../etc", "Done.", nil), "names no session"},
		"no text":              {func(*testEnv) {}, stopInput(coordinatingSession, " \n", nil), "without a text"},
		"notes that are none": {func(e *testEnv) {
			if err := os.WriteFile(claimnote.Path(e.vars["MINKA_CONFIG"]), []byte("{half"), 0o600); err != nil {
				e.t.Fatal(err)
			}
		}, input, "cannot be read"},
		"a configuration that is none": {func(e *testEnv) { e.writeConfig("{half") }, input, "configuration cannot be read"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			e := withAMirror(t)
			c.prepare(e)
			args := []string{"boards", "console", "mirror"}
			if name == "an argument too many" {
				args = append(args, "now", "--at-once")
			}
			silent := e.run(c.input, args...)
			if silent.code != ExitOK || silent.stdout != "" || silent.stderr != "" {
				t.Errorf("unasked it exits %d and prints %q and %q", silent.code, silent.stdout, silent.stderr)
			}

			if name == "an argument too many" {
				// A mistake in the command line is silent for whoever asks
				// as well: the flags that ask may be the mistake.
				return
			}
			e = withAMirror(t)
			c.prepare(e)
			r := e.run(c.input, "boards", "console", "mirror", "--json")
			var env envelope
			if err := json.Unmarshal([]byte(r.stdout), &env); err != nil || r.code != ExitOK || !env.OK {
				t.Fatalf("asked it exits %d and prints %s", r.code, r.stdout)
			}
			if c.reason != "" && !strings.Contains(r.stdout, c.reason) {
				t.Errorf("it does not say %q: %s", c.reason, r.stdout)
			}
			if strings.Contains(r.stdout, e.fixture.AgentToken) {
				t.Errorf("the output carries the token: %s", r.stdout)
			}
		})
	}
}

// The safeguard: a closing message longer than an entry may be is cut to
// what Minka takes, counted as Minka counts, and ends in the mark of a cut.
func TestALongTextIsCutToWhatMinkaTakes(t *testing.T) {
	e := withAMirror(t)
	long := strings.Repeat("Zeile für Zeile, über das Maß.\r\n", 700)
	if utf8.RuneCountInString(long) <= maxConsoleEntryLength {
		t.Fatal("the text of the test is not too long")
	}
	data := e.mirror(stopInput(coordinatingSession, long, nil))
	if data["mirrored"] != true || data["cut"] != true {
		t.Fatalf("data %v", data)
	}
	entries := e.entriesOfTheConsole()
	if len(entries) != 1 {
		t.Fatalf("the console holds %d entries", len(entries))
	}
	text := entries[0].Text
	if got := utf8.RuneCountInString(text); got != maxConsoleEntryLength || !strings.HasSuffix(text, "…") || !strings.HasPrefix(text, "Zeile für Zeile, über das Maß.\nZeile") {
		t.Errorf("the entry holds %d characters and ends in %q", got, text[len(text)-12:])
	}

	// A text of exactly the length Minka takes goes in whole: two characters
	// of a line break count as the one Minka stores, and a character of
	// several bytes as one.
	for name, whole := range map[string]string{
		"line breaks": strings.Repeat("a\r\n", maxConsoleEntryLength/2),
		"umlauts":     strings.Repeat("ä", maxConsoleEntryLength),
	} {
		data = e.mirror(stopInput(coordinatingSession, whole, nil))
		if data["mirrored"] != true || data["cut"] != false {
			t.Errorf("a text of %s that fits: %v", name, data)
		}
	}
}

// The safeguard: what Minka refuses in an entry is taken out before the text
// is sent, so that one odd character does not lose the closing message.
func TestWhatMinkaRefusesIsTakenOutOfTheText(t *testing.T) {
	e := withAMirror(t)
	odd := "Bell\a, escape\x1b[31m, null\x00, tab\tand break\nkept. " +
		"Override\u202e, zero width\u200b, mark\ufeff, hyphen\u00ad, tag\U000e0041, selector\U000e0100. " +
		"Joiners\u200d\u200c\u200d and selectors\ufe0f\ufe0e, a family 👨\u200d👩\u200d👧 and a heart ❤\ufe0f stay. " +
		"Joiners around what goes\u200d\u200b\u200d."
	want := "Bell, escape[31m, null, tab\tand break\nkept. " +
		"Override, zero width, mark, hyphen, tag, selector. " +
		"Joiners\u200d and selectors\ufe0f, a family 👨\u200d👩\u200d👧 and a heart ❤\ufe0f stay. " +
		"Joiners around what goes\u200d."

	data := e.mirror(stopInput(coordinatingSession, odd, nil))
	if data["mirrored"] != true || data["removedCharacters"] != float64(14) {
		t.Fatalf("data %v", data)
	}
	if entries := e.entriesOfTheConsole(); len(entries) != 1 || entries[0].Text != want {
		t.Errorf("the console holds %q", entries[0].Text)
	}

	// A text that is nothing but such characters is no text.
	if data := e.mirror(stopInput(coordinatingSession, "\u200b\x00 \n", nil)); data["mirrored"] != false || !strings.Contains(data["reason"].(string), "without a text") {
		t.Errorf("data %v", data)
	}
}

// The safeguard: a note with nothing behind it is taken out, so that the
// session stops asking; a claim that lapsed keeps its note, since the next
// wait renews the claim, and so does an answer that is not Minka's own.
func TestANoteWithNothingBehindItIsTakenOut(t *testing.T) {
	for name, c := range map[string]struct {
		prepare func(e *testEnv)
		stays   bool
	}{
		"no console":            {func(e *testEnv) { e.fixture.Board.Consoles = nil }, false},
		"no board":              {func(e *testEnv) { e.fixture.Board.Trashed = true }, false},
		"the claim lapsed":      {func(e *testEnv) { delete(e.fixture.Board.Coordinators, e.fixture.Agent.ID) }, true},
		"an archived area":      {func(e *testEnv) { e.fixture.Area.Archived = true }, true},
		"a Minka without one":   {func(e *testEnv) { e.server.KnowsNoConsole = true }, true},
		"a server that failed":  {func(e *testEnv) { e.server.FailNextWriteWith("/console", http.StatusBadGateway) }, true},
		"a token Minka refuses": {func(e *testEnv) { delete(e.server.Tokens, e.fixture.AgentToken) }, true},
	} {
		t.Run(name, func(t *testing.T) {
			e := withAMirror(t)
			c.prepare(e)
			data := e.mirror(stopInput(coordinatingSession, "Done.", nil))
			boards := boardsOfAMirror(data)
			if data["mirrored"] != false || len(boards) != 1 || boards[0]["noteRemoved"] != !c.stays {
				t.Fatalf("data %v", data)
			}
			if got := len(e.notedFor(coordinatingSession)) == 1; got != c.stays {
				t.Errorf("the note stays: %t, want %t", got, c.stays)
			}
			if c.stays {
				return
			}
			before := len(e.server.Requests())
			e.mirror(stopInput(coordinatingSession, "Done once more.", nil))
			if got := len(e.server.Requests()); got != before {
				t.Errorf("%d requests went out after the note was taken out", got-before)
			}
		})
	}
}

// Where the input does not say what the assistant said last, the mirror takes
// the closing message from the end of the transcript, past the turns of
// subagents and lines that are no JSON.
func TestTheTextIsReadFromTheTranscriptWhereTheInputHasNone(t *testing.T) {
	e := withAMirror(t)
	transcript := filepath.Join(t.TempDir(), "transcript.jsonl")
	lines := []string{
		`{"type":"user","message":{"role":"user","content":"Go on"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"On the way to a tool."}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{}}]}}`,
		`{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"thinking","thinking":"Hm."},{"type":"text","text":"The closing"},{"type":"text","text":"message."}]}}`,
		`{"type":"assistant","isSidechain":true,"message":{"role":"assistant","content":[{"type":"text","text":"A subagent's report."}]}}`,
		`{half a line`,
	}
	if err := os.WriteFile(transcript, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}

	data := e.mirror(stopInputWithoutText(coordinatingSession, transcript))
	if data["mirrored"] != true {
		t.Fatalf("data %v", data)
	}
	if entries := e.entriesOfTheConsole(); len(entries) != 1 || entries[0].Text != "The closing\nmessage." {
		t.Errorf("the console holds %+v", entries[0])
	}

	// The text of the input outweighs the transcript, and a transcript that
	// is not there is a turn without a text.
	e.mirror(stopInput(coordinatingSession, "Said in the input.", map[string]any{"transcript_path": transcript}))
	if entries := e.entriesOfTheConsole(); len(entries) != 2 || entries[1].Text != "Said in the input." {
		t.Errorf("the console holds %d entries", len(entries))
	}
	data = e.mirror(stopInputWithoutText(coordinatingSession, filepath.Join(t.TempDir(), "none.jsonl")))
	if data["mirrored"] != false || !strings.Contains(data["reason"].(string), "without a text") {
		t.Errorf("data %v", data)
	}
}

// The safeguard: an input that says the assistant said nothing at the end of
// the turn is a turn without a text. The transcript is not asked then: what
// stands in it is what the assistant said on its way, not at the end.
func TestAnInputThatSaysNothingWasSaidIsNotFilledFromTheTranscript(t *testing.T) {
	e := withAMirror(t)
	transcript := filepath.Join(t.TempDir(), "transcript.jsonl")
	lines := []string{
		`{"type":"user","message":{"role":"user","content":"A notification came in"}}`,
		`{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"Nothing to do, said at the end."}]}}`,
	}
	if err := os.WriteFile(transcript, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := 0
	watch := func(a *app) {
		a.readTranscript = func(path string) string { asked++; return lastAssistantText(path) }
	}
	for name, text := range map[string]any{"empty": "", "white space": " \n"} {
		r := e.runWith(watch, stopInput(coordinatingSession, "", map[string]any{"last_assistant_message": text, "transcript_path": transcript}), "boards", "console", "mirror", "--json")
		if r.code != ExitOK || !strings.Contains(r.stdout, "without a text") || asked != 0 || len(e.entriesOfTheConsole()) != 0 {
			t.Errorf("%s: it prints %s, asked the transcript %d times, the console holds %d entries", name, r.stdout, asked, len(e.entriesOfTheConsole()))
		}
	}
}

// The safeguard: a transcript is read last, only for a session whose claim
// is noted and only with the mirror on. Every session on the machine ends
// its turns here, and the file grows with the session.
func TestATranscriptIsReadOnlyForASessionWithANote(t *testing.T) {
	e := withAMirror(t)
	transcript := filepath.Join(t.TempDir(), "transcript.jsonl")
	if err := os.WriteFile(transcript, []byte(`{"type":"assistant","message":{"content":[{"type":"text","text":"Done."}]}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	asked := 0
	watch := func(a *app) {
		a.readTranscript = func(path string) string { asked++; return lastAssistantText(path) }
	}
	run := func(session string) {
		t.Helper()
		expectCode(t, e.runWith(watch, stopInputWithoutText(session, transcript), "boards", "console", "mirror"), ExitOK)
	}

	run(anotherSession)
	if asked != 0 {
		t.Errorf("the transcript of a session without a note was read %d times", asked)
	}
	expectCode(t, e.run("", "config", "set", "console.mirror", "false", "--json"), ExitOK)
	run(coordinatingSession)
	if asked != 0 {
		t.Errorf("with the mirror off the transcript was read %d times", asked)
	}
	expectCode(t, e.run("", "config", "set", "console.mirror", "true", "--json"), ExitOK)
	run(coordinatingSession)
	if asked != 1 || len(e.entriesOfTheConsole()) != 1 {
		t.Errorf("for the session of the note the transcript was read %d times, and the console holds %d entries", asked, len(e.entriesOfTheConsole()))
	}
}

// The safeguard: what an earlier turn said is not what this one said, and a
// sentence on the way to a tool is not what the turn said at its end. A turn
// that wrote no text since its prompt and its last tool call mirrors nothing;
// the result of a tool is no prompt.
func TestOnlyTheClosingTextOfThisTurnIsReadFromTheTranscript(t *testing.T) {
	said := func(text string) string {
		return `{"type":"assistant","message":{"role":"assistant","content":[{"type":"text","text":"` + text + `"}]}}`
	}
	const (
		prompt     = `{"type":"user","message":{"role":"user","content":"Go on"}}`
		toolCall   = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{}}]}}`
		toolResult = `{"type":"user","message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"t1","content":"ok"}]}}`
		thinking   = `{"type":"assistant","message":{"role":"assistant","content":[{"type":"thinking","thinking":"Hm."}]}}`
		subagent   = `{"type":"user","isSidechain":true,"message":{"role":"user","content":"Look this up"}}`
	)
	for name, c := range map[string]struct {
		lines []string
		want  string
	}{
		"a prompt as a string":             {[]string{said("Earlier."), prompt, toolCall, toolResult}, ""},
		"a prompt as blocks":               {[]string{said("Earlier."), `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"Go on"}]}}`, thinking}, ""},
		"a text since the prompt":          {[]string{said("Earlier."), prompt, toolCall, toolResult, said("This turn.")}, "This turn."},
		"the result of a tool":             {[]string{prompt, toolCall, toolResult, thinking, said("After the tool.")}, "After the tool."},
		"a sentence on the way to a tool":  {[]string{prompt, said("Let me look at the notification."), toolCall, toolResult, thinking}, ""},
		"a sentence in the line of a call": {[]string{prompt, `{"type":"assistant","message":{"content":[{"type":"text","text":"Let me look."},{"type":"tool_use","id":"t1","name":"Bash","input":{}}]}}`, toolResult}, ""},
		"the prompt for a subagent":        {[]string{prompt, said("Before the subagent."), subagent}, "Before the subagent."},
		"a call without its result":        {[]string{prompt, said("Let me look."), toolCall}, ""},
	} {
		transcript := filepath.Join(t.TempDir(), "transcript.jsonl")
		if err := os.WriteFile(transcript, []byte(strings.Join(c.lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := lastAssistantText(transcript); got != c.want {
			t.Errorf("%s: the text of the turn reads %q, want %q", name, got, c.want)
		}
	}
}

// Only the end of a transcript is searched, and the line the search starts
// in the middle of is passed over.
func TestOnlyTheEndOfATranscriptIsRead(t *testing.T) {
	transcript := filepath.Join(t.TempDir(), "transcript.jsonl")
	early := `{"type":"assistant","message":{"content":[{"type":"text","text":"Far back."}]}}`
	filler := `{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"` + strings.Repeat("x", transcriptTail) + `"}]}}`
	if err := os.WriteFile(transcript, []byte(early+"\n"+filler+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := lastAssistantText(transcript); got != "" {
		t.Errorf("a text before the end was found: %q", got)
	}

	late := `{"type":"assistant","message":{"content":[{"type":"text","text":"At the end."}]}}`
	if err := os.WriteFile(transcript, []byte(early+"\n"+filler+"\n"+late+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := lastAssistantText(transcript); got != "At the end." {
		t.Errorf("the text at the end reads %q", got)
	}
}

// A board is mirrored with the account that claimed it, whatever the
// environment of the hook names, and a session that claimed boards with two
// accounts mirrors into both.
func TestEveryBoardIsMirroredWithTheAccountThatClaimedIt(t *testing.T) {
	e, other, otherFixture := withProfiles(t)
	e.vars[sessionVariable] = coordinatingSession
	expectCode(t, e.run("", "boards", "coordinator", "claim", e.fixture.Board.ID, "--session", "minka-coordinator", "--profile", "agent", "--json"), ExitOK)
	expectCode(t, e.run("", "boards", "coordinator", "claim", otherFixture.Board.ID, "--session", "minka-coordinator", "--profile", "familie", "--json"), ExitOK)
	delete(e.vars, sessionVariable)

	// The hook's environment names the default profile, a person's.
	e.vars["MINKA_PROFILE"] = "work"
	data := e.mirror(stopInput(coordinatingSession, "Done on both.", nil))
	if boards := boardsOfAMirror(data); len(boards) != 2 || boards[0]["mirrored"] != true || boards[1]["mirrored"] != true ||
		boards[0]["account"] != "agent" || boards[1]["account"] != "familie" {
		t.Fatalf("data %v", data)
	}
	for server, fixture := range map[*fakeapi.Server]*fakeapi.Fixture{e.server: e.fixture, other: otherFixture} {
		written := false
		for _, request := range server.WritingRequests() {
			if request.Method != http.MethodPost || !strings.HasSuffix(request.Path, "/console") {
				continue
			}
			written = true
			if got := request.Header.Get("Authorization"); got != "Bearer "+fixture.AgentToken {
				t.Errorf("an entry was sent with %q", got)
			}
		}
		if !written {
			t.Errorf("no entry reached %s", server.URL)
		}
	}
}

// What the mod runs at the end of a turn is a command this minka has, given
// the words the mod gives it, and Claude Code waits for it longer than it
// takes to give up by itself, the moment it waits for an outcome included.
func TestTheHookOfTheModRunsTheMirrorAsItIsBuilt(t *testing.T) {
	files, err := mod.Files("minka")
	if err != nil {
		t.Fatal(err)
	}
	var hooks struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
				Timeout int    `json:"timeout"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(files["minka-heartbeat/hooks/hooks.json"], &hooks); err != nil {
		t.Fatal(err)
	}
	if len(hooks.Hooks["Stop"]) != 1 || len(hooks.Hooks["Stop"][0].Hooks) != 1 {
		t.Fatalf("the hooks at the end of a turn are %+v", hooks.Hooks)
	}
	hook := hooks.Hooks["Stop"][0].Hooks[0]
	_, run, guarded := strings.Cut(hook.Command, "; ")
	words := strings.Fields(run)
	if !guarded || len(words) < 2 || words[0] != "minka" {
		t.Fatalf("the hook runs %q", hook.Command)
	}
	if time.Duration(hook.Timeout)*time.Second <= mirrorTimeout+mirrorGrace {
		t.Errorf("Claude Code gives the mirror %d seconds, and it takes up to %s by itself", hook.Timeout, mirrorTimeout+mirrorGrace)
	}

	e := withAMirror(t)
	r := e.run(stopInput(coordinatingSession, "Done.", nil), words[1:]...)
	if r.code != ExitOK || r.stdout != "" || r.stderr != "" {
		t.Errorf("the command of the hook exits %d and prints %q and %q", r.code, r.stdout, r.stderr)
	}
	if entries := e.entriesOfTheConsole(); len(entries) != 1 || entries[0].Text != "Done." {
		t.Errorf("the console holds %d entries", len(entries))
	}
}

// The safeguard: a host that takes the request and never answers holds the
// end of a turn up for the time the mirror gives itself and no longer, and
// that is no failure either.
func TestAHostThatDoesNotAnswerIsGivenUpOn(t *testing.T) {
	e := withAMirror(t)
	released := make(chan struct{})
	silent := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-released }))
	t.Cleanup(silent.Close)
	t.Cleanup(func() { close(released) })
	if err := claimnote.Keep(t.Context(), claimnote.Path(e.vars["MINKA_CONFIG"]), silent.URL, e.fixture.Board.ID, anotherSession, "minka-coordinator", readmark.Reader(e.vars["MINKA_TOKEN"]), time.Now()); err != nil {
		t.Fatal(err)
	}
	e.vars["MINKA_HOST"] = silent.URL

	began := time.Now()
	r := e.runWith(func(a *app) { a.mirrorWait = 200 * time.Millisecond }, stopInput(anotherSession, "Done.", nil), "boards", "console", "mirror", "--json")
	if took := time.Since(began); took > mirrorTimeout/2 {
		t.Errorf("the mirror waited %s for a host that does not answer", took)
	}
	var env envelope
	if err := json.Unmarshal([]byte(r.stdout), &env); err != nil || r.code != ExitOK || !env.OK {
		t.Fatalf("it exits %d and prints %s", r.code, r.stdout)
	}
	boards := boardsOfAMirror(decode(t, env.Data))
	if len(boards) != 1 || boards[0]["mirrored"] != false || boards[0]["noteRemoved"] != false {
		t.Errorf("data %s", env.Data)
	}
}

// The safeguard: only the claim of an agent is noted. What a session says
// would go into the console of a person as that person's own word.
func TestTheClaimOfAHumanIsNotNoted(t *testing.T) {
	e := withAMirror(t)
	e.as(e.fixture.Token).claimInSession(anotherSession)
	if len(e.notedFor(anotherSession)) != 0 || len(e.notedFor(coordinatingSession)) != 0 {
		t.Fatalf("the claim of a person left notes: %+v, %+v", e.notedFor(anotherSession), e.notedFor(coordinatingSession))
	}
	before := len(e.server.Requests())
	if data := e.mirror(stopInput(anotherSession, "Done.", nil)); data["mirrored"] != false || len(e.server.Requests()) != before {
		t.Errorf("the session of a person mirrors: %v, %d requests", data, len(e.server.Requests())-before)
	}
	if entries := e.entriesOfTheConsole(); len(entries) != 0 {
		t.Errorf("the console holds %d entries", len(entries))
	}
}

// The safeguard: a note stands for the token that claimed. A profile that
// was signed in anew with another token mirrors nothing, asks nothing of
// Minka and loses the note.
func TestANoteStandsForTheTokenThatClaimed(t *testing.T) {
	e, _, _ := withProfiles(t)
	e.vars[sessionVariable] = coordinatingSession
	expectCode(t, e.run("", "boards", "coordinator", "claim", e.fixture.Board.ID, "--session", "minka-coordinator", "--profile", "agent", "--json"), ExitOK)
	delete(e.vars, sessionVariable)
	if noted := e.notedFor(coordinatingSession); len(noted) != 1 || noted[0].Note.Reader != readmark.Reader(e.fixture.AgentToken) {
		t.Fatalf("the claim is noted as %+v", noted)
	}
	content, err := os.ReadFile(claimnote.Path(e.vars["MINKA_CONFIG"]))
	if err != nil || strings.Contains(string(content), e.fixture.AgentToken) {
		t.Fatalf("the notes hold the token, or cannot be read: %v", err)
	}

	// The profile now signs in as the person.
	expectCode(t, e.run(e.fixture.Token, "auth", "login", "--profile", "agent", "--host", e.server.URL, "--with-token"), ExitOK)
	before := len(e.server.Requests())
	data := e.mirror(stopInput(coordinatingSession, "Done.", nil))
	boards := boardsOfAMirror(data)
	if data["mirrored"] != false || len(boards) != 1 || boards[0]["noteRemoved"] != true || !strings.Contains(boards[0]["reason"].(string), "another token") {
		t.Fatalf("data %v", data)
	}
	if got := len(e.server.Requests()); got != before {
		t.Errorf("%d requests went out with another token", got-before)
	}
	if len(e.notedFor(coordinatingSession)) != 0 {
		t.Error("the note stayed")
	}
	if console := e.fixture.Board.Consoles[e.fixture.Bruno.ID]; console != nil && len(console.Entries) != 0 {
		t.Errorf("the console holds %d entries", len(console.Entries))
	}
}

// The safeguard: a text that is sent again goes out with the identifier of
// the first try, so that a try whose answer got lost is not a second entry.
// Another text is another entry.
func TestATextSentAgainIsTheSameEntry(t *testing.T) {
	e := withAMirror(t)
	e.server.FailNextWriteWith("/console", http.StatusBadGateway)
	e.mirror(stopInput(coordinatingSession, "Zero, which never arrives.", nil))
	for range 2 {
		e.server.FailNextWriteWith("/console", http.StatusBadGateway)
		e.mirror(stopInput(coordinatingSession, "One.", nil))
	}
	e.mirror(stopInput(coordinatingSession, "One.", nil))
	e.mirror(stopInput(coordinatingSession, "Two.", nil))
	e.mirror(stopInput(coordinatingSession, "One.", nil))

	var ids []string
	for _, write := range e.consoleWrites() {
		ids = append(ids, write["clientEntryId"].(string))
	}
	if len(ids) != 6 || ids[1] != ids[2] || ids[2] != ids[3] {
		t.Fatalf("the tries of one text went out as %v", ids)
	}
	if ids[1] == ids[0] || ids[4] == ids[3] || ids[5] == ids[3] || ids[5] == ids[4] {
		t.Errorf("another text, or the same one after it arrived, went out with an identifier used before: %v", ids)
	}
	if entries := e.entriesOfTheConsole(); len(entries) != 3 {
		t.Errorf("the console holds %d entries", len(entries))
	}
}

// readsAreCounted is an input that says how often it was read.
type readsAreCounted struct {
	io.Reader
	reads int
}

func (r *readsAreCounted) Read(p []byte) (int, error) {
	r.reads++
	return r.Reader.Read(p)
}

// The safeguard: with the mirror off, nothing of a turn is looked at, the
// input of the hook included.
func TestWithTheMirrorOffTheInputIsNotRead(t *testing.T) {
	e := withAMirror(t)
	expectCode(t, e.run("", "config", "set", "console.mirror", "false", "--json"), ExitOK)
	input := &readsAreCounted{Reader: strings.NewReader(stopInput(coordinatingSession, "Done.", nil))}
	r := e.runWith(func(a *app) { a.stdin = input }, "", "boards", "console", "mirror")
	if r.code != ExitOK || input.reads != 0 {
		t.Errorf("it exits %d and read the input %d times", r.code, input.reads)
	}

	expectCode(t, e.run("", "config", "set", "console.mirror", "true", "--json"), ExitOK)
	e.runWith(func(a *app) { a.stdin = input }, "", "boards", "console", "mirror")
	if input.reads == 0 || len(e.entriesOfTheConsole()) != 1 {
		t.Errorf("switched on, the input was read %d times and the console holds %d entries", input.reads, len(e.entriesOfTheConsole()))
	}
}

// The safeguard: an input longer than the mirror reads is no input, and
// nothing of it is sent.
func TestAnInputBeyondTheBoundIsNotMirrored(t *testing.T) {
	e := withAMirror(t)
	before := len(e.server.Requests())
	data := e.mirror(stopInput(coordinatingSession, "Done.", map[string]any{"padding": strings.Repeat("x", maxHookInputBytes)}))
	if data["mirrored"] != false || !strings.Contains(data["reason"].(string), "longer than") || len(e.server.Requests()) != before {
		t.Errorf("data %v, %d requests", data, len(e.server.Requests())-before)
	}
}

// A line break of one carriage return stays a line break.
func TestALoneCarriageReturnIsALineBreak(t *testing.T) {
	e := withAMirror(t)
	e.mirror(stopInput(coordinatingSession, "One\rTwo\r\nThree\nFour", nil))
	if entries := e.entriesOfTheConsole(); len(entries) != 1 || entries[0].Text != "One\nTwo\nThree\nFour" {
		t.Errorf("the console holds %q", entries[0].Text)
	}
}

// The safeguard: an input that never ends holds the end of a turn up for the
// time the mirror gives itself and no longer, silently and with exit 0.
func TestAnInputThatNeverEndsIsGivenUpOn(t *testing.T) {
	e := withAMirror(t)
	never, hold := io.Pipe()
	t.Cleanup(func() { hold.Close() })

	began := time.Now()
	r := e.runWith(func(a *app) { a.stdin, a.mirrorWait = never, 200*time.Millisecond }, "", "boards", "console", "mirror")
	if took := time.Since(began); took > mirrorTimeout/2 {
		t.Errorf("the mirror waited %s for an input that never ends", took)
	}
	if r.code != ExitOK || r.stdout != "" || r.stderr != "" {
		t.Errorf("it exits %d and prints %q and %q", r.code, r.stdout, r.stderr)
	}

	r = e.runWith(func(a *app) { a.stdin, a.mirrorWait = never, 200*time.Millisecond }, "", "boards", "console", "mirror", "--json")
	if r.code != ExitOK || !strings.Contains(r.stdout, "gave up after") {
		t.Errorf("asked it exits %d and prints %s", r.code, r.stdout)
	}
}

// faults is an input that makes minka fail in itself.
type faults struct{}

func (faults) Read([]byte) (int, error) { panic("a fault of minka") }

// The safeguard: a fault of minka itself exits 0 and prints nothing, where
// the turn is mirrored and where the command speaks. A hook that exits 2
// keeps a session from ending its turn.
func TestAFaultOfMinkaIsNoFailureOfTheHook(t *testing.T) {
	e := withAMirror(t)
	input := stopInput(coordinatingSession, "Done.", nil)
	for name, configure := range map[string]func(a *app){
		"while mirroring": func(a *app) { a.stdin = faults{} },
		"while speaking":  func(a *app) { a.stdoutIsTerminal = func() bool { panic("a fault of minka") } },
	} {
		r := e.runWith(configure, input, "boards", "console", "mirror")
		if r.code != ExitOK || r.stdout != "" || r.stderr != "" {
			t.Errorf("%s: it exits %d and prints %q and %q", name, r.code, r.stdout, r.stderr)
		}
	}
	r := e.runWith(func(a *app) { a.stdin = faults{} }, input, "boards", "console", "mirror", "--json")
	if r.code != ExitOK || !strings.Contains(r.stdout, "minka failed in itself") {
		t.Errorf("asked it exits %d and prints %s", r.code, r.stdout)
	}
}

// What exits 0 whatever happens is the mirror and nothing else: every other
// command keeps its exit codes.
func TestOnlyTheMirrorNeverFails(t *testing.T) {
	root := newApp(context.Background(), strings.NewReader(""), io.Discard, io.Discard, func(string) string { return "" }).newRootCmd()
	var marked []string
	var walk func(cmd *cobra.Command)
	walk = func(cmd *cobra.Command) {
		if cmd.Annotations[neverFails] != "" {
			marked = append(marked, cmd.CommandPath())
		}
		for _, child := range cmd.Commands() {
			walk(child)
		}
	}
	walk(root)
	if len(marked) != 1 || marked[0] != "minka boards console mirror" {
		t.Errorf("marked as never failing: %v", marked)
	}
}

// The safeguard: one voice per turn. A turn in which the session wrote into
// the console itself mirrors nothing on top of it, with or without a closing
// text, and the turn after it is mirrored again. What the mirror writes is
// not the session writing: it silences nothing.
func TestATurnThatWroteIntoTheConsoleItselfIsNotMirrored(t *testing.T) {
	e := withAMirror(t)
	e.mirror(stopInput(coordinatingSession, "Turn one.", nil))
	e.mirror(stopInput(coordinatingSession, "Turn two.", nil))

	e.writeInSession(coordinatingSession, "Shall I go on?", "--kind", "question")
	data := e.mirror(stopInput(coordinatingSession, "Turn three, with a question above.", nil))
	boards := boardsOfAMirror(data)
	if data["mirrored"] != false || len(boards) != 1 || !strings.Contains(boards[0]["reason"].(string), "wrote into this console itself") {
		t.Fatalf("after a write of its own the mirror says %v", data)
	}
	e.mirror(stopInput(coordinatingSession, "Turn four.", nil))

	// A turn without a closing text is over all the same.
	e.writeInSession(coordinatingSession, "Waiting for you.", "--kind", "waiting")
	if data := e.mirror(stopInput(coordinatingSession, "", nil)); data["mirrored"] != false {
		t.Errorf("a turn without a text says %v", data)
	}
	e.mirror(stopInput(coordinatingSession, "Turn six.", nil))

	// An entry that stood there already was written by the session as well.
	const id = "7f1c2b9e-5d4a-4e3b-9c8d-1a2b3c4d5e6f"
	e.writeInSession(coordinatingSession, "Once.", "--client-entry-id", id)
	e.mirror(stopInput(coordinatingSession, "Turn seven.", nil))
	if env := e.writeInSession(coordinatingSession, "Once.", "--client-entry-id", id); !strings.Contains(env.Notice, "nothing was written") {
		t.Fatalf("the repeat says %q", env.Notice)
	}
	e.mirror(stopInput(coordinatingSession, "Turn eight.", nil))
	e.mirror(stopInput(coordinatingSession, "Turn nine.", nil))

	want := "Turn one. | Turn two. | Shall I go on? | Turn four. | Waiting for you. | Turn six. | Once. | Turn nine."
	if got := e.textsOfTheConsole(); got != want {
		t.Errorf("the console holds\n%s, want\n%s", got, want)
	}
}

// The safeguard: only the session that claimed the board keeps its own
// closing message out by writing. Another session's write, one from outside
// any session, and one with another token silence nothing.
func TestOnlyAWriteOfTheCoordinatingSessionSilencesItsTurn(t *testing.T) {
	e := withAMirror(t)
	e.writeInSession(anotherSession, "From another session.")
	e.writeInSession("", "From a terminal.")
	e.as(e.fixture.Token).writeInSession(coordinatingSession, "From the person, in the same session.")
	e.as(e.fixture.AgentToken)

	if data := e.mirror(stopInput(coordinatingSession, "The closing message.", nil)); data["mirrored"] != true {
		t.Errorf("data %v", data)
	}
	if got := e.textsOfTheConsole(); !strings.HasSuffix(got, " | The closing message.") {
		t.Errorf("the console holds %s", got)
	}
}

// The safeguard: the mark is per board. A session that claimed two boards and
// wrote into the console of one keeps quiet there and mirrors into the other.
func TestAWriteSilencesTheTurnOnItsOwnBoardOnly(t *testing.T) {
	e, _, otherFixture := withProfiles(t)
	e.vars[sessionVariable] = coordinatingSession
	expectCode(t, e.run("", "boards", "coordinator", "claim", e.fixture.Board.ID, "--session", "minka-coordinator", "--profile", "agent", "--json"), ExitOK)
	expectCode(t, e.run("", "boards", "coordinator", "claim", otherFixture.Board.ID, "--session", "minka-coordinator", "--profile", "familie", "--json"), ExitOK)
	expectCode(t, e.run("", "boards", "console", "write", e.fixture.Board.ID, "A question here.", "--kind", "question", "--profile", "agent", "--json"), ExitOK)
	delete(e.vars, sessionVariable)

	boards := boardsOfAMirror(e.mirror(stopInput(coordinatingSession, "The closing message.", nil)))
	if len(boards) != 2 || boards[0]["account"] != "agent" || boards[0]["mirrored"] != false || boards[1]["account"] != "familie" || boards[1]["mirrored"] != true {
		t.Fatalf("the boards say %v", boards)
	}
	if got := e.textsOfTheConsole(); got != "A question here." {
		t.Errorf("the console the session wrote into holds %s", got)
	}
	if entries := otherFixture.Board.Consoles[otherFixture.Bruno.ID].Entries; len(entries) != 1 || entries[0].Text != "The closing message." {
		t.Errorf("the other console holds %d entries", len(entries))
	}
}

// With the mirror off nothing is read or written at the end of a turn, the
// mark of a write included: it is still there when the mirror is on again.
func TestWithTheMirrorOffTheMarkOfAWriteStays(t *testing.T) {
	e := withAMirror(t)
	e.writeInSession(coordinatingSession, "A question.", "--kind", "question")
	expectCode(t, e.run("", "config", "set", "console.mirror", "false", "--json"), ExitOK)
	e.mirror(stopInput(coordinatingSession, "Not mirrored, the mirror is off.", nil))
	if noted := e.notedFor(coordinatingSession); len(noted) != 1 || !noted[0].Note.Wrote {
		t.Fatalf("with the mirror off the note reads %+v", noted)
	}

	expectCode(t, e.run("", "config", "set", "console.mirror", "true", "--json"), ExitOK)
	e.mirror(stopInput(coordinatingSession, "Not mirrored, the session wrote.", nil))
	e.mirror(stopInput(coordinatingSession, "Mirrored.", nil))
	if got := e.textsOfTheConsole(); got != "A question. | Mirrored." {
		t.Errorf("the console holds %s", got)
	}
}

// The safeguard: a release takes the note of the board out under whatever
// name its account goes by on this machine. A board claimed with a profile
// and released with the token of the environment would otherwise go on
// getting every closing message, and refusing it.
func TestAReleaseTakesTheNoteOutUnderWhateverAccountItStands(t *testing.T) {
	e, _, otherFixture := withProfiles(t)
	e.vars[sessionVariable] = coordinatingSession
	expectCode(t, e.run("", "boards", "coordinator", "claim", e.fixture.Board.ID, "--session", "minka-coordinator", "--profile", "agent", "--json"), ExitOK)
	expectCode(t, e.run("", "boards", "coordinator", "claim", otherFixture.Board.ID, "--session", "minka-coordinator", "--profile", "familie", "--json"), ExitOK)
	delete(e.vars, sessionVariable)
	if len(e.notedFor(coordinatingSession)) != 2 {
		t.Fatalf("noted: %+v", e.notedFor(coordinatingSession))
	}

	e.vars["MINKA_HOST"], e.vars["MINKA_TOKEN"] = e.server.URL, e.fixture.AgentToken
	expectCode(t, e.run("", "boards", "coordinator", "release", e.fixture.Board.ID, "--json"), ExitOK)
	delete(e.vars, "MINKA_HOST")
	delete(e.vars, "MINKA_TOKEN")

	noted := e.notedFor(coordinatingSession)
	if len(noted) != 1 || noted[0].Account != "familie" || noted[0].Board != otherFixture.Board.ID {
		t.Fatalf("after the release the notes are %+v", noted)
	}
	before := len(e.server.Requests())
	e.mirror(stopInput(coordinatingSession, "Done.", nil))
	if got := len(e.server.Requests()); got != before {
		t.Errorf("%d requests went to the host of the board that was released", got-before)
	}
}

// The safeguard: only a write that succeeded speaks for the turn. An entry
// Minka refused or never got is no word of the session in the console, and
// the closing message of the turn is mirrored.
func TestAWriteThatFailedSilencesNothing(t *testing.T) {
	e := withAMirror(t)
	e.vars[sessionVariable] = coordinatingSession
	expectCode(t, e.run("", "boards", "console", "write", e.fixture.Board.ID, " ", "--json"), ExitValidation)
	e.server.FailNextWriteWith("/console", http.StatusBadGateway)
	expectCode(t, e.run("", "boards", "console", "write", e.fixture.Board.ID, "Lost on the way.", "--json"), ExitAPI)
	delete(e.vars, sessionVariable)
	if noted := e.notedFor(coordinatingSession); len(noted) != 1 || noted[0].Note.Wrote {
		t.Fatalf("after two writes that failed the note reads %+v", noted)
	}

	if data := e.mirror(stopInput(coordinatingSession, "The closing message.", nil)); data["mirrored"] != true {
		t.Errorf("data %v", data)
	}
}

// The safeguard: the turn after one that was passed over is mirrored whatever
// it says, the text mirrored before the turn that was passed over included.
func TestAfterATurnThatWasPassedOverTheSameTextIsMirroredAgain(t *testing.T) {
	e := withAMirror(t)
	e.mirror(stopInput(coordinatingSession, "Waiting for news.", nil))
	e.writeInSession(coordinatingSession, "A question.", "--kind", "question")
	e.mirror(stopInput(coordinatingSession, "Asked a question.", nil))
	e.mirror(stopInput(coordinatingSession, "Waiting for news.", nil))
	e.mirror(stopInput(coordinatingSession, "Waiting for news.", nil))

	if got := e.textsOfTheConsole(); got != "Waiting for news. | A question. | Waiting for news." {
		t.Errorf("the console holds %s", got)
	}
}

// A claim that is noted says what follows from it, since the mirror needs no
// step of anybody's and says nothing when it runs. Where nothing is noted, or
// the mirror is switched off, there is nothing to say.
func TestAClaimThatIsNotedSaysThatTheSessionIsMirrored(t *testing.T) {
	claim := func(e *testEnv, session string) envelope {
		t.Helper()
		if session != "" {
			e.vars[sessionVariable] = session
			defer delete(e.vars, sessionVariable)
		}
		env, r := e.runJSON("", "boards", "coordinator", "claim", e.fixture.Board.ID, "--session", "minka-coordinator")
		expectCode(t, r, ExitOK)
		if fields := decode(t, env.Data); fields["session"] != "minka-coordinator" || fields["columns"] == nil {
			t.Fatalf("data is not Minka's answer: %s", env.Data)
		}
		return env
	}
	says := func(env envelope) bool {
		return strings.Contains(env.Notice, "mirrored into the console of its coordinator") && strings.Contains(env.Notice, "minka config set console.mirror false")
	}

	e := newAgentEnv(t)
	if env := claim(e, coordinatingSession); !says(env) {
		t.Errorf("the claim of an agent in a session says %q", env.Notice)
	}
	if env := claim(e, ""); says(env) {
		t.Errorf("a claim outside any session says %q", env.Notice)
	}
	if env := claim(newTestEnv(t), coordinatingSession); says(env) {
		t.Errorf("the claim of a person says %q", env.Notice)
	}
	expectCode(t, e.run("", "config", "set", "console.mirror", "false", "--json"), ExitOK)
	if env := claim(e, coordinatingSession); says(env) {
		t.Errorf("with the mirror off the claim says %q", env.Notice)
	}
}

// A coordinator holds one console across its boards, so a session holding
// two boards under one name mirrors its closing message once, through the
// first board, and the other board says so. Another name is another
// coordinator, mirrored into once as well.
func TestTheClosingMessageIsMirroredOncePerCoordinator(t *testing.T) {
	e := newAgentEnv(t)
	second := e.aSecondBoard()
	e.vars[sessionVariable] = coordinatingSession
	expectCode(t, e.run("", "boards", "coordinator", "claim", e.fixture.Board.ID, "--session", "planning", "--json"), ExitOK)
	expectCode(t, e.run("", "boards", "coordinator", "claim", second.ID, "--session", "planning", "--json"), ExitOK)
	delete(e.vars, sessionVariable)

	data := e.mirror(stopInput(coordinatingSession, "Done on both.", nil))
	boards := boardsOfAMirror(data)
	if len(boards) != 2 || data["mirrored"] != true || len(e.consoleWrites()) != 1 {
		t.Fatalf("one coordinator of two boards was mirrored into %d times: %v", len(e.consoleWrites()), data)
	}
	mirrored, aside := boards[0], boards[1]
	if mirrored["mirrored"] != true {
		mirrored, aside = aside, mirrored
	}
	if mirrored["coordinator"] != "planning" || aside["mirrored"] != false || !strings.Contains(aside["reason"].(string), "through board "+mirrored["boardId"].(string)) {
		t.Fatalf("the boards say %v", boards)
	}
	if entries := e.server.CoordinatorNamed(e.fixture.Agent, "planning").Entries; len(entries) != 1 || entries[0].Text != "Done on both." {
		t.Errorf("the coordinator's console holds %d entries", len(entries))
	}

	// The same text again is no new entry, through either board.
	if data := e.mirror(stopInput(coordinatingSession, "Done on both.", nil)); data["mirrored"] != false || len(e.consoleWrites()) != 1 {
		t.Errorf("the same text again says %v", data)
	}

	// Under another name the second board is another coordinator's.
	e.vars[sessionVariable] = coordinatingSession
	expectCode(t, e.run("", "boards", "coordinator", "claim", second.ID, "--session", "review", "--json"), ExitOK)
	delete(e.vars, sessionVariable)
	e.mirror(stopInput(coordinatingSession, "Two voices.", nil))
	if writes := len(e.consoleWrites()); writes != 3 {
		t.Errorf("two coordinators were written to %d times in all", writes)
	}
}

// A write into the console of a coordinator, through any board it holds or
// at the coordinator itself, keeps the closing message of the turn out of
// that console.
func TestAWriteThroughAnyBoardOfTheCoordinatorSilencesItsTurn(t *testing.T) {
	e := newAgentEnv(t)
	second := e.aSecondBoard()
	e.vars[sessionVariable] = coordinatingSession
	expectCode(t, e.run("", "boards", "coordinator", "claim", e.fixture.Board.ID, "--session", "planning", "--json"), ExitOK)
	expectCode(t, e.run("", "boards", "coordinator", "claim", second.ID, "--session", "planning", "--json"), ExitOK)
	expectCode(t, e.run("", "boards", "console", "write", second.ID, "A question.", "--kind", "question", "--json"), ExitOK)
	delete(e.vars, sessionVariable)

	if data := e.mirror(stopInput(coordinatingSession, "Closing.", nil)); data["mirrored"] != false {
		t.Fatalf("after a write through one board the mirror says %v", data)
	}
	if data := e.mirror(stopInput(coordinatingSession, "Next turn.", nil)); data["mirrored"] != true {
		t.Fatalf("the turn after says %v", data)
	}

	coordinator := e.server.CoordinatorNamed(e.fixture.Agent, "planning")
	e.vars[sessionVariable] = coordinatingSession
	expectCode(t, e.run("", "coordinators", "console", "write", coordinator.ID, "Straight in.", "--json"), ExitOK)
	delete(e.vars, sessionVariable)
	if data := e.mirror(stopInput(coordinatingSession, "Closing again.", nil)); data["mirrored"] != false {
		t.Errorf("after a write at the coordinator the mirror says %v", data)
	}
}

// A coordinator's text goes on to its next board after any refusal Minka
// gives for certain, and stops at a write whose outcome is unknown, a server
// error of Minka among them, since Minka may have taken the text before it.
func TestTheClosingMessageGoesOnToTheNextBoardOnlyAfterACertainRefusal(t *testing.T) {
	for name, c := range map[string]struct {
		refuse  func(e *testEnv, first *fakeapi.Board)
		goesOn  bool
		removed bool
	}{
		"a stale note":            {func(_ *testEnv, first *fakeapi.Board) { first.Consoles = nil }, true, true},
		"a claim that lapsed":     {func(e *testEnv, first *fakeapi.Board) { delete(first.Coordinators, e.fixture.Agent.ID) }, true, false},
		"an answer not of Minka":  {func(e *testEnv, _ *fakeapi.Board) { e.server.FailNextWriteWith("/console", http.StatusBadGateway) }, false, false},
		"a server error of Minka": {func(e *testEnv, _ *fakeapi.Board) { e.server.FailNextWithServerError("ref-1") }, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			e := newAgentEnv(t)
			first, next := e.fixture.Board, e.aSecondBoard()
			if next.ID < first.ID {
				first, next = next, first
			}
			e.vars[sessionVariable] = coordinatingSession
			expectCode(t, e.run("", "boards", "coordinator", "claim", first.ID, "--session", "planning", "--json"), ExitOK)
			expectCode(t, e.run("", "boards", "coordinator", "claim", next.ID, "--session", "planning", "--json"), ExitOK)
			delete(e.vars, sessionVariable)
			c.refuse(e, first)

			data := e.mirror(stopInput(coordinatingSession, "Done.", nil))
			byBoard := map[any]map[string]any{}
			for _, board := range boardsOfAMirror(data) {
				byBoard[board["boardId"]] = board
			}
			if byBoard[first.ID]["mirrored"] != false || byBoard[first.ID]["noteRemoved"] != c.removed {
				t.Fatalf("the first board says %v", byBoard[first.ID])
			}
			if got := byBoard[next.ID]["mirrored"] == true; got != c.goesOn {
				t.Fatalf("the next board was mirrored: %t, want %t; it says %v", got, c.goesOn, byBoard[next.ID])
			}
			entries := e.server.CoordinatorNamed(e.fixture.Agent, "planning").Entries
			if c.goesOn && (len(entries) != 1 || entries[0].Text != "Done.") {
				t.Errorf("the coordinator's console holds %v", entries)
			}
			if !c.goesOn && (len(e.consoleWrites()) != 1 || !strings.Contains(byBoard[next.ID]["reason"].(string), "not tried")) {
				t.Errorf("after an unknown outcome %d writes went out and the next board says %v", len(e.consoleWrites()), byBoard[next.ID])
			}
		})
	}
}
