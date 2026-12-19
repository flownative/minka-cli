package fakeapi

import (
	"fmt"
	"html"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ConsoleEntriesOnAPage is how many entries a page of a console carries
// without a limit, MostConsoleEntriesOnAPage the most it carries at all: a
// larger limit is cut to it, not refused.
const (
	ConsoleEntriesOnAPage     = 50
	MostConsoleEntriesOnAPage = 200
)

// maxConsoleEntryLength is the most characters an entry holds, counted after
// the line breaks are made "\n".
const maxConsoleEntryLength = 20000

// consoleEntryKinds are the kinds an entry takes; without one it is free.
var consoleEntryKinds = []string{"free", "status", "observation", "question", "waiting", "urgent"}

// Console is the coordinator console of one person on one board: the line
// between the person and their agents. LastSeq is the highest number handed
// out, which stays where entries are taken out of Entries.
type Console struct {
	Entries      []*ConsoleEntry // the oldest first
	LastSeq      int
	OwnerReadSeq int
	AgentReadSeq int // one mark for all agents of the owner

	// Notes are the versions of the coordination notes that are kept, the
	// newest first.
	Notes []*CoordinatorNotesVersion
}

// ConsoleEntry is one entry of a console.
type ConsoleEntry struct {
	Seq           int
	Kind          string
	AuthorID      string
	Session       string // the session of the agent's entry on the board when it wrote; empty for the owner
	Text          string // light Markdown, line breaks as "\n"
	ClientEntryID string
	CreatedAt     time.Time
	RefBoardID    string // the board the entry refers to; empty for none
}

func (s *Server) registerConsoleRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/boards/{boardId}/console", s.authenticated(s.consoleEntries))
	mux.HandleFunc("POST /api/v1/boards/{boardId}/console", s.authenticated(s.writeConsoleEntry))
	mux.HandleFunc("PUT /api/v1/boards/{boardId}/console/read", s.authenticated(s.markConsoleRead))
	mux.HandleFunc("GET /api/v1/boards/{boardId}/coordinator/notes", s.authenticated(s.coordinatorNotes))
	mux.HandleFunc("PUT /api/v1/boards/{boardId}/coordinator/notes", s.authenticated(s.writeCoordinatorNotes))
	mux.HandleFunc("GET /api/v1/boards/{boardId}/coordinator/notes/history", s.authenticated(s.coordinatorNotesHistory))
	s.registerCoordinatorRoutes(mux)
}

// OpenConsole opens the console of a person on a board as the first claim of
// one of their agents does, for a test that needs one without a claim.
func (s *Server) OpenConsole(board *Board, owner *Person) *Console {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.openConsole(board, owner.ID)
}

func (s *Server) openConsole(board *Board, ownerID string) *Console {
	if board.Consoles == nil {
		board.Consoles = map[string]*Console{}
	}
	if board.Consoles[ownerID] == nil {
		board.Consoles[ownerID] = &Console{}
	}
	return board.Consoles[ownerID]
}

// openConsoleFor opens the console of an agent's principal with the agent's
// claim. A human's own claim opens none.
func (s *Server) openConsoleFor(board *Board, claimant *Person) {
	if s.KnowsNoConsole || kindOf(claimant) != "agent" || claimant.PrincipalID == "" {
		return
	}
	s.openConsole(board, claimant.PrincipalID)
}

// consoleOwnerOf is whose console a person means on any board: a human their
// own, an agent its principal's.
func consoleOwnerOf(person *Person) string {
	if kindOf(person) == "agent" {
		return person.PrincipalID
	}
	return person.ID
}

// boardOfAConsole is a board on which the person could have a console, in the
// order of the controller: a board the person does not see as one of the team
// is not there, and only a human and an agent have a console at all. It has
// answered where it gives none.
func (s *Server) boardOfAConsole(w http.ResponseWriter, r *http.Request, person *Person) *Board {
	if s.KnowsNoConsole {
		unknownAddress(w)
		return nil
	}
	board := s.boardToCoordinate(r, person)
	if board == nil {
		notFound(w)
		return nil
	}
	if kind := kindOf(person); kind != "human" && kind != "agent" {
		writeJSON(w, http.StatusForbidden, errorBody("consoleNotAllowed", "Only a person and their agents have a coordinator console; a bot or a feed has none."))
		return nil
	}
	return board
}

func consoleNotOpened(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, errorBody("consoleNotOpened", "You have no coordinator console on this board; the first claim of one of your agents opens it."))
}

