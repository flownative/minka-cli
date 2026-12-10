package fakeapi

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func consolePath(f *Fixture) string {
	return "/api/v1/boards/" + f.Board.ID + "/console"
}

// consoleAnswer is the status of an answer and the code of its refusal, the
// one of a 404 included: a console that is not opened and a board that is not
// there are both a 404.
func consoleAnswer(t *testing.T, s *Server, token, method, path, body string) (string, map[string]any) {
	t.Helper()
	got, answer := answerTo(t, s, token, method, path, body)
	if refusal, ok := answer["error"].(map[string]any); ok && got == "404" {
		got += " " + fmt.Sprint(refusal["code"])
	}
	return got, answer
}

func claimAs(t *testing.T, s *Server, f *Fixture, token, session string) {
	t.Helper()
	if got, _ := answerTo(t, s, token, "PUT", "/api/v1/boards/"+f.Board.ID+"/coordinator", `{"session":"`+session+`"}`); got != "200" {
		t.Fatalf("claim: %s", got)
	}
}

func seqsOf(page map[string]any) []int {
	seqs := []int{}
	for _, entry := range page["entries"].([]any) {
		seqs = append(seqs, int(entry.(map[string]any)["seq"].(float64)))
	}
	return seqs
}

func marksOf(answer map[string]any) [3]int {
	return [3]int{int(answer["lastSeq"].(float64)), int(answer["ownerReadSeq"].(float64)), int(answer["agentReadSeq"].(float64))}
}

// The first claim of an agent opens the console of its principal, and the
// owner and the agent read, write and mark it: an agent's entry names its
// session, the same identifier again writes nothing, a mark moves neither
// back nor past the last entry, and each side moves its own.
func TestTheFakeLetsTheOwnerAndTheirAgentReadWriteAndMarkTheConsole(t *testing.T) {
	s, f := newSpeakingArea(t)
	if got, _ := consoleAnswer(t, s, f.Token, "GET", consolePath(f), ""); got != "404 consoleNotOpened" {
		t.Fatalf("before any claim: %s", got)
	}
	claimAs(t, s, f, f.Token, "brunos")
	if got, _ := consoleAnswer(t, s, f.Token, "GET", consolePath(f), ""); got != "404 consoleNotOpened" {
		t.Fatalf("a human's own claim opened a console: %s", got)
	}
	claimAs(t, s, f, f.AgentToken, "minka-13k")

	const draft = "7f1c2b9e-5d4a-4e3b-9c8d-1a2b3c4d5e6f"
	body := `{"text":"Working on **MNK-13K**","kind":"status","clientEntryId":"` + draft + `"}`
	got, entry := consoleAnswer(t, s, f.AgentToken, "POST", consolePath(f), body)
	author := entry["author"].(map[string]any)
	if got != "201" || entry["seq"] != float64(1) || entry["kind"] != "status" || entry["session"] != "minka-13k" ||
		author["id"] != f.Agent.ID || author["kind"] != "agent" || entry["text"] != "Working on **MNK-13K**" ||
		entry["html"] != "<p>Working on <strong>MNK-13K</strong></p>" {
		t.Fatalf("the agent's entry: %s %v", got, entry)
	}
	if got, again := consoleAnswer(t, s, f.AgentToken, "POST", consolePath(f), body); got != "200" || again["seq"] != float64(1) {
		t.Errorf("the same draft again: %s %v", got, again["seq"])
	}
	// The identifier counts per author: the owner's entry with it is new.
	got, answer := consoleAnswer(t, s, f.Token, "POST", consolePath(f), `{"text":"Thanks","clientEntryId":"`+draft+`"}`)
	if got != "201" || answer["kind"] != "free" || answer["session"] != nil || answer["seq"] != float64(2) {
		t.Errorf("the owner's entry: %s %v", got, answer)
	}

	_, page := consoleAnswer(t, s, f.Token, "GET", consolePath(f), "")
	if !slices.Equal(seqsOf(page), []int{1, 2}) || marksOf(page) != [3]int{2, 0, 0} || page["hasEarlier"] != false {
		t.Errorf("the page: %v", page)
	}
	for _, step := range []struct {
		token      string
		upTo, want string
	}{
		{f.AgentToken, "2", "[2 0 2]"},
		{f.AgentToken, "1", "[2 0 2]"},
		{f.Token, "99", "[2 2 2]"},
		{f.AgentToken, "1234567890123456789", "[2 2 2]"},
	} {
		got, marks := consoleAnswer(t, s, step.token, "PUT", consolePath(f)+"/read", `{"upTo":`+step.upTo+`}`)
		if got != "200" || fmt.Sprint(marksOf(marks)) != step.want {
			t.Errorf("marking up to %s: %s %v, want %s", step.upTo, got, marks, step.want)
		}
	}
}

