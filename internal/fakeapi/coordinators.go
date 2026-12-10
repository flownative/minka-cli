package fakeapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// SessionCoordinator is an agent of a person under the name of the session it
// claims boards with. It keeps one stream of console entries across the
// boards it holds, numbered on its own, and notes of its own.
type SessionCoordinator struct {
	ID      string
	OwnerID string
	AgentID string
	Name    string

	Entries      []*ConsoleEntry // copies of the entries, numbered in this stream
	LastSeq      int
	OwnerReadSeq int
	AgentReadSeq int
	Notes        []*CoordinatorNotesVersion // the newest first

	writtenAt time.Time
}

func (s *Server) registerCoordinatorRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/coordinators", s.authenticated(s.coordinators))
	mux.HandleFunc("GET /api/v1/coordinators/{coordinatorId}/console", s.authenticated(s.coordinatorConsole))
	mux.HandleFunc("POST /api/v1/coordinators/{coordinatorId}/console", s.authenticated(s.writeIntoCoordinator))
	mux.HandleFunc("PUT /api/v1/coordinators/{coordinatorId}/console/read", s.authenticated(s.markCoordinatorRead))
	mux.HandleFunc("GET /api/v1/coordinators/{coordinatorId}/notes", s.authenticated(s.notesOfACoordinator))
	mux.HandleFunc("PUT /api/v1/coordinators/{coordinatorId}/notes", s.authenticated(s.writeNotesOfACoordinator))
	mux.HandleFunc("GET /api/v1/coordinators/{coordinatorId}/notes/history", s.authenticated(s.notesHistoryOfACoordinator))
}

// coordinatorOfTheClaim is the coordinator an agent's claim under a session
// belongs to, made with the first claim; a human's claim has none.
func (s *Server) coordinatorOfTheClaim(agent *Person, session string) *SessionCoordinator {
	if s.KnowsNoCoordinators || kindOf(agent) != "agent" || agent.PrincipalID == "" {
		return nil
	}
	for _, coordinator := range s.SessionCoordinators {
		if coordinator.AgentID == agent.ID && coordinator.Name == session {
			return coordinator
		}
	}
	coordinator := &SessionCoordinator{ID: newID(), OwnerID: agent.PrincipalID, AgentID: agent.ID, Name: session, writtenAt: s.now}
	s.SessionCoordinators = append(s.SessionCoordinators, coordinator)
	return coordinator
}

// boardsHeldBy are the boards the coordinator's agent holds now under its
// name, the one renewed last first.
func (s *Server) boardsHeldBy(coordinator *SessionCoordinator) []*Board {
	agent := s.People[coordinator.AgentID]
	var held []*Board
	for _, board := range s.Boards {
		if c := s.coordinatorOf(board, agent); agent != nil && c != nil && c.Session == coordinator.Name {
			held = append(held, board)
		}
	}
	slices.SortStableFunc(held, func(a, b *Board) int {
		return b.Coordinators[agent.ID].LastSeenAt.Compare(a.Coordinators[agent.ID].LastSeenAt)
	})
	return held
}

// coordinatorWritingFor is the coordinator an entry through a board goes to
// as well: an agent's that of its claim, the owner's that of their agent
// holding the board, renewed last, the later claim on a tie.
func (s *Server) coordinatorWritingFor(board *Board, author *Person) *SessionCoordinator {
	var found *SessionCoordinator
	var renewed time.Time
	for _, coordinator := range s.SessionCoordinators {
		if coordinator.AgentID != author.ID && coordinator.OwnerID != author.ID {
			continue
		}
		agent := s.People[coordinator.AgentID]
		c := s.coordinatorOf(board, agent)
		if c == nil || c.Session != coordinator.Name {
			continue
		}
		if found == nil || !c.LastSeenAt.Before(renewed) {
			found, renewed = coordinator, c.LastSeenAt
		}
	}
	return found
}