// openConsoleOf is the board and the person's console on it. Somebody on the
// team without one is told that none is opened, and learns nothing of the
// consoles of others.
func (s *Server) openConsoleOf(w http.ResponseWriter, r *http.Request, person *Person) (*Board, *Console) {
	board := s.boardOfAConsole(w, r, person)
	if board == nil {
		return nil, nil
	}
	console := board.Consoles[consoleOwnerOf(person)]
	if console == nil {
		consoleNotOpened(w)
		return nil, nil
	}
	return board, console
}

// consoleNumber is a number as the console reads one from the query: digits
// alone, leading zeros included.
var consoleNumber = regexp.MustCompile(`^[0-9]{1,18}$`)

// consoleEntries answers a page of the person's console. Without "after" it
// holds the last entries below "before", or below the end; with "after" the
// first ones above it. Either way the oldest stands first. Somebody without a
// console learns that before a mistake in the query.
func (s *Server) consoleEntries(w http.ResponseWriter, r *http.Request, person *Person) {
	board := s.boardOfAConsole(w, r, person)
	if board == nil {
		return
	}
	console := board.Consoles[consoleOwnerOf(person)]
	refuse := func(code, message string) {
		if console == nil {
			consoleNotOpened(w)
			return
		}
		unprocessable(w, code, message)
	}

	after, before, limit, ok := readConsoleQuery(r, refuse)
	if !ok {
		return
	}
	if console == nil {
		consoleNotOpened(w)
		return
	}
	s.writeConsolePage(w, person, console.Entries, console.LastSeq, console.OwnerReadSeq, console.AgentReadSeq, after, before, limit)
}

// readConsoleQuery reads "after", "before" and "limit" of a page; refuse
// answers a mistake in them.
func readConsoleQuery(r *http.Request, refuse func(code, message string)) (after, before *int, limit int, ok bool) {
	query := r.URL.Query()
	for name, target := range map[string]**int{"after": &after, "before": &before} {
		value := query.Get(name)
		if value == "" {
			continue
		}
		if !consoleNumber.MatchString(value) {
			refuse("consoleSeqNotANumber", `"after" and "before" have to be whole numbers of at least zero.`)
			return nil, nil, 0, false
		}
		number, _ := strconv.Atoi(value)
		*target = &number
	}
	limit = ConsoleEntriesOnAPage
	if value := query.Get("limit"); value != "" {
		number, _ := strconv.Atoi(value)
		if !consoleNumber.MatchString(value) || number < 1 {
			refuse("consoleLimitNotANumber", "The number of entries asked for has to be a whole number of at least one.")
			return nil, nil, 0, false
		}
		limit = min(number, MostConsoleEntriesOnAPage)
	}
	return after, before, limit, true
}

// writeConsolePage answers the page of a stream of entries numbered from 1:
// without "after" the last entries below "before", or below the end; with
// "after" the first ones above it. Either way the oldest stands first.
func (s *Server) writeConsolePage(w http.ResponseWriter, reader *Person, all []*ConsoleEntry, lastSeq, ownerReadSeq, agentReadSeq int, after, before *int, limit int) {
	above, below := 0, lastSeq+1
	if after != nil {
		above = *after
	}
	if before != nil {
		below = *before
	}
	var between []*ConsoleEntry
	for _, entry := range all {
		if entry.Seq > above && entry.Seq < below {
			between = append(between, entry)
		}
	}
	slices.SortFunc(between, func(a, b *ConsoleEntry) int { return a.Seq - b.Seq })
	if after != nil {
		between = between[:min(len(between), limit)]
	} else {
		between = between[max(len(between)-limit, 0):]
	}
	// An empty page counts as starting right above "after" where that was
	// given, and at its upper bound otherwise.
	first := below
	if after != nil {
		first = above + 1
	}
	if len(between) > 0 {
		first = between[0].Seq
	}
	hasEarlier := slices.ContainsFunc(all, func(entry *ConsoleEntry) bool { return entry.Seq < first })

	entries := []any{}
	for _, entry := range between {
		entries = append(entries, s.consoleEntryResource(entry, reader))
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"entries": entries, "lastSeq": lastSeq, "ownerReadSeq": ownerReadSeq, "agentReadSeq": agentReadSeq,
		"hasEarlier": hasEarlier,
	})
}