// A page reads as the query of the server does: without "after" the last
// entries below "before" or the end, with it the first ones above it, both
// oldest first; hasEarlier says whether entries stand below the page.
func TestTheFakePagesAConsoleLikeTheServer(t *testing.T) {
	s, f := newSpeakingArea(t)
	claimAs(t, s, f, f.AgentToken, "minka-13k")
	for i := 1; i <= 7; i++ {
		if got, _ := consoleAnswer(t, s, f.Token, "POST", consolePath(f), fmt.Sprintf(`{"text":"entry %d"}`, i)); got != "201" {
			t.Fatalf("entry %d: %s", i, got)
		}
	}
	for _, step := range []struct {
		query      string
		seqs       []int
		hasEarlier bool
	}{
		{"", []int{1, 2, 3, 4, 5, 6, 7}, false},
		{"?limit=3", []int{5, 6, 7}, true},
		{"?after=2&limit=3", []int{3, 4, 5}, true},
		{"?after=0&limit=2", []int{1, 2}, false},
		{"?before=4&limit=2", []int{2, 3}, true},
		{"?before=3", []int{1, 2}, false},
		{"?after=2&before=6&limit=2", []int{3, 4}, true},
		{"?after=7", []int{}, true},
		{"?after=99", []int{}, true},
		{"?before=1", []int{}, false},
		{"?after=3&before=1", []int{}, true},
		{"?after=0&before=1", []int{}, false},
		{"?limit=0007", []int{1, 2, 3, 4, 5, 6, 7}, false},
	} {
		got, page := consoleAnswer(t, s, f.AgentToken, "GET", consolePath(f)+step.query, "")
		if got != "200" || !slices.Equal(seqsOf(page), step.seqs) || page["hasEarlier"] != step.hasEarlier {
			t.Errorf("%q: %s %v hasEarlier %v, want %v %v", step.query, got, seqsOf(page), page["hasEarlier"], step.seqs, step.hasEarlier)
		}
	}
}

// A page holds 50 entries unless asked otherwise, and never more than 200: a
// larger limit is cut, not refused.
func TestTheFakeCutsAPageOfAConsoleAtTwoHundred(t *testing.T) {
	s, f := newSpeakingArea(t)
	console := s.OpenConsole(f.Board, f.Bruno)
	for seq := 1; seq <= 205; seq++ {
		console.Entries = append(console.Entries, &ConsoleEntry{Seq: seq, Kind: "free", AuthorID: f.Bruno.ID, Text: "entry"})
	}
	console.LastSeq = 205
	for _, step := range []struct {
		query       string
		first, last int
	}{
		{"", 156, 205},
		{"?limit=999", 6, 205},
		{"?limit=200", 6, 205},
		{"?after=0&limit=201", 1, 200},
		{"?limit=199", 7, 205},
	} {
		_, page := consoleAnswer(t, s, f.Token, "GET", consolePath(f)+step.query, "")
		if seqs := seqsOf(page); len(seqs) != step.last-step.first+1 || seqs[0] != step.first || seqs[len(seqs)-1] != step.last {
			t.Errorf("%q: %d entries from %d to %d, want %d to %d", step.query, len(seqs), seqs[0], seqs[len(seqs)-1], step.first, step.last)
		}
	}
}

