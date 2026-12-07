package fakeapi

import (
	"fmt"
	"strings"
	"testing"
)

func notesPath(f *Fixture) string {
	return "/api/v1/boards/" + f.Board.ID + "/coordinator/notes"
}

// writeNotes writes the notes as the agent of the fixture and answers the
// updatedAt of what stands after it.
func writeNotes(t *testing.T, s *Server, f *Fixture, body string) string {
	t.Helper()
	got, notes := consoleAnswer(t, s, f.AgentToken, "PUT", notesPath(f), body)
	if got != "200" {
		t.Fatalf("writing %s: %s %v", body, got, notes)
	}
	updatedAt, _ := notes["updatedAt"].(string)
	return updatedAt
}

func expecting(updatedAt string) string {
	if updatedAt == "" {
		return "null"
	}
	return `"` + updatedAt + `"`
}

// The notes are empty before the first version, written only against the
// version that was read, and the text in force again is neither a version
// nor a conflict, whatever was expected. A conflict hands over the notes as
// they stand.
func TestTheFakeWritesTheNotesOnlyAgainstTheVersionThatWasRead(t *testing.T) {
	s, f := newSpeakingArea(t)
	claimAs(t, s, f, f.AgentToken, "minka-a")

	got, empty := consoleAnswer(t, s, f.AgentToken, "GET", notesPath(f), "")
	if _, sent := empty["updatedAt"]; got != "200" || empty["body"] != "" || !sent || empty["updatedAt"] != nil || empty["updatedBy"] != nil || empty["session"] != nil || len(empty) != 4 {
		t.Fatalf("before the first version: %s %v", got, empty)
	}

	got, first := consoleAnswer(t, s, f.AgentToken, "PUT", notesPath(f), `{"body":"## Running\r\nwork ","expectedUpdatedAt":null,"session":"minka-a"}`)
	writer, _ := first["updatedBy"].(map[string]any)
	if got != "200" || first["body"] != "## Running\nwork " || first["session"] != "minka-a" || first["updatedAt"] == nil ||
		writer["id"] != f.Agent.ID || writer["name"] != f.Agent.Name || writer["kind"] != "agent" {
		t.Fatalf("the first version: %s %v", got, first)
	}
	firstAt := first["updatedAt"].(string)

	got, stale := consoleAnswer(t, s, f.AgentToken, "PUT", notesPath(f), `{"body":"Stale","expectedUpdatedAt":null,"session":"minka-a"}`)
	standing, _ := stale["notes"].(map[string]any)
	if got != "409 coordinatorNotesChanged" || standing["body"] != "## Running\nwork " || standing["updatedAt"] != firstAt {
		t.Fatalf("a write against no version over the first: %s %v", got, stale)
	}
	if got, _ := consoleAnswer(t, s, f.AgentToken, "PUT", notesPath(f), `{"body":"Stale","expectedUpdatedAt":"2020-01-01T00:00:00.000000Z","session":"minka-a"}`); got != "409 coordinatorNotesChanged" {
		t.Errorf("a write against another time: %s", got)
	}
	got, same := consoleAnswer(t, s, f.AgentToken, "PUT", notesPath(f), `{"body":"## Running\nwork ","expectedUpdatedAt":null,"session":"minka-a"}`)
	if got != "200" || same["updatedAt"] != firstAt {
		t.Errorf("the text in force again: %s %v", got, same)
	}

	secondAt := writeNotes(t, s, f, `{"body":"Second","expectedUpdatedAt":"`+firstAt+`","session":"minka-a"}`)
	if secondAt == firstAt {
		t.Errorf("the second version has the time of the first: %s", secondAt)
	}
	_, history := consoleAnswer(t, s, f.Token, "GET", notesPath(f)+"/history", "")
	versions, _ := history["versions"].([]any)
	if len(versions) != 2 || versions[0].(map[string]any)["body"] != "Second" || versions[1].(map[string]any)["updatedAt"] != firstAt {
		t.Errorf("the history: %v", history)
	}
	if got, read := consoleAnswer(t, s, f.Token, "GET", notesPath(f), ""); got != "200" || read["body"] != "Second" {
		t.Errorf("the owner reads: %s %v", got, read)
	}
}