// addToTheCoordinator numbers a copy of an entry in the coordinator's stream.
func (s *Server) addToTheCoordinator(coordinator *SessionCoordinator, entry *ConsoleEntry) *ConsoleEntry {
	coordinator.LastSeq++
	copied := *entry
	copied.Seq = coordinator.LastSeq
	coordinator.Entries = append(coordinator.Entries, &copied)
	coordinator.writtenAt = s.now
	return &copied
}

// readsTheCoordinator says whether a person reads a coordinator: its owner
// and its own agent.
func readsTheCoordinator(coordinator *SessionCoordinator, person *Person) bool {
	return person.ID == coordinator.OwnerID || person.ID == coordinator.AgentID
}

// coordinatorOfTheRequest is the coordinator the address names, as the
// person reads it; whoever does not read it learns nothing of it. It has
// answered where it gives none.
func (s *Server) coordinatorOfTheRequest(w http.ResponseWriter, r *http.Request, person *Person) *SessionCoordinator {
	if s.KnowsNoCoordinators {
		unknownAddress(w)
		return nil
	}
	if !s.refuseWhoHasNoConsole(w, person) {
		return nil
	}
	id := strings.ToLower(r.PathValue("coordinatorId"))
	for _, coordinator := range s.SessionCoordinators {
		if coordinator.ID == id && readsTheCoordinator(coordinator, person) {
			return coordinator
		}
	}
	notFound(w)
	return nil
}

func (s *Server) refuseWhoHasNoConsole(w http.ResponseWriter, person *Person) bool {
	if kind := kindOf(person); kind != "human" && kind != "agent" {
		writeJSON(w, http.StatusForbidden, errorBody("consoleNotAllowed", "Only a person and their agents have a coordinator console; a bot or a feed has none."))
		return false
	}
	return true
}

// coordinators answers the person's coordinators, the one written to last
// first: a human's all, an agent the ones it is.
func (s *Server) coordinators(w http.ResponseWriter, r *http.Request, person *Person) {
	if s.KnowsNoCoordinators {
		unknownAddress(w)
		return
	}
	if !s.refuseWhoHasNoConsole(w, person) {
		return
	}
	var mine []*SessionCoordinator
	for _, coordinator := range s.SessionCoordinators {
		if readsTheCoordinator(coordinator, person) {
			mine = append(mine, coordinator)
		}
	}
	slices.SortStableFunc(mine, func(a, b *SessionCoordinator) int { return b.writtenAt.Compare(a.writtenAt) })
	listed := []any{}
	for _, coordinator := range mine {
		listed = append(listed, s.sessionCoordinatorResource(coordinator, person))
	}
	writeJSON(w, http.StatusOK, map[string]any{"coordinators": listed})
}

func (s *Server) sessionCoordinatorResource(coordinator *SessionCoordinator, reader *Person) map[string]any {
	agent := s.People[coordinator.AgentID]
	boards := []any{}
	for _, board := range s.boardsHeldBy(coordinator) {
		boards = append(boards, s.consoleRefResource(board, reader))
	}
	return map[string]any{
		"id": coordinator.ID, "name": coordinator.Name,
		"agent":  map[string]any{"id": agent.ID, "name": agent.Name, "retired": agent.Retired},
		"boards": boards, "lastSeq": coordinator.LastSeq, "ownerReadSeq": coordinator.OwnerReadSeq, "agentReadSeq": coordinator.AgentReadSeq,
	}
}

// consoleRefResource names a board as the reader sees it, all but its type
// null where the reader no longer sees it.
func (s *Server) consoleRefResource(board *Board, reader *Person) map[string]any {
	if board == nil || reader == nil || s.visibleBoard(board.ID, reader) == nil {
		return map[string]any{"type": "board", "id": nil, "title": nil, "areaId": nil, "area": nil}
	}
	area := s.areaOf(board)
	return map[string]any{"type": "board", "id": board.ID, "title": board.Title, "areaId": board.AreaID, "area": map[string]any{"id": area.ID, "name": area.Name}}
}

