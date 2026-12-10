package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/flownative/minka-cli/internal/fakeapi"
)

// aSecondBoard adds a board to the fixture's area.
func (e *testEnv) aSecondBoard() *fakeapi.Board {
	second := &fakeapi.Board{ID: "0199cccc-0000-7000-8000-000000000002", AreaID: e.fixture.Board.AreaID, Title: "Second board"}
	e.server.Boards = append(e.server.Boards, second)
	return second
}

// coordinatorsOf reads the coordinators as the fake keeps them for a person.
func coordinatorsOf(t *testing.T, e *testEnv) []map[string]any {
	t.Helper()
	env, r := e.runJSON("", "coordinators", "list")
	expectCode(t, r, ExitOK)
	var data struct {
		Coordinators []map[string]any `json:"coordinators"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil {
		t.Fatal(err)
	}
	return data.Coordinators
}

func TestCoordinatorsListNamesTheBoardsAndWhatIsUnread(t *testing.T) {
	e := newAgentEnv(t)
	second := e.aSecondBoard()
	coordinator := e.server.ClaimAs(e.fixture.Board, e.fixture.Agent, "planning")
	e.server.ClaimAs(second, e.fixture.Agent, "planning")
	expectCode(t, e.run("", "boards", "console", "write", e.fixture.Board.ID, "Started"), ExitOK)

	listed := coordinatorsOf(t, e)
	if len(listed) != 1 || listed[0]["id"] != coordinator.ID || len(listed[0]["boards"].([]any)) != 2 || listed[0]["lastSeq"] != float64(1) {
		t.Fatalf("listed %v", listed)
	}
	r := e.run("", "coordinators", "list", "--styled")
	expectCode(t, r, ExitOK)
	for _, want := range []string{"planning (" + coordinator.ID + "), agent ", "Test-Projekt / Second board", "last entry 1, 1 unread entry for you"} {
		if !strings.Contains(r.stdout, want) {
			t.Errorf("the list does not say %q:\n%s", want, r.stdout)
		}
	}

	e.server.KnowsNoCoordinators = true
	env, r := e.runJSON("", "coordinators", "list")
	expectCode(t, r, ExitNotFound)
	if !strings.Contains(env.Error, "does not know coordinators yet") {
		t.Errorf("an older Minka: %q", env.Error)
	}
}

func TestCoordinatorsConsoleTakesANameAndWritesWithAReference(t *testing.T) {
	e := newTestEnv(t)
	second := e.aSecondBoard()
	coordinator := e.server.ClaimAs(e.fixture.Board, e.fixture.Agent, "planning")
	e.server.ClaimAs(second, e.fixture.Agent, "planning")

	env, r := e.runJSON("", "coordinators", "console", "write", "planning", "Look at the second", "--board", second.ID, "--kind", "question")
	expectCode(t, r, ExitOK)
	var entry map[string]any
	_ = json.Unmarshal(env.Data, &entry)
	if entry["seq"] != float64(1) || entry["ref"].(map[string]any)["id"] != second.ID {
		t.Errorf("the entry %v", entry)
	}
	last := e.server.Requests()[len(e.server.Requests())-1]
	if last.Method != http.MethodPost || last.Path != "/api/v1/coordinators/"+coordinator.ID+"/console" || !strings.Contains(string(last.Body), `"refBoardId":"`+second.ID+`"`) {
		t.Errorf("the write went out as %s %s %s", last.Method, last.Path, last.Body)
	}

	r = e.run("", "coordinators", "console", "show", coordinator.ID, "--unread", "--styled")
	expectCode(t, r, ExitOK)
	if !strings.Contains(r.stdout, "on Test-Projekt / Second board") || !strings.Contains(r.stdout, "minka coordinators console mark-read "+coordinator.ID+" --up-to 1") {
		t.Errorf("the console:\n%s", r.stdout)
	}
	env, r = e.runJSON("", "coordinators", "console", "mark-read", "planning", "--up-to", "1")
	expectCode(t, r, ExitOK)
	if !strings.Contains(env.Summary, "up to 1 of 1") {
		t.Errorf("the mark: %s", env.Summary)
	}

	// A name two agents carry is told apart by the ID.
	other := &fakeapi.Person{ID: "0199dddd-0000-7000-8000-000000000003", Name: "Claude 2 (Bruno)", PrincipalID: e.fixture.Bruno.ID}
	e.server.People[other.ID] = other
	e.fixture.Area.MemberIDs = append(e.fixture.Area.MemberIDs, other.ID)
	e.server.ClaimAs(second, other, "planning")
	env, r = e.runJSON("", "coordinators", "console", "show", "planning")
	expectCode(t, r, ExitAmbiguous)
	if !strings.Contains(env.Hint, coordinator.ID) {
		t.Errorf("the hint does not name the IDs: %s", env.Hint)
	}
	_, r = e.runJSON("", "coordinators", "console", "show", "nobody")
	expectCode(t, r, ExitNotFound)

	env, r = e.runJSON("", "coordinators", "console", "write", coordinator.ID, "x", "--board", "0199eeee-0000-7000-8000-000000000004")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "consoleRefNotHeld" || !strings.Contains(env.Hint, "minka coordinators list") {
		t.Errorf("a board not held: %v %s", env.Meta, env.Hint)
	}
}

func TestCoordinatorsNotesAreWrittenWithoutASession(t *testing.T) {
	e := newAgentEnv(t)
	coordinator := e.server.ClaimAs(e.fixture.Board, e.fixture.Agent, "planning")

	expectCode(t, e.run("## Running\nMNK-1\n", "coordinators", "notes", "set", "planning", "-", "--expect", "none"), ExitOK)
	expectCode(t, e.run("MNK-2\n", "coordinators", "notes", "section", "append", "planning", "Running", "-"), ExitOK)
	if notes := coordinator.Notes; len(notes) != 2 || !strings.Contains(notes[0].Body, "MNK-1\nMNK-2\n") || notes[0].Session != "planning" {
		t.Fatalf("the notes %q", notes[0].Body)
	}
	for _, r := range e.server.Requests() {
		if r.Method == http.MethodPut && strings.Contains(string(r.Body), `"session"`) {
			t.Errorf("a write at the coordinator named a session: %s", r.Body)
		}
	}
	env, r := e.runJSON("", "coordinators", "notes", "show", coordinator.ID, "--section", "Running")
	expectCode(t, r, ExitOK)
	if !strings.Contains(string(env.Data), "MNK-2") {
		t.Errorf("the section %s", env.Data)
	}
	if _, r := e.runJSON("", "coordinators", "notes", "set", "planning", "x", "--expect", "none", "--session", "planning"); r.code != ExitUsage {
		t.Errorf("--session was taken at a coordinator: %d", r.code)
	}

	e.fixture.Area.Archived = true
	env, r = e.runJSON("", "coordinators", "notes", "section", "set", "planning", "Running", "MNK-3")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "areaArchived" {
		t.Errorf("notes in an archived area: %v", env.Meta)
	}
	e.fixture.Area.Archived = false

	expectCode(t, e.run("", "boards", "coordinator", "release", e.fixture.Board.ID), ExitOK)
	env, r = e.runJSON("", "coordinators", "notes", "set", "planning", "x", "--expect", "none")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "coordinatorHoldsNoBoard" || !strings.Contains(env.Hint, "claim") {
		t.Errorf("a coordinator that holds no board: %v %s", env.Meta, env.Hint)
	}
}

func TestAClaimSaysWhichOtherBoardsTheCoordinatorHolds(t *testing.T) {
	e := newAgentEnv(t)
	second := e.aSecondBoard()
	expectCode(t, e.run("", "boards", "coordinator", "claim", e.fixture.Board.ID, "--session", "planning"), ExitOK)
	env, r := e.runJSON("", "boards", "coordinator", "claim", second.ID, "--session", "planning")
	expectCode(t, r, ExitOK)
	coordinator := e.server.CoordinatorNamed(e.fixture.Agent, "planning")
	if !strings.Contains(env.Notice, `"planning" holds 1 other board as well: Test-Projekt / `+e.fixture.Board.Title) || !strings.Contains(env.Notice, "minka coordinators console show "+coordinator.ID) {
		t.Errorf("the notice %q", env.Notice)
	}
	if !hasBreadcrumb(env, "minka notifications wait --board "+second.ID+" --board "+e.fixture.Board.ID+" --json") {
		t.Errorf("the wait does not name both boards: %v", env.Breadcrumbs)
	}

	env, r = e.runJSON("", "boards", "coordinator", "claim", second.ID, "--session", "other")
	expectCode(t, r, ExitOK)
	if strings.Contains(env.Notice, "other board") {
		t.Errorf("a coordinator of one board was told of others: %q", env.Notice)
	}
}

func TestAWaitShowsOneLineForTheConsoleOfACoordinator(t *testing.T) {
	e := newAgentEnv(t)
	second := e.aSecondBoard()
	coordinator := e.server.ClaimAs(e.fixture.Board, e.fixture.Agent, "planning")
	e.server.ClaimAs(second, e.fixture.Agent, "planning")
	read := "minka coordinators console show " + coordinator.ID + " --unread"

	e.aLineArrivesInTheWait(e.aConsoleLine("console.message", e.fixture.Board), e.aConsoleLine("console.message", second))
	env, r := e.runWaitJSON(nil, "--board", e.fixture.Board.ID)
	expectCode(t, r, ExitOK)
	if lines := linesOf(t, env); len(lines) != 1 || !hasBreadcrumb(env, read+" --json") || !strings.Contains(env.Notice, "1 further line about a coordinator console left out") {
		t.Errorf("the lines %v, breadcrumbs %v, notice %q", lines, env.Breadcrumbs, env.Notice)
	}

	// --board lets through the line of another board the coordinator holds.
	e.aLineArrivesInTheWait(e.aConsoleLine("console.message", second))
	env, r = e.runWaitJSON(nil, "--board", e.fixture.Board.ID, "--column", "Doing")
	expectCode(t, r, ExitOK)
	if lines := linesOf(t, env); len(lines) != 1 || lines[0]["occasion"] != "console.message" {
		t.Errorf("the line of the second board: %v", lines)
	}
}

func TestMarkingABoardReadMarksTheCoordinatorAlong(t *testing.T) {
	e := newTestEnv(t)
	second := e.aSecondBoard()
	coordinator := e.server.ClaimAs(e.fixture.Board, e.fixture.Agent, "planning")
	e.server.ClaimAs(second, e.fixture.Agent, "planning")
	board := e.fixture.Board.ID
	for i, write := range [][]string{{board, "One"}, {board, "Two"}, {second.ID, "Elsewhere"}, {board, "Three"}} {
		e.server.SetNow(time.Date(2026, 9, 13, 14, 3, i, 0, time.UTC))
		expectCode(t, e.run("", "boards", "console", "write", write[0], write[1]), ExitOK)
	}

	e.vars["MINKA_TOKEN"] = e.fixture.AgentToken
	env, r := e.runJSON("", "boards", "console", "mark-read", board, "--up-to", "3")
	expectCode(t, r, ExitOK)
	if coordinator.AgentReadSeq != 2 || !strings.Contains(env.Notice, `marked the console of the coordinator "planning" read up to 2`) {
		t.Errorf("the coordinator's mark %d, notice %q", coordinator.AgentReadSeq, env.Notice)
	}
	expectCode(t, e.run("", "boards", "console", "mark-read", second.ID, "--up-to", "1"), ExitOK)
	if coordinator.AgentReadSeq != 4 {
		t.Errorf("after the second board the coordinator's mark is %d, want 4", coordinator.AgentReadSeq)
	}

	e.server.KnowsNoCoordinators = true
	env, r = e.runJSON("", "boards", "console", "mark-read", board, "--up-to", "3")
	expectCode(t, r, ExitOK)
	if env.Notice != "" {
		t.Errorf("an older Minka gave a notice: %q", env.Notice)
	}
}

func hasBreadcrumb(env envelope, cmd string) bool {
	for _, crumb := range env.Breadcrumbs {
		if crumb.Cmd == cmd {
			return true
		}
	}
	return false
}