// The last twenty versions are kept, the newest first.
func TestTheFakeKeepsTheLastTwentyVersions(t *testing.T) {
	s, f := newSpeakingArea(t)
	claimAs(t, s, f, f.AgentToken, "minka-a")
	updatedAt := ""
	for version := 1; version <= CoordinatorNotesVersionsKept+2; version++ {
		updatedAt = writeNotes(t, s, f, fmt.Sprintf(`{"body":"Version %d","expectedUpdatedAt":%s,"session":"minka-a"}`, version, expecting(updatedAt)))
	}
	_, history := consoleAnswer(t, s, f.AgentToken, "GET", notesPath(f)+"/history", "")
	versions := history["versions"].([]any)
	if len(versions) != 20 || versions[0].(map[string]any)["body"] != "Version 22" || versions[19].(map[string]any)["body"] != "Version 3" {
		t.Errorf("%d versions, from %v to %v", len(versions), versions[0], versions[len(versions)-1])
	}
}

// The refusals of a write come in the order of the server: the board and the
// console, the writer, the body field by field, the expectation, an empty
// text, the session, and only then the area and the claim, which come
// before the text in force and before a newer version.
func TestTheFakeRefusesAWriteOfTheNotesInTheOrderOfTheServer(t *testing.T) {
	s, f := newSpeakingArea(t)
	s.Tokens[ankeToken] = f.Anke.ID
	s.Tokens["minka_pat_client"] = f.Client.ID
	bot := &Person{ID: newID(), Name: "Deploy bot", Kind: "bot"}
	s.People[bot.ID] = bot
	s.Tokens["minka_pat_bot"] = bot.ID
	f.Area.MemberIDs = append(f.Area.MemberIDs, bot.ID)
	claimAs(t, s, f, f.AgentToken, "minka-a")
	firstAt := writeNotes(t, s, f, `{"body":"Plan","expectedUpdatedAt":null,"session":"minka-a"}`)

	other := "/api/v1/boards/" + f.OtherBoard.ID + "/coordinator/notes"
	long := strings.Repeat("a", 100001)
	for _, step := range []struct{ name, token, method, path, body, want string }{
		{"a board of somebody else", f.AgentToken, "GET", other, "", "404 notFound"},
		{"a client", "minka_pat_client", "GET", notesPath(f), "", "404 notFound"},
		{"a client reading the history", "minka_pat_client", "GET", notesPath(f) + "/history", "", "404 notFound"},
		{"a client writing", "minka_pat_client", "PUT", notesPath(f), `{`, "404 notFound"},
		{"a bot", "minka_pat_bot", "GET", notesPath(f), "", "403 consoleNotAllowed"},
		{"a bot writing", "minka_pat_bot", "PUT", notesPath(f), `{`, "403 consoleNotAllowed"},
		{"another member", ankeToken, "GET", notesPath(f), "", "404 consoleNotOpened"},
		{"another member reading the history", ankeToken, "GET", notesPath(f) + "/history", "", "404 consoleNotOpened"},
		{"another member writing", ankeToken, "PUT", notesPath(f), `{`, "404 consoleNotOpened"},

		{"the owner, before the body is read", f.Token, "PUT", notesPath(f), `{`, "403 coordinatorNotesNotAllowed"},
		{"broken JSON", f.AgentToken, "PUT", notesPath(f), `{`, "400 malformedBody"},
		{"a body that is no string", f.AgentToken, "PUT", notesPath(f), `{"body":3}`, "400 malformedBody"},
		{"no body before no expectation", f.AgentToken, "PUT", notesPath(f), `{"session":"minka-a"}`, "422 coordinatorNotesMissing"},
		{"a body that is null", f.AgentToken, "PUT", notesPath(f), `{"body":null,"expectedUpdatedAt":null}`, "422 coordinatorNotesMissing"},
		{"a control character before an invisible one", f.AgentToken, "PUT", notesPath(f), `{"body":"a\u0007‮` + long + `"}`, "422 coordinatorNotesHasControlCharacters"},
		{"an invisible character before the length", f.AgentToken, "PUT", notesPath(f), `{"body":"a‮` + long + `"}`, "422 coordinatorNotesHasInvisibleCharacters"},
		{"too long before no expectation", f.AgentToken, "PUT", notesPath(f), `{"body":"` + long + `"}`, "422 coordinatorNotesTooLong"},
		{"no expectation before an empty text", f.AgentToken, "PUT", notesPath(f), `{"body":"","session":7}`, "422 coordinatorNotesExpectationMissing"},
		{"an expectation that is no string", f.AgentToken, "PUT", notesPath(f), `{"body":"","expectedUpdatedAt":7}`, "400 malformedBody"},
		{"an expectation that is no time", f.AgentToken, "PUT", notesPath(f), `{"body":"","expectedUpdatedAt":"yesterday"}`, "400 malformedBody"},
		{"an empty text before a session that is no string", f.AgentToken, "PUT", notesPath(f), `{"body":"","expectedUpdatedAt":null,"session":7}`, "422 coordinatorNotesEmpty"},
		{"an empty text with allowEmpty false", f.AgentToken, "PUT", notesPath(f), `{"body":"","expectedUpdatedAt":null,"allowEmpty":false}`, "422 coordinatorNotesEmpty"},
		{"allowEmpty that is no boolean", f.AgentToken, "PUT", notesPath(f), `{"body":"","expectedUpdatedAt":null,"allowEmpty":"true"}`, "400 malformedBody"},
		{"allowEmpty is not read for a text", f.AgentToken, "PUT", notesPath(f), `{"body":"Plan","expectedUpdatedAt":null,"allowEmpty":"true","session":"minka-a"}`, "200"},
		{"a session that is no string", f.AgentToken, "PUT", notesPath(f), `{"body":"a","expectedUpdatedAt":null,"session":7}`, "400 malformedBody"},
		{"no session before a newer version", f.AgentToken, "PUT", notesPath(f), `{"body":"a","expectedUpdatedAt":null}`, "422 coordinatorNotesClaimMissing"},
		{"another session before the text in force", f.AgentToken, "PUT", notesPath(f), `{"body":"Plan","expectedUpdatedAt":null,"session":"minka-b"}`, "422 coordinatorNotesClaimMissing"},
		{"the text in force before a newer version", f.AgentToken, "PUT", notesPath(f), `{"body":"Plan","expectedUpdatedAt":null,"session":"minka-a"}`, "200"},
		{"a newer version", f.AgentToken, "PUT", notesPath(f), `{"body":"a","expectedUpdatedAt":null,"session":"minka-a"}`, "409 coordinatorNotesChanged"},
	} {
		if got, _ := consoleAnswer(t, s, step.token, step.method, step.path, step.body); got != step.want {
			t.Errorf("%s: %s, want %s", step.name, got, step.want)
		}
	}
	if versions := f.Board.Consoles[f.Bruno.ID].Notes; len(versions) != 1 {
		t.Errorf("a refusal wrote: %d versions", len(versions))
	}

	// Empty notes are a version when asked for, and nothing before the first.
	got, emptied := consoleAnswer(t, s, f.AgentToken, "PUT", notesPath(f), `{"body":"","expectedUpdatedAt":"`+firstAt+`","allowEmpty":true,"session":"minka-a"}`)
	if got != "200" || emptied["body"] != "" || emptied["updatedAt"] == nil || emptied["updatedAt"] == firstAt {
		t.Errorf("emptied: %s %v", got, emptied)
	}

	// Without a live claim the agent reads and writes nothing; in an archived
	// area the area is named before the claim.
	if got, _ := answerTo(t, s, f.AgentToken, "DELETE", "/api/v1/boards/"+f.Board.ID+"/coordinator", ""); got != "204" {
		t.Fatalf("release: %s", got)
	}
	if got, read := consoleAnswer(t, s, f.AgentToken, "GET", notesPath(f), ""); got != "200" || read["body"] != "" {
		t.Errorf("reading without a claim: %s %v", got, read)
	}
	if got, _ := consoleAnswer(t, s, f.AgentToken, "PUT", notesPath(f), `{"body":"a","expectedUpdatedAt":null,"session":"minka-a"}`); got != "422 coordinatorNotesClaimMissing" {
		t.Errorf("writing without a claim: %s", got)
	}
	f.Area.Archived = true
	if got, _ := consoleAnswer(t, s, f.AgentToken, "PUT", notesPath(f), `{"body":"a","expectedUpdatedAt":null,"session":"minka-a"}`); got != "422 areaArchived" {
		t.Errorf("writing into an archived area: %s", got)
	}
	if got, _ := consoleAnswer(t, s, f.AgentToken, "GET", notesPath(f)+"/history", ""); got != "200" {
		t.Errorf("reading in an archived area: %s", got)
	}
}