func (s *Server) coordinatorConsole(w http.ResponseWriter, r *http.Request, person *Person) {
	coordinator := s.coordinatorOfTheRequest(w, r, person)
	if coordinator == nil {
		return
	}
	after, before, limit, ok := readConsoleQuery(r, func(code, message string) { unprocessable(w, code, message) })
	if !ok {
		return
	}
	s.writeConsolePage(w, person, coordinator.Entries, coordinator.LastSeq, coordinator.OwnerReadSeq, coordinator.AgentReadSeq, after, before, limit)
}

// writeIntoCoordinator writes an entry into the console of a board the
// coordinator holds: "refBoardId" names one and the entry refers to it, else
// it goes to the board renewed last and refers to none. The text, kind and
// identifier are read as on a board; then an archived area is refused before
// a board not held, before a coordinator that holds none.
func (s *Server) writeIntoCoordinator(w http.ResponseWriter, r *http.Request, person *Person) {
	coordinator := s.coordinatorOfTheRequest(w, r, person)
	if coordinator == nil {
		return
	}
	fields, ok := readBody(w, r)
	if !ok {
		return
	}
	ref, ok := stringField(w, fields, "refBoardId")
	if !ok {
		return
	}
	refBoardID := strings.ToLower(deref(ref))
	if refBoardID != "" && !uuidPattern.MatchString(refBoardID) {
		unprocessable(w, "consoleRefNotAnIdentifier", `The field "refBoardId" has to be a UUID.`)
		return
	}
	text, kind, clientEntryID, ok := readConsoleEntry(w, fields)
	if !ok {
		return
	}
	held := s.boardsHeldBy(coordinator)
	var board *Board
	for _, candidate := range held {
		if refBoardID == "" || candidate.ID == refBoardID {
			board = candidate
			break
		}
	}
	if board != nil && s.refusedAsArchived(w, s.areaOf(board)) {
		return
	}
	switch {
	case board == nil && refBoardID != "":
		unprocessable(w, "consoleRefNotHeld", "An entry refers to a board its coordinator holds now; \"refBoardId\" names none of them.")
		return
	case board == nil:
		unprocessable(w, "coordinatorHoldsNoBoard", "A coordinator is written to only while it holds a board; its agent claims one with PUT /boards/{boardId}/coordinator.")
		return
	}

	for _, entry := range coordinator.Entries {
		if entry.AuthorID == person.ID && entry.ClientEntryID == clientEntryID {
			writeJSON(w, http.StatusOK, s.consoleEntryResource(entry, person))
			return
		}
	}
	console := s.openConsole(board, coordinator.OwnerID)
	console.LastSeq++
	entry := &ConsoleEntry{Seq: console.LastSeq, Kind: kind, AuthorID: person.ID, Text: text, ClientEntryID: clientEntryID, CreatedAt: s.now, RefBoardID: refBoardID}
	if person.ID == coordinator.AgentID {
		entry.Session = coordinator.Name
	}
	console.Entries = append(console.Entries, entry)
	numbered := s.addToTheCoordinator(coordinator, entry)
	s.tellOfAConsoleEntry(board, person, entry, coordinator)
	writeJSON(w, http.StatusCreated, s.consoleEntryResource(numbered, person))
}

// markCoordinatorRead moves the side's mark of the coordinator's console and
// settles that side's bell lines about it.
func (s *Server) markCoordinatorRead(w http.ResponseWriter, r *http.Request, person *Person) {
	coordinator := s.coordinatorOfTheRequest(w, r, person)
	if coordinator == nil {
		return
	}
	upTo, ok := readUpTo(w, r)
	if !ok {
		return
	}
	upTo = min(upTo, coordinator.LastSeq)
	onTheAgentsSide := kindOf(person) == "agent"
	if onTheAgentsSide {
		coordinator.AgentReadSeq = max(coordinator.AgentReadSeq, upTo)
	} else {
		coordinator.OwnerReadSeq = max(coordinator.OwnerReadSeq, upTo)
	}
	for _, n := range s.Notifications {
		if n.CoordinatorID != coordinator.ID || n.Read {
			continue
		}
		if onTheAgentsSide && n.Occasion == "console.message" || !onTheAgentsSide && n.Occasion == "console.waiting" {
			n.Read = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"lastSeq": coordinator.LastSeq, "ownerReadSeq": coordinator.OwnerReadSeq, "agentReadSeq": coordinator.AgentReadSeq})
}