// The refusals come in the order of the server: the board, the kind of the
// account, the console, and only then the query or the body; within a write
// each field in turn, first whether it is a string and then what it says:
// the text, the kind, the identifier, and last the claim of an agent.
func TestTheFakeRefusesInTheOrderOfTheServer(t *testing.T) {
	s, f := newSpeakingArea(t)
	s.Tokens[ankeToken] = f.Anke.ID
	s.Tokens["minka_pat_client"] = f.Client.ID
	bot := &Person{ID: newID(), Name: "Deploy bot", Kind: "bot"}
	s.People[bot.ID] = bot
	s.Tokens["minka_pat_bot"] = bot.ID
	f.Area.MemberIDs = append(f.Area.MemberIDs, bot.ID)
	claimAs(t, s, f, f.AgentToken, "minka-13k")

	other := "/api/v1/boards/" + f.OtherBoard.ID + "/console"
	long := strings.Repeat("a", 20001)
	for _, step := range []struct{ name, token, method, path, body, want string }{
		{"a board of somebody else", f.Token, "GET", other, "", "404 notFound"},
		{"no identifier", f.Token, "GET", "/api/v1/boards/none/console", "", "404 notFound"},
		{"a client", "minka_pat_client", "GET", consolePath(f), "", "404 notFound"},
		{"a client writing", "minka_pat_client", "POST", consolePath(f), `{"text":""}`, "404 notFound"},
		{"a bot", "minka_pat_bot", "GET", consolePath(f) + "?limit=0", "", "403 consoleNotAllowed"},
		{"a bot marking", "minka_pat_bot", "PUT", consolePath(f) + "/read", `{}`, "403 consoleNotAllowed"},
		{"another member", ankeToken, "GET", consolePath(f), "", "404 consoleNotOpened"},
		{"another member with a bad query", ankeToken, "GET", consolePath(f) + "?limit=0", "", "404 consoleNotOpened"},
		{"another member writing nothing", ankeToken, "POST", consolePath(f), `{"text":""}`, "404 consoleNotOpened"},
		{"another member marking nothing", ankeToken, "PUT", consolePath(f) + "/read", `{}`, "404 consoleNotOpened"},

		{"no limit", f.AgentToken, "GET", consolePath(f) + "?limit=0", "", "422 consoleLimitNotANumber"},
		{"a limit that is no number", f.AgentToken, "GET", consolePath(f) + "?limit=x", "", "422 consoleLimitNotANumber"},
		{"after that is no number", f.AgentToken, "GET", consolePath(f) + "?after=x", "", "422 consoleSeqNotANumber"},
		{"a negative before", f.AgentToken, "GET", consolePath(f) + "?before=-1", "", "422 consoleSeqNotANumber"},
		{"after before the limit", f.AgentToken, "GET", consolePath(f) + "?after=x&limit=0", "", "422 consoleSeqNotANumber"},

		{"broken JSON", f.AgentToken, "POST", consolePath(f), `{`, "400 malformedBody"},
		{"a text that is no string", f.AgentToken, "POST", consolePath(f), `{"text":3}`, "400 malformedBody"},
		{"no text before a kind that is no string", f.AgentToken, "POST", consolePath(f), `{"text":"","kind":3}`, "422 consoleEntryMissing"},
		{"a kind that is no string", f.AgentToken, "POST", consolePath(f), `{"text":"a","kind":3,"clientEntryId":"x"}`, "400 malformedBody"},
		{"an unknown kind before an identifier that is no string", f.AgentToken, "POST", consolePath(f), `{"text":"a","kind":"nonsense","clientEntryId":5}`, "422 consoleEntryKindUnknown"},
		{"an identifier that is no string", f.AgentToken, "POST", consolePath(f), `{"text":"a","clientEntryId":5}`, "400 malformedBody"},
		{"no text", f.AgentToken, "POST", consolePath(f), `{"kind":"nonsense"}`, "422 consoleEntryMissing"},
		{"only white space", f.AgentToken, "POST", consolePath(f), `{"text":" \n\t "}`, "422 consoleEntryMissing"},
		{"a control character", f.AgentToken, "POST", consolePath(f), `{"text":"a\u0007b‮` + long + `"}`, "422 consoleEntryHasControlCharacters"},
		{"an invisible character", f.AgentToken, "POST", consolePath(f), `{"text":"a‮b` + long + `"}`, "422 consoleEntryHasInvisibleCharacters"},
		{"too long", f.AgentToken, "POST", consolePath(f), `{"text":"` + long + `","kind":"nonsense"}`, "422 consoleEntryTooLong"},
		{"an unknown kind", f.AgentToken, "POST", consolePath(f), `{"text":"a","kind":"nonsense","clientEntryId":"x"}`, "422 consoleEntryKindUnknown"},
		{"an identifier that is none", f.AgentToken, "POST", consolePath(f), `{"text":"a","kind":"","clientEntryId":"x"}`, "422 consoleEntryDraftNotAnIdentifier"},

		{"no number", f.AgentToken, "PUT", consolePath(f) + "/read", `{}`, "422 consoleReadUpToMissing"},
		{"a number as text", f.AgentToken, "PUT", consolePath(f) + "/read", `{"upTo":"2"}`, "422 consoleReadUpToMissing"},
		{"a fraction", f.AgentToken, "PUT", consolePath(f) + "/read", `{"upTo":2.0}`, "422 consoleReadUpToMissing"},
		{"a negative number", f.AgentToken, "PUT", consolePath(f) + "/read", `{"upTo":-1}`, "422 consoleReadUpToMissing"},
		{"an exponent", f.AgentToken, "PUT", consolePath(f) + "/read", `{"upTo":1e2}`, "422 consoleReadUpToMissing"},
		{"more than an integer holds", f.AgentToken, "PUT", consolePath(f) + "/read", `{"upTo":99999999999999999999}`, "422 consoleReadUpToMissing"},
	} {
		if got, _ := consoleAnswer(t, s, step.token, step.method, step.path, step.body); got != step.want {
			t.Errorf("%s: %s, want %s", step.name, got, step.want)
		}
	}
	if console := f.Board.Consoles[f.Bruno.ID]; console.LastSeq != 0 || console.AgentReadSeq != 0 {
		t.Errorf("a refusal wrote: %+v", console)
	}
}

