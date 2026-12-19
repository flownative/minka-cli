package fakeapi

import (
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// CoordinatorNotesVersionsKept is how many versions of the coordination notes
// a console keeps; a write beyond them drops the oldest.
const CoordinatorNotesVersionsKept = 20

// CoordinatorNotesVersion is one version of the coordination notes of a
// console: where the coordinator stood when its session wrote them.
type CoordinatorNotesVersion struct {
	Body      string // light Markdown, line breaks as "\n"
	AuthorID  string
	Session   string // the session that wrote the version, as the writer sent it
	WrittenAt time.Time
}

func (s *Server) knowsNoCoordinatorNotes() bool {
	return s.KnowsNoConsole || s.KnowsNoCoordinatorNotes
}

// consoleOfTheNotes is the board and the console the notes of the person hang
// on, refused as the console itself is. It has answered where it gives none.
func (s *Server) consoleOfTheNotes(w http.ResponseWriter, r *http.Request, person *Person) (*Board, *Console) {
	if s.knowsNoCoordinatorNotes() {
		unknownAddress(w)
		return nil, nil
	}
	return s.openConsoleOf(w, r, person)
}

// coordinatorNotes answers the notes in force. Whoever reads the console
// reads them, an agent without a claim and in an archived area as well.
func (s *Server) coordinatorNotes(w http.ResponseWriter, r *http.Request, person *Person) {
	_, console := s.consoleOfTheNotes(w, r, person)
	if console == nil {
		return
	}
	writeJSON(w, http.StatusOK, s.coordinatorNotesResource(newestNotesOf(console)))
}

// coordinatorNotesHistory answers the versions that are kept, the newest
// first.
func (s *Server) coordinatorNotesHistory(w http.ResponseWriter, r *http.Request, person *Person) {
	_, console := s.consoleOfTheNotes(w, r, person)
	if console == nil {
		return
	}
	versions := []any{}
	for _, version := range console.Notes {
		versions = append(versions, s.coordinatorNotesResource(version))
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": versions})
}

// writeCoordinatorNotes replaces the notes whole, in the order of the
// controller: the board and the console, then the writer, who has to be an
// agent, before the body is read at all; the text (no string, missing,
// control characters, invisible ones, the length); the expectation, which has
// to be named, null included; an empty text, which needs "allowEmpty", read
// only for an empty text; the session, read last. Then the write itself: an
// archived area, or a session that does not hold the board, before the
// text in force, which writes nothing and is no conflict whatever was
// expected, before a version newer than the one expected.
func (s *Server) writeCoordinatorNotes(w http.ResponseWriter, r *http.Request, person *Person) {
	board, console := s.consoleOfTheNotes(w, r, person)
	if console == nil {
		return
	}
	if s.BeforeWritingCoordinatorNotes != nil {
		s.BeforeWritingCoordinatorNotes(console)
	}
	write, ok := readNotesWrite(w, r, person)
	if !ok {
		return
	}
	if s.refusedAsArchived(w, s.areaOf(board)) {
		return
	}
	if held := s.coordinatorOf(board, person); held == nil || held.Session != write.session {
		unprocessable(w, "coordinatorNotesClaimMissing", `An agent writes the coordination notes only from the session that coordinates the board: send it as "session", and claim the board with PUT /boards/{boardId}/coordinator first.`)
		return
	}
	s.writeNotesVersion(w, &console.Notes, person, write)
}

// notesWrite is a write of the notes as its body asks for it.
type notesWrite struct {
	text       string
	expectedAt *time.Time
	session    string
}

// readNotesWrite reads a write of the notes in the order of the controller:
// the writer, who has to be an agent, before the body is read at all; the
// text (no string, missing, control characters, invisible ones, the length);
// the expectation, which has to be named, null included; an empty text,
// which needs "allowEmpty", read only for an empty text; the session, read
// last. It has answered where it gives none.
func readNotesWrite(w http.ResponseWriter, r *http.Request, person *Person) (notesWrite, bool) {
	if kindOf(person) != "agent" {
		writeJSON(w, http.StatusForbidden, errorBody("coordinatorNotesNotAllowed", "Only the agent coordinating the board writes the coordination notes; its person reads them."))
		return notesWrite{}, false
	}
	fields, ok := readBody(w, r)
	if !ok {
		return notesWrite{}, false
	}
	body, ok := stringField(w, fields, "body")
	if !ok {
		return notesWrite{}, false
	}
	if body == nil {
		unprocessable(w, "coordinatorNotesMissing", `Writing the coordination notes needs the field "body".`)
		return notesWrite{}, false
	}
	text := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(*body)
	switch {
	case !utf8.ValidString(text) || strings.ContainsFunc(text, func(r rune) bool { return unicode.Is(unicode.Cc, r) && r != '\t' && r != '\n' }):
		unprocessable(w, "coordinatorNotesHasControlCharacters", "The coordination notes must not contain control characters other than line breaks and tabs.")
		return notesWrite{}, false
	case hasInvisibleCharacters(text):
		unprocessable(w, "coordinatorNotesHasInvisibleCharacters", "The coordination notes must not contain invisible format characters such as direction marks, tags or zero-width spaces; the zero-width joiner and non-joiner are fine.")
		return notesWrite{}, false
	case utf8.RuneCountInString(text) > maxNotesLength:
		unprocessable(w, "coordinatorNotesTooLong", fmt.Sprintf("The coordination notes are too long. Use at most %d characters.", maxNotesLength))
		return notesWrite{}, false
	}

	expected, named := fields["expectedUpdatedAt"]
	if !named {
		unprocessable(w, "coordinatorNotesExpectationMissing", `Writing the coordination notes needs "expectedUpdatedAt": the "updatedAt" of the notes as read, or null before the first version.`)
		return notesWrite{}, false
	}
	var expectedAt *time.Time
	if expected != nil {
		value, isString := expected.(string)
		if !isString {
			malformed(w, `The field "expectedUpdatedAt" has to be a string.`)
			return notesWrite{}, false
		}
		at, read := aPointInTime(value)
		if !read {
			malformed(w, `The field "expectedUpdatedAt" has to be a point in time as "updatedAt" gives it.`)
			return notesWrite{}, false
		}
		expectedAt = &at
	}
	if text == "" {
		allowed, isBool := fields["allowEmpty"].(bool)
		if fields["allowEmpty"] != nil && !isBool {
			malformed(w, `The field "allowEmpty" has to be true or false.`)
			return notesWrite{}, false
		}
		if !allowed {
			unprocessable(w, "coordinatorNotesEmpty", `Empty coordination notes are written only with "allowEmpty": true.`)
			return notesWrite{}, false
		}
	}
	session, ok := stringField(w, fields, "session")
	if !ok {
		return notesWrite{}, false
	}

	return notesWrite{text: text, expectedAt: expectedAt, session: deref(session)}, true
}

// writeNotesVersion writes the notes over the version expected: the text in
// force again writes nothing and is no conflict whatever was expected, a
// version newer than the one expected is.
func (s *Server) writeNotesVersion(w http.ResponseWriter, notes *[]*CoordinatorNotesVersion, person *Person, write notesWrite) {
	text, expectedAt := write.text, write.expectedAt
	newest := newestOf(*notes)
	inForce := ""
	if newest != nil {
		inForce = newest.Body
	}
	if inForce == text {
		writeJSON(w, http.StatusOK, s.coordinatorNotesResource(newest))
		return
	}
	if (newest == nil) != (expectedAt == nil) || newest != nil && !expectedAt.Equal(newest.WrittenAt) {
		refusal := errorBody("coordinatorNotesChanged", `The coordination notes were changed since they were read. Nothing was written; "notes" holds them as they stand.`)
		refusal["notes"] = s.coordinatorNotesResource(newest)
		writeJSON(w, http.StatusConflict, refusal)
		return
	}
	// Every version stands a second after the one before, so that each has
	// a time of its own for the expectation to tell apart.
	writtenAt := s.now
	if newest != nil && !writtenAt.After(newest.WrittenAt) {
		writtenAt = newest.WrittenAt.Add(time.Second)
	}
	version := &CoordinatorNotesVersion{Body: text, AuthorID: person.ID, Session: write.session, WrittenAt: writtenAt}
	*notes = append([]*CoordinatorNotesVersion{version}, *notes...)
	*notes = (*notes)[:min(len(*notes), CoordinatorNotesVersionsKept)]
	writeJSON(w, http.StatusOK, s.coordinatorNotesResource(version))
}

func newestNotesOf(console *Console) *CoordinatorNotesVersion {
	return newestOf(console.Notes)
}

func newestOf(notes []*CoordinatorNotesVersion) *CoordinatorNotesVersion {
	if len(notes) == 0 {
		return nil
	}
	return notes[0]
}

// coordinatorNotesResource is a version as the API answers it, or the empty
// notes before the first one.
func (s *Server) coordinatorNotesResource(version *CoordinatorNotesVersion) map[string]any {
	if version == nil {
		return map[string]any{"body": "", "updatedAt": nil, "updatedBy": nil, "session": nil}
	}
	summary := s.summaryOfNotes(version)
	summary["body"] = version.Body
	return summary
}

func (s *Server) summaryOfNotes(version *CoordinatorNotesVersion) map[string]any {
	author := s.People[version.AuthorID]
	return map[string]any{
		"updatedAt": timestamp(version.WrittenAt),
		"updatedBy": map[string]any{"id": author.ID, "name": author.Name, "kind": kindOf(author)},
		"session":   nullable(version.Session),
	}
}

// coordinatorNotesSummary is what a claim says about the notes of the
// claimant's console: who wrote them last, when and from which session,
// without the text. It is nil without a console and before the first version.
func (s *Server) coordinatorNotesSummary(board *Board, person *Person) any {
	console := board.Consoles[consoleOwnerOf(person)]
	if console == nil || len(console.Notes) == 0 {
		return nil
	}
	return s.summaryOfNotes(console.Notes[0])
}

// noteTheTakeover writes into the claimant's console that another session
// took the board over, as a status of the claimant: an agent's into the
// console of its person, under the session that claims, a human's into the
// console they own, as the owner's entry, which names no session and rings
// their agents as any entry of the owner does. Whoever has no console on the
// board, as a human no agent ever claimed for, leaves no line.
func (s *Server) noteTheTakeover(board *Board, claimant *Person, session, previous string) {
	if s.knowsNoCoordinatorNotes() {
		return
	}
	console := board.Consoles[consoleOwnerOf(claimant)]
	if console == nil {
		return
	}
	console.LastSeq++
	entry := &ConsoleEntry{
		Seq: console.LastSeq, Kind: "status", AuthorID: claimant.ID,
		Text: "Session " + session + " takes over from " + previous + ".", ClientEntryID: newID(), CreatedAt: s.now, RefBoardID: board.ID,
	}
	if kindOf(claimant) == "agent" {
		entry.Session = session
	}
	console.Entries = append(console.Entries, entry)
	coordinator := s.coordinatorWritingFor(board, claimant)
	if coordinator != nil {
		s.addToTheCoordinator(coordinator, entry)
	}
	s.tellOfAConsoleEntry(board, claimant, entry, coordinator)
}