func (s *Server) notesOfACoordinator(w http.ResponseWriter, r *http.Request, person *Person) {
	coordinator := s.coordinatorOfTheRequest(w, r, person)
	if coordinator == nil {
		return
	}
	writeJSON(w, http.StatusOK, s.coordinatorNotesResource(newestOf(coordinator.Notes)))
}

func (s *Server) notesHistoryOfACoordinator(w http.ResponseWriter, r *http.Request, person *Person) {
	coordinator := s.coordinatorOfTheRequest(w, r, person)
	if coordinator == nil {
		return
	}
	versions := []any{}
	for _, version := range coordinator.Notes {
		versions = append(versions, s.coordinatorNotesResource(version))
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

// writeNotesOfACoordinator writes the notes as through a board, by the
// coordinator's own agent while it holds a board, without a session.
func (s *Server) writeNotesOfACoordinator(w http.ResponseWriter, r *http.Request, person *Person) {
	coordinator := s.coordinatorOfTheRequest(w, r, person)
	if coordinator == nil {
		return
	}
	if s.BeforeWritingNotesOfACoordinator != nil {
		s.BeforeWritingNotesOfACoordinator(coordinator)
	}
	write, ok := readNotesWrite(w, r, person)
	if !ok {
		return
	}
	held := s.boardsHeldBy(coordinator)
	for _, board := range held {
		if s.refusedAsArchived(w, s.areaOf(board)) {
			return
		}
	}
	if len(held) == 0 || person.ID != coordinator.AgentID {
		unprocessable(w, "coordinatorHoldsNoBoard", "A coordinator is written to only while it holds a board; its agent claims one with PUT /boards/{boardId}/coordinator.")
		return
	}
	write.session = coordinator.Name
	s.writeNotesVersion(w, &coordinator.Notes, person, write)
}

// readUpTo reads the number a console has been read up to: any whole number
// of at least zero that a machine integer holds, however many digits it
// has; one written as a fraction or with an exponent is refused.
func readUpTo(w http.ResponseWriter, r *http.Request) (int, bool) {
	fields, ok := readBodyWith(w, r, true)
	if !ok {
		return 0, false
	}
	number, isNumber := fields["upTo"].(json.Number)
	upTo, err := strconv.Atoi(number.String())
	if !isNumber || !wholeNumberWritten.MatchString(number.String()) || err != nil {
		unprocessable(w, "consoleReadUpToMissing", "The number the console has been read up to has to be a whole number of at least zero.")
		return 0, false
	}
	return upTo, true
}

// CoordinatorNamed is the coordinator of an agent under a name, for a test.
func (s *Server) CoordinatorNamed(agent *Person, name string) *SessionCoordinator {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, coordinator := range s.SessionCoordinators {
		if coordinator.AgentID == agent.ID && coordinator.Name == name {
			return coordinator
		}
	}
	return nil
}

// ClaimAs makes an agent hold a board under a session name, as its claim
// does, for a test that needs a coordinator without going through the CLI.
func (s *Server) ClaimAs(board *Board, agent *Person, session string) *SessionCoordinator {
	s.mu.Lock()
	defer s.mu.Unlock()
	if board.Coordinators == nil {
		board.Coordinators = map[string]*Coordinator{}
	}
	board.Coordinators[agent.ID] = &Coordinator{Session: session, Since: s.now, LastSeenAt: s.now}
	s.openConsoleFor(board, agent)
	return s.coordinatorOfTheClaim(agent, session)
}