// An agent writes only while it holds the board: once its entry expired, or
// was released, it reads and marks but is told that the claim is missing, and
// that only after its entry was found sound. The owner writes without a claim.
func TestTheFakeLetsAnAgentWriteOnlyWhileItHoldsTheBoard(t *testing.T) {
	s, f := newSpeakingArea(t)
	claimAs(t, s, f, f.AgentToken, "minka-13k")
	if got, _ := consoleAnswer(t, s, f.AgentToken, "POST", consolePath(f), `{"text":"Here"}`); got != "201" {
		t.Fatalf("with a claim: %s", got)
	}

	s.SetNow(time.Now().Add(CoordinatorExpiresAfter + time.Minute))
	for _, step := range []struct{ method, path, body, want string }{
		{"POST", consolePath(f), `{"text":"Still here"}`, "422 consoleClaimMissing"},
		{"POST", consolePath(f), `{"text":"Still here","kind":"nonsense"}`, "422 consoleEntryKindUnknown"},
		{"POST", consolePath(f), `{"text":""}`, "422 consoleEntryMissing"},
		{"GET", consolePath(f), "", "200"},
		{"PUT", consolePath(f) + "/read", `{"upTo":1}`, "200"},
	} {
		if got, _ := consoleAnswer(t, s, f.AgentToken, step.method, step.path, step.body); got != step.want {
			t.Errorf("%s %s %s: %s, want %s", step.method, step.path, step.body, got, step.want)
		}
	}
	if got, _ := consoleAnswer(t, s, f.Token, "POST", consolePath(f), `{"text":"Noted"}`); got != "201" {
		t.Errorf("the owner without a claim: %s", got)
	}
}