// Empty notes before the first version are the text in force: asked for,
// they write no version.
func TestTheFakeWritesNoVersionForEmptyNotesBeforeTheFirst(t *testing.T) {
	s, f := newSpeakingArea(t)
	claimAs(t, s, f, f.AgentToken, "minka-a")
	got, notes := consoleAnswer(t, s, f.AgentToken, "PUT", notesPath(f), `{"body":"","expectedUpdatedAt":"2020-01-01T00:00:00Z","allowEmpty":true,"session":"minka-a"}`)
	if got != "200" || notes["updatedAt"] != nil || len(f.Board.Consoles[f.Bruno.ID].Notes) != 0 {
		t.Errorf("%s %v", got, notes)
	}
}

// A claim names who wrote the notes last, without their text. Another
// session of the agent that claims is noted in the console once, as a status
// of the claiming session; a renewal notes nothing, and the next session
// takes over from the last. The session taken over from writes no more.
func TestTheFakeNamesTheNotesInAClaimAndNotesATakeover(t *testing.T) {
	s, f := newSpeakingArea(t)
	claim := func(token, session string) map[string]any {
		t.Helper()
		got, answer := answerTo(t, s, token, "PUT", "/api/v1/boards/"+f.Board.ID+"/coordinator", `{"session":"`+session+`"}`)
		if got != "200" {
			t.Fatalf("claim: %s", got)
		}
		return answer
	}
	first := claim(f.AgentToken, "minka-a")
	if notes, sent := first["notes"]; !sent || notes != nil {
		t.Fatalf("a claim before the first version names %v", first["notes"])
	}
	writtenAt := writeNotes(t, s, f, `{"body":"Plan","expectedUpdatedAt":null,"session":"minka-a"}`)
	claim(f.AgentToken, "minka-a")
	console := f.Board.Consoles[f.Bruno.ID]
	if len(console.Entries) != 0 {
		t.Fatalf("a renewal noted %q", console.Entries[0].Text)
	}

	notes, _ := claim(f.AgentToken, "minka-b")["notes"].(map[string]any)
	writer, _ := notes["updatedBy"].(map[string]any)
	if _, text := notes["body"]; text || notes["updatedAt"] != writtenAt || notes["session"] != "minka-a" || writer["id"] != f.Agent.ID || writer["kind"] != "agent" {
		t.Errorf("the notes of a claim: %v", notes)
	}
	if len(console.Entries) != 1 {
		t.Fatalf("%d entries after a takeover", len(console.Entries))
	}
	if entry := console.Entries[0]; entry.Kind != "status" || entry.Text != "Session minka-b takes over from minka-a." || entry.Session != "minka-b" || entry.AuthorID != f.Agent.ID {
		t.Errorf("the entry of a takeover: %+v", entry)
	}
	for _, session := range []string{`,"session":"minka-a"`, ``} {
		if got, _ := consoleAnswer(t, s, f.AgentToken, "PUT", notesPath(f), `{"body":"From the old session","expectedUpdatedAt":"`+writtenAt+`"`+session+`}`); got != "422 coordinatorNotesClaimMissing" {
			t.Errorf("the session taken over from writes with %q: %s", session, got)
		}
	}
	got, written := consoleAnswer(t, s, f.AgentToken, "PUT", notesPath(f), `{"body":"From the holder","expectedUpdatedAt":"`+writtenAt+`","session":"minka-b"}`)
	if got != "200" || written["session"] != "minka-b" {
		t.Errorf("the holder writes: %s %v", got, written)
	}

	claim(f.AgentToken, "minka-b")
	claim(f.AgentToken, "minka-c")
	if len(console.Entries) != 2 || console.Entries[1].Text != "Session minka-c takes over from minka-b." {
		t.Errorf("%d entries, the last %q", len(console.Entries), console.Entries[len(console.Entries)-1].Text)
	}

	// The owner's claim names the notes of the console they own. Their own
	// sessions take over with a line of their own in it, which names no
	// session and rings the agent that holds the board.
	if notes, _ := claim(f.Token, "bruno-1")["notes"].(map[string]any); notes["session"] != "minka-b" {
		t.Errorf("the owner's claim names %v", notes)
	}
	if len(console.Entries) != 2 {
		t.Fatalf("a human's first claim wrote %q", console.Entries[len(console.Entries)-1].Text)
	}
	rung := func() int {
		lines := 0
		for _, n := range s.Notifications {
			if n.PersonID == f.Agent.ID && n.Occasion == "console.message" {
				lines++
			}
		}
		return lines
	}
	before := rung()
	claim(f.Token, "bruno-2")
	if len(console.Entries) != 3 {
		t.Fatalf("%d entries after the owner's takeover", len(console.Entries))
	}
	if entry := console.Entries[2]; entry.Kind != "status" || entry.Text != "Session bruno-2 takes over from bruno-1." || entry.Session != "" || entry.AuthorID != f.Bruno.ID {
		t.Errorf("the entry of the owner's takeover: %+v", entry)
	}
	if rung() != before+1 {
		t.Errorf("the owner's takeover rang the agent %d times", rung()-before)
	}
	claim(f.Token, "bruno-2")
	if len(console.Entries) != 3 {
		t.Errorf("the owner's renewal wrote %q", console.Entries[len(console.Entries)-1].Text)
	}
}