// writeConsoleEntry writes an entry into the person's console, in the order
// of the controller: the board, the console, the body, then field by field
// the text (no string, missing, control characters, invisible ones, the
// length), the kind (no string, unknown), the identifier of the client (no
// string, no UUID), and only then whether the writer may write at all: nobody
// into an area that is archived, which is told before anything else about
// the writer and also where the same identifier arrived before, and an agent
// only while it holds the board. The same identifier of the same author again
// writes nothing and answers the first entry with 200.
func (s *Server) writeConsoleEntry(w http.ResponseWriter, r *http.Request, person *Person) {
	board, console := s.openConsoleOf(w, r, person)
	if console == nil {
		return
	}
	fields, ok := readBody(w, r)
	if !ok {
		return
	}
	text, kind, clientEntryID, ok := readConsoleEntry(w, fields)
	if !ok {
		return
	}

	if s.refusedAsArchived(w, s.areaOf(board)) {
		return
	}
	isAgent := kindOf(person) == "agent"
	held := s.coordinatorOf(board, person)
	if isAgent && held == nil {
		unprocessable(w, "consoleClaimMissing", "An agent writes into the console only while it coordinates the board; claim it with PUT /boards/{boardId}/coordinator first.")
		return
	}

	for _, entry := range console.Entries {
		if entry.AuthorID == person.ID && entry.ClientEntryID == clientEntryID {
			writeJSON(w, http.StatusOK, s.consoleEntryResource(entry, person))
			return
		}
	}
	console.LastSeq++
	entry := &ConsoleEntry{Seq: console.LastSeq, Kind: kind, AuthorID: person.ID, Text: text, ClientEntryID: clientEntryID, CreatedAt: s.now, RefBoardID: board.ID}
	if isAgent {
		entry.Session = held.Session
	}
	console.Entries = append(console.Entries, entry)
	coordinator := s.coordinatorWritingFor(board, person)
	if coordinator != nil {
		s.addToTheCoordinator(coordinator, entry)
	}
	s.tellOfAConsoleEntry(board, person, entry, coordinator)
	writeJSON(w, http.StatusCreated, s.consoleEntryResource(entry, person))
}

// readConsoleEntry reads the fields of an entry one by one, each judged
// before the next one is looked at, so a later field that is no string is
// told only once the earlier ones hold. It has answered where it gives none.
func readConsoleEntry(w http.ResponseWriter, fields map[string]any) (text, kind, clientEntryID string, ok bool) {
	// Each field is read and judged before the next one is looked at, so a
	// later field that is no string is told only once the earlier ones hold.
	given, ok := stringField(w, fields, "text")
	if !ok {
		return "", "", "", false
	}
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(deref(given))
	switch {
	case phpTrim(text) == "":
		unprocessable(w, "consoleEntryMissing", `An entry of the console needs a "text".`)
		return "", "", "", false
	case !utf8.ValidString(text) || strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Cc, r) && r != '\t' && r != '\n' }):
		unprocessable(w, "consoleEntryHasControlCharacters", "An entry of the console must not contain control characters other than line breaks and tabs.")
		return "", "", "", false
	case hasInvisibleCharacters(text):
		unprocessable(w, "consoleEntryHasInvisibleCharacters", "An entry of the console must not contain invisible format characters such as direction marks, tags or zero-width spaces; the zero-width joiner and non-joiner are fine.")
		return "", "", "", false
	case utf8.RuneCountInString(text) > maxConsoleEntryLength:
		unprocessable(w, "consoleEntryTooLong", fmt.Sprintf("An entry of the console is too long. Use at most %d characters.", maxConsoleEntryLength))
		return "", "", "", false
	}
	kindGiven, ok := stringField(w, fields, "kind")
	if !ok {
		return "", "", "", false
	}
	kind = "free"
	if deref(kindGiven) != "" {
		kind = *kindGiven
	}
	if !slices.Contains(consoleEntryKinds, kind) {
		unprocessable(w, "consoleEntryKindUnknown", "The kind of an entry is one of free, status, observation, question, waiting and urgent.")
		return "", "", "", false
	}
	idGiven, ok := stringField(w, fields, "clientEntryId")
	if !ok {
		return "", "", "", false
	}
	clientEntryID = strings.ToLower(deref(idGiven))
	if clientEntryID == "" {
		clientEntryID = newID()
	}
	if !uuidPattern.MatchString(clientEntryID) {
		unprocessable(w, "consoleEntryDraftNotAnIdentifier", `The field "clientEntryId" has to be a UUID.`)
		return "", "", "", false
	}
	return text, kind, clientEntryID, true
}