// Nothing is written into the console of an archived area, and the owner
// and their agent are told so, with or without a claim and for an entry that
// arrived before as well. A mistake in the entry is told first, and somebody
// without a console learns of none. Reading and marking go on.
func TestTheFakeWritesNothingIntoTheConsoleOfAnArchivedArea(t *testing.T) {
	s, f := newSpeakingArea(t)
	const first = "7f1c2b9e-5d4a-4e3b-9c8d-1a2b3c4d5e6f"
	s.Tokens["minka_pat_anke"] = f.Anke.ID
	claimAs(t, s, f, f.AgentToken, "minka-13k")
	if got, _ := consoleAnswer(t, s, f.AgentToken, "POST", consolePath(f), `{"text":"Before","clientEntryId":"`+first+`"}`); got != "201" {
		t.Fatalf("before the area is archived: %s", got)
	}
	f.Area.Archived = true

	refused := []struct{ name, token, body, want string }{
		{"the owner", f.Token, `{"text":"After"}`, "422 areaArchived"},
		{"the agent with a claim", f.AgentToken, `{"text":"After"}`, "422 areaArchived"},
		{"an entry that arrived before", f.AgentToken, `{"text":"Before","clientEntryId":"` + first + `"}`, "422 areaArchived"},
		{"a member without a console", "minka_pat_anke", `{"text":"After"}`, "404 consoleNotOpened"},
		{"an empty text", f.Token, `{"text":""}`, "422 consoleEntryMissing"},
		{"an unknown kind", f.AgentToken, `{"text":"After","kind":"nonsense"}`, "422 consoleEntryKindUnknown"},
		{"an identifier that is none", f.Token, `{"text":"After","clientEntryId":"x"}`, "422 consoleEntryDraftNotAnIdentifier"},
		{"a text that is no string", f.Token, `{"text":5}`, "400 malformedBody"},
		{"a kind that is no string", f.AgentToken, `{"text":"After","kind":5}`, "400 malformedBody"},
		{"an identifier that is no string", f.Token, `{"text":"After","clientEntryId":5}`, "400 malformedBody"},
	}
	for _, step := range refused {
		if got, _ := consoleAnswer(t, s, step.token, "POST", consolePath(f), step.body); got != step.want {
			t.Errorf("%s: %s, want %s", step.name, got, step.want)
		}
	}
	s.SetNow(time.Now().Add(CoordinatorExpiresAfter + time.Minute))
	if got, _ := consoleAnswer(t, s, f.AgentToken, "POST", consolePath(f), `{"text":"After"}`); got != "422 areaArchived" {
		t.Errorf("the agent without a claim: %s, want 422 areaArchived", got)
	}

	for _, token := range []string{f.Token, f.AgentToken} {
		got, page := consoleAnswer(t, s, token, "GET", consolePath(f), "")
		if got != "200" || !slices.Equal(seqsOf(page), []int{1}) {
			t.Errorf("reading in an archived area: %s %v", got, page)
		}
		if got, _ := consoleAnswer(t, s, token, "PUT", consolePath(f)+"/read", `{"upTo":1}`); got != "200" {
			t.Errorf("marking in an archived area: %s", got)
		}
	}
	if console := f.Board.Consoles[f.Bruno.ID]; console.LastSeq != 1 || console.OwnerReadSeq != 1 || console.AgentReadSeq != 1 {
		t.Errorf("the console of an archived area: %+v", console)
	}
}

func consoleLinesOf(s *Server, person *Person) []string {
	lines := []string{}
	for _, n := range s.Notifications {
		if n.PersonID == person.ID && isAboutAConsole(n.Occasion) {
			lines = append(lines, fmt.Sprintf("%s %t", n.Occasion, n.Read))
		}
	}
	return lines
}

