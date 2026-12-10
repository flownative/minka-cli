package fakeapi

import (
	"slices"
	"testing"
	"time"
)

// twoBoardsOfOneCoordinator has the agent claim the fixture's board and a
// second one under the same session name.
func twoBoardsOfOneCoordinator(t *testing.T) (*Server, *Fixture, *Board, *SessionCoordinator) {
	t.Helper()
	s, f := newSpeakingArea(t)
	second := &Board{ID: newID(), AreaID: f.Board.AreaID, Title: "Second board"}
	s.Boards = append(s.Boards, second)
	claimAs(t, s, f, f.AgentToken, "planning")
	s.now = s.now.Add(time.Minute)
	if got, _ := answerTo(t, s, f.AgentToken, "PUT", "/api/v1/boards/"+second.ID+"/coordinator", `{"session":"planning"}`); got != "200" {
		t.Fatalf("the claim of the second board: %s", got)
	}
	coordinator := s.CoordinatorNamed(f.Agent, "planning")
	if coordinator == nil {
		t.Fatal("the claims made no coordinator")
	}
	return s, f, second, coordinator
}

func TestTheFakeKeepsOneCoordinatorAcrossTheBoardsOfASession(t *testing.T) {
	s, f, second, coordinator := twoBoardsOfOneCoordinator(t)
	path := "/api/v1/coordinators/" + coordinator.ID

	var listed struct {
		Coordinators []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Boards []struct {
				ID string `json:"id"`
			} `json:"boards"`
		} `json:"coordinators"`
	}
	for _, token := range []string{f.Token, f.AgentToken} {
		getJSON(t, s, token, "/api/v1/coordinators", &listed)
		if len(listed.Coordinators) != 1 || listed.Coordinators[0].ID != coordinator.ID || len(listed.Coordinators[0].Boards) != 2 || listed.Coordinators[0].Boards[0].ID != second.ID {
			t.Errorf("the coordinators as %s reads them: %+v", token, listed)
		}
	}

	// An entry through a board stands in the coordinator's stream as well.
	consoleAnswer(t, s, f.AgentToken, "POST", consolePath(f), `{"text":"Through the board"}`)
	if got, answer := answerTo(t, s, f.Token, "POST", path+"/console", `{"text":"To the second","refBoardId":"`+second.ID+`"}`); got != "201" || answer["seq"] != float64(2) || answer["ref"].(map[string]any)["id"] != second.ID {
		t.Errorf("the owner's entry with a reference: %s %v", got, answer)
	}
	if got, answer := answerTo(t, s, f.Token, "POST", path+"/console", `{"text":"To the whole"}`); got != "201" || answer["ref"] != nil {
		t.Errorf("the owner's entry without a reference: %s %v", got, answer)
	}
	if got := consoleLinesOf(s, f.Agent); !slices.Equal(got, []string{"console.message false", "console.message false"}) {
		t.Errorf("the coordinator's agent hears %v", got)
	}
	if got, answer := answerTo(t, s, f.Token, "PUT", path+"/console/read", `{"upTo":3}`); got != "200" || answer["ownerReadSeq"] != float64(3) {
		t.Errorf("the owner's mark: %s %v", got, answer)
	}
	if got, answer := answerTo(t, s, f.AgentToken, "PUT", path+"/console/read", `{"upTo":3}`); got != "200" || answer["agentReadSeq"] != float64(3) {
		t.Errorf("the agent's mark: %s %v", got, answer)
	}
	if got := consoleLinesOf(s, f.Agent); !slices.Equal(got, []string{"console.message true", "console.message true"}) {
		t.Errorf("the agent's mark left %v", got)
	}

	// Somebody else learns nothing of the coordinator.
	if got, _ := answerTo(t, s, f.StrangerToken, "GET", path+"/console", ""); got != "404" {
		t.Errorf("another person reads the coordinator: %s", got)
	}
	if got, answer := answerTo(t, s, f.Token, "POST", path+"/console", `{"text":"x","refBoardId":"`+newID()+`"}`); got != "422 consoleRefNotHeld" {
		t.Errorf("a reference to a board not held: %s %v", got, answer)
	}

	// The notes are the coordinator's agent's to write, without a session.
	if got, answer := answerTo(t, s, f.AgentToken, "PUT", path+"/notes", `{"body":"## Running\nMNK-1","expectedUpdatedAt":null}`); got != "200" || answer["session"] != "planning" {
		t.Errorf("the agent's notes: %s %v", got, answer)
	}
	if got, _ := answerTo(t, s, f.Token, "PUT", path+"/notes", `{"body":"x","expectedUpdatedAt":null}`); got != "403 coordinatorNotesNotAllowed" {
		t.Errorf("the owner wrote the notes: %s", got)
	}

	f.Area.Archived = true
	if got, answer := answerTo(t, s, f.Token, "POST", path+"/console", `{"text":"Archived"}`); got != "422 areaArchived" {
		t.Errorf("an entry into an archived area: %s %v", got, answer)
	}
	f.Area.Archived = false

	if got, _ := answerTo(t, s, f.AgentToken, "DELETE", "/api/v1/boards/"+f.Board.ID+"/coordinator", ""); got != "204" {
		t.Fatalf("release: %s", got)
	}
	if got, _ := answerTo(t, s, f.AgentToken, "DELETE", "/api/v1/boards/"+second.ID+"/coordinator", ""); got != "204" {
		t.Fatalf("release: %s", got)
	}
	if got, answer := answerTo(t, s, f.Token, "POST", path+"/console", `{"text":"Anybody?"}`); got != "422 coordinatorHoldsNoBoard" {
		t.Errorf("an entry into a coordinator that holds no board: %s %v", got, answer)
	}
}