// markConsoleRead moves the mark of the caller's side, the owner's or the
// agents', never back and never past the last entry, and settles the unread
// lines of that side's bell about this console, whatever the number says. It
// needs no claim and is taken in an archived area as well.
func (s *Server) markConsoleRead(w http.ResponseWriter, r *http.Request, person *Person) {
	board, console := s.openConsoleOf(w, r, person)
	if console == nil {
		return
	}
	upTo, ok := readUpTo(w, r)
	if !ok {
		return
	}

	upTo = min(upTo, console.LastSeq)
	ownerID := consoleOwnerOf(person)
	onTheAgentsSide := kindOf(person) == "agent"
	if onTheAgentsSide {
		console.AgentReadSeq = max(console.AgentReadSeq, upTo)
	} else {
		console.OwnerReadSeq = max(console.OwnerReadSeq, upTo)
	}
	for _, n := range s.Notifications {
		if n.SubjectID != board.ID || n.Read {
			continue
		}
		reader := s.People[n.PersonID]
		switch {
		case onTheAgentsSide && n.Occasion == "console.message" && reader != nil && reader.PrincipalID == ownerID,
			!onTheAgentsSide && n.Occasion == "console.waiting" && n.PersonID == ownerID:
			n.Read = true
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"lastSeq": console.LastSeq, "ownerReadSeq": console.OwnerReadSeq, "agentReadSeq": console.AgentReadSeq})
}

// wholeNumberWritten is a JSON number that is an integer of at least zero.
var wholeNumberWritten = regexp.MustCompile(`^-?0$|^[1-9][0-9]*$`)

func isAboutAConsole(occasion string) bool {
	return occasion == "console.message" || occasion == "console.waiting"
}

// tellOfAConsoleEntry writes the bell lines of an entry at once: the owner's
// entry reaches each of their agents that holds the board now, an agent's
// entry of the kind waiting its owner, and no other entry anybody; whoever is
// no member of the board's area is told nothing. Where the entry went to a
// coordinator as well, the owner's entry reaches its agent alone. The line
// is about the board and carries neither the entry nor a mark.
func (s *Server) tellOfAConsoleEntry(board *Board, author *Person, entry *ConsoleEntry, coordinator *SessionCoordinator) {
	members := s.areaOf(board).MemberIDs
	coordinatorID := ""
	if coordinator != nil {
		coordinatorID = coordinator.ID
	}
	line := func(personID, occasion, summary string) {
		// Only a member of the board's area is told.
		if !slices.Contains(members, personID) {
			return
		}
		s.notify(&Notification{
			PersonID: personID, Occasion: occasion, ActorID: author.ID, AreaID: board.AreaID,
			SubjectType: "board", SubjectID: board.ID, SubjectTitle: board.Title, Summary: summary + board.Title,
			CoordinatorID: coordinatorID,
		})
	}
	if kindOf(author) == "agent" {
		if entry.Kind == "waiting" {
			line(author.PrincipalID, "console.waiting", "Waiting for you in the coordinator console of ")
		}
		return
	}
	if coordinator != nil {
		if agent := s.People[coordinator.AgentID]; agent != nil && !agent.Retired {
			line(agent.ID, "console.message", "New in the coordinator console of ")
		}
		return
	}
	var agents []string
	for id, person := range s.People {
		if person.PrincipalID == author.ID && kindOf(person) == "agent" && !person.Retired && s.coordinatorOf(board, person) != nil {
			agents = append(agents, id)
		}
	}
	slices.Sort(agents)
	for _, id := range agents {
		line(id, "console.message", "New in the coordinator console of ")
	}
}

func (s *Server) consoleEntryResource(entry *ConsoleEntry, reader *Person) map[string]any {
	author := s.People[entry.AuthorID]
	resource := map[string]any{
		"seq": entry.Seq, "kind": entry.Kind,
		"author":  map[string]any{"id": author.ID, "name": author.Name, "kind": kindOf(author)},
		"session": nullable(entry.Session), "text": entry.Text, "html": consoleHTML(entry.Text), "createdAt": timestamp(entry.CreatedAt),
	}
	if !s.KnowsNoCoordinators {
		resource["ref"] = nil
		if entry.RefBoardID != "" {
			resource["ref"] = s.consoleRefResource(s.boardByID(entry.RefBoardID), reader)
		}
	}
	return resource
}

func (s *Server) boardByID(id string) *Board {
	for _, board := range s.Boards {
		if board.ID == id {
			return board
		}
	}
	return nil
}

var consoleBold = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)

// consoleHTML renders an entry far enough for a test to tell the text from
// its markup: escaped first, a paragraph per block, bold. Minka's renderer
// knows headings, lists and code as well.
func consoleHTML(text string) string {
	var b strings.Builder
	for _, block := range strings.Split(text, "\n\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		b.WriteString("<p>" + consoleBold.ReplaceAllString(html.EscapeString(strings.TrimSpace(block)), "<strong>$1</strong>") + "</p>")
	}
	return b.String()
}