// The owner's entry rings each of their agents that holds the board, an
// agent's entry rings its owner only as a wait, and nobody hears of their own.
// Marking the console read settles the lines of that side alone, of every
// agent of the owner at once.
func TestTheFakeRingsTheOtherSideAndSettlesItsLinesWithTheMark(t *testing.T) {
	s, f := newSpeakingArea(t)
	// Every agent holding the board is rung only where no coordinator takes
	// the entry.
	s.KnowsNoCoordinators = true
	second := &Person{ID: newID(), Name: "Claude 2 (Bruno)", PrincipalID: f.Bruno.ID}
	idle := &Person{ID: newID(), Name: "Claude 3 (Bruno)", PrincipalID: f.Bruno.ID}
	ankes := &Person{ID: newID(), Name: "Claude (Anke) 2", PrincipalID: f.Anke.ID}
	for token, person := range map[string]*Person{"minka_pat_second": second, "minka_pat_idle": idle, "minka_pat_ankes": ankes} {
		s.People[person.ID] = person
		s.Tokens[token] = person.ID
		f.Area.MemberIDs = append(f.Area.MemberIDs, person.ID)
	}
	claimAs(t, s, f, f.AgentToken, "first")
	claimAs(t, s, f, "minka_pat_second", "second")
	claimAs(t, s, f, "minka_pat_ankes", "ankes")

	consoleAnswer(t, s, f.Token, "POST", consolePath(f), `{"text":"Please look at MNK-1"}`)
	consoleAnswer(t, s, f.AgentToken, "POST", consolePath(f), `{"text":"Which one first?","kind":"question"}`)
	consoleAnswer(t, s, f.AgentToken, "POST", consolePath(f), `{"text":"Blocked","kind":"waiting"}`)
	for person, want := range map[*Person][]string{
		f.Agent: {"console.message false"}, second: {"console.message false"}, idle: {}, ankes: {}, f.Anke: {},
		f.Bruno: {"console.waiting false"},
	} {
		if got := consoleLinesOf(s, person); !slices.Equal(got, want) {
			t.Errorf("%s hears %v, want %v", person.Name, got, want)
		}
	}

	var bell map[string]any
	getJSON(t, s, f.AgentToken, "/api/v1/me/notifications?after=0", &bell)
	line := bell["notifications"].([]any)[0].(map[string]any)
	subject := line["subject"].(map[string]any)
	if line["occasion"] != "console.message" || line["card"] != nil || subject["type"] != "board" || subject["id"] != f.Board.ID ||
		subject["shortId"] != nil || line["summary"] != "New in the coordinator console of "+f.Board.Title ||
		line["actor"].(map[string]any)["id"] != f.Bruno.ID {
		t.Errorf("the line: %v", line)
	}

	consoleAnswer(t, s, "minka_pat_second", "PUT", consolePath(f)+"/read", `{"upTo":0}`)
	for person, want := range map[*Person][]string{
		f.Agent: {"console.message true"}, second: {"console.message true"}, f.Bruno: {"console.waiting false"},
	} {
		if got := consoleLinesOf(s, person); !slices.Equal(got, want) {
			t.Errorf("after the agents' mark %s has %v, want %v", person.Name, got, want)
		}
	}
	consoleAnswer(t, s, f.Token, "PUT", consolePath(f)+"/read", `{"upTo":3}`)
	if got := consoleLinesOf(s, f.Bruno); !slices.Equal(got, []string{"console.waiting true"}) {
		t.Errorf("after the owner's mark: %v", got)
	}

	// Whoever is no member of the board's area is told nothing.
	f.Area.MemberIDs = slices.DeleteFunc(f.Area.MemberIDs, func(id string) bool { return id == f.Bruno.ID })
	if got, _ := consoleAnswer(t, s, f.AgentToken, "POST", consolePath(f), `{"text":"Blocked again","kind":"waiting"}`); got != "201" {
		t.Fatalf("the agent's second wait: %s", got)
	}
	if got := consoleLinesOf(s, f.Bruno); len(got) != 1 {
		t.Errorf("an owner outside the area hears %v", got)
	}
}

// Another person's agent reads the console of its own principal and nothing
// of anybody else's; a Minka from before the console knows none of the
// addresses.
func TestTheFakeKeepsAConsoleToItsOwnerAndTheirAgents(t *testing.T) {
	s, f := newSpeakingArea(t)
	ankes := &Person{ID: newID(), Name: "Claude (Anke) 2", PrincipalID: f.Anke.ID}
	s.People[ankes.ID] = ankes
	s.Tokens["minka_pat_ankes"] = ankes.ID
	s.Tokens[ankeToken] = f.Anke.ID
	f.Area.MemberIDs = append(f.Area.MemberIDs, ankes.ID)
	claimAs(t, s, f, f.AgentToken, "first")
	consoleAnswer(t, s, f.Token, "POST", consolePath(f), `{"text":"Secret plan"}`)

	if got, _ := consoleAnswer(t, s, "minka_pat_ankes", "GET", consolePath(f), ""); got != "404 consoleNotOpened" {
		t.Errorf("Anke's agent before its claim: %s", got)
	}
	claimAs(t, s, f, "minka_pat_ankes", "ankes")
	for _, token := range []string{"minka_pat_ankes", ankeToken} {
		got, page := consoleAnswer(t, s, token, "GET", consolePath(f), "")
		if got != "200" || len(seqsOf(page)) != 0 || marksOf(page) != [3]int{0, 0, 0} {
			t.Errorf("%s reads %s %v", token, got, page)
		}
	}

	s.KnowsNoConsole = true
	for _, step := range [][2]string{{"GET", consolePath(f)}, {"POST", consolePath(f)}, {"PUT", consolePath(f) + "/read"}} {
		if got, answer := consoleAnswer(t, s, f.Token, step[0], step[1], `{}`); got != "404" || answer != nil {
			t.Errorf("%s %s on a Minka without the console: %s %v", step[0], step[1], got, answer)
		}
	}
}