// A human whose agents never claimed the board has no console: their own
// sessions take over without a line, and no console is opened for it.
func TestTheFakeNotesNoTakeoverOfAHumanWithoutAConsole(t *testing.T) {
	s, f := newSpeakingArea(t)
	claimAs(t, s, f, f.Token, "bruno-1")
	claimAs(t, s, f, f.Token, "bruno-2")
	if got, entry := answerTo(t, s, f.Token, "GET", "/api/v1/boards/"+f.Board.ID, ""); got != "200" || entry["coordinator"].(map[string]any)["session"] != "bruno-2" {
		t.Errorf("the takeover: %s %v", got, entry["coordinator"])
	}
	if len(f.Board.Consoles) != 0 {
		t.Errorf("a human's takeover opened a console: %v", f.Board.Consoles)
	}
}

// A Minka from before the notes knows none of their addresses, names none in
// a claim and notes no takeover.
func TestTheFakeOfAMinkaWithoutTheNotes(t *testing.T) {
	s, f := newSpeakingArea(t)
	s.KnowsNoCoordinatorNotes = true
	claimAs(t, s, f, f.AgentToken, "minka-a")
	got, answer := answerTo(t, s, f.AgentToken, "PUT", "/api/v1/boards/"+f.Board.ID+"/coordinator", `{"session":"minka-b"}`)
	if _, named := answer["notes"]; got != "200" || named || len(f.Board.Consoles[f.Bruno.ID].Entries) != 0 {
		t.Errorf("claim: %s, notes named %v, entries %d", got, named, len(f.Board.Consoles[f.Bruno.ID].Entries))
	}
	for _, request := range [][2]string{{"GET", notesPath(f)}, {"PUT", notesPath(f)}, {"GET", notesPath(f) + "/history"}} {
		if got, answer := answerTo(t, s, f.AgentToken, request[0], request[1], `{}`); got != "404" || answer != nil {
			t.Errorf("%v: %s %v", request, got, answer)
		}
	}
}
