package api

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
)

// The occasions of the coordinator console in the bell; the subject of both
// is the board. A message is the owner's entry, told to each of their agents
// that holds the board; a wait is an agent's entry of the kind waiting, told
// to the owner.
const (
	OccasionConsoleMessage = "console.message"
	OccasionConsoleWaiting = "console.waiting"
)

// ConsoleEntryKinds are the kinds an entry of a console takes.
var ConsoleEntryKinds = []string{"free", "status", "observation", "question", "waiting", "urgent"}

// ConsoleEntry is one entry of a coordinator console: the line between a
// person and their agents that coordinate a board.
type ConsoleEntry struct {
	Seq    int    `json:"seq"`
	Kind   string `json:"kind"`
	Author struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		Kind string `json:"kind"` // human for the owner, agent for one of theirs
	} `json:"author"`
	Session   *string `json:"session"` // the session of the agent's entry on the board when it wrote; nil for the owner
	Text      string  `json:"text"`    // light Markdown as written
	HTML      string  `json:"html"`
	CreatedAt string  `json:"createdAt"`
}

// ConsoleMarks say where a console stands: the highest number handed out, how
// far the owner has read and how far their agents have, who share one mark.
type ConsoleMarks struct {
	LastSeq      int `json:"lastSeq"`
	OwnerReadSeq int `json:"ownerReadSeq"`
	AgentReadSeq int `json:"agentReadSeq"`
}

// ConsolePage is a page of a console, the oldest entry first. HasEarlier says
// that entries stand below the first one of the page.
type ConsolePage struct {
	Entries []ConsoleEntry `json:"entries"`
	ConsoleMarks
	HasEarlier bool `json:"hasEarlier"`
}

// ConsoleQuery narrows a page of a console. Without After the page holds the
// last entries below Before, or below the end; with After the first ones
// above it.
type ConsoleQuery struct {
	After  *int
	Before *int
	Limit  *int
}

func consolePath(boardID string) string {
	return "/boards/" + url.PathEscape(boardID) + "/console"
}

// Console reads a page of the console the person of the token has on a
// board: a human their own, an agent its principal's. Reading marks nothing
// read.
func (c *Client) Console(ctx context.Context, boardID string, query ConsoleQuery) (Result[ConsolePage], error) {
	values := url.Values{}
	for name, value := range map[string]*int{"after": query.After, "before": query.Before, "limit": query.Limit} {
		if value != nil {
			values.Set(name, strconv.Itoa(*value))
		}
	}
	path := consolePath(boardID)
	if len(values) > 0 {
		path += "?" + values.Encode()
	}
	return request[ConsolePage](ctx, c, http.MethodGet, path, nil)
}

// WriteConsoleEntry writes an entry into the console. Without a kind Minka
// takes it as free. Sending the same client entry ID again answers with
// status 200 and the entry written before.
func (c *Client) WriteConsoleEntry(ctx context.Context, boardID, text, kind, clientEntryID string) (Result[ConsoleEntry], error) {
	fields := map[string]string{"text": text}
	if kind != "" {
		fields["kind"] = kind
	}
	if clientEntryID != "" {
		fields["clientEntryId"] = clientEntryID
	}
	return request[ConsoleEntry](ctx, c, http.MethodPost, consolePath(boardID), fields)
}

// MarkConsoleRead moves the mark of the caller's side, the owner's or their
// agents', up to a number. The mark moves neither back nor past the last
// entry, and the answer says where the marks stand.
func (c *Client) MarkConsoleRead(ctx context.Context, boardID string, upTo int) (Result[ConsoleMarks], error) {
	return request[ConsoleMarks](ctx, c, http.MethodPut, consolePath(boardID)+"/read", map[string]int{"upTo": upTo})
}

// CoordinatorNotes are the coordination notes of a person's console on a
// board: where the coordinator stands, rewritten whole by the session that
// holds the board. Before the first version the body is empty and nothing
// else is named.
type CoordinatorNotes struct {
	Body      string       `json:"body"` // light Markdown as written, line breaks as "\n"
	UpdatedAt *string      `json:"updatedAt"`
	UpdatedBy *NotesWriter `json:"updatedBy"`
	Session   *string      `json:"session"` // the session that wrote the version, as the writer sent it
}

// NotesWriter is who wrote a version of the coordination notes.
type NotesWriter struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// CoordinatorNotesSummary is what a claim says about the notes: who wrote
// them last, when and from which session, without the text.
type CoordinatorNotesSummary struct {
	UpdatedAt string       `json:"updatedAt"`
	UpdatedBy *NotesWriter `json:"updatedBy"`
	Session   *string      `json:"session"`
}

// CoordinatorNotesHistory are the versions of the notes Minka keeps, the
// newest first.
type CoordinatorNotesHistory struct {
	Versions []CoordinatorNotes `json:"versions"`
}

// CoordinatorNotesWrite is a write of the notes. Minka takes it only from the
// session that holds the board, and only over the version ExpectedUpdatedAt
// names, nil standing for no version yet. Empty notes are written only where
// AllowEmpty says so.
type CoordinatorNotesWrite struct {
	Body              string
	ExpectedUpdatedAt *string
	Session           string
	AllowEmpty        bool
}

func coordinatorNotesPath(boardID string) string {
	return "/boards/" + url.PathEscape(boardID) + "/coordinator/notes"
}

// CoordinatorNotes reads the notes of the console the person of the token has
// on a board. Whoever reads the console reads them.
func (c *Client) CoordinatorNotes(ctx context.Context, boardID string) (Result[CoordinatorNotes], error) {
	return request[CoordinatorNotes](ctx, c, http.MethodGet, coordinatorNotesPath(boardID), nil)
}

// CoordinatorNotesHistory reads the versions of the notes that are kept.
func (c *Client) CoordinatorNotesHistory(ctx context.Context, boardID string) (Result[CoordinatorNotesHistory], error) {
	return request[CoordinatorNotesHistory](ctx, c, http.MethodGet, coordinatorNotesPath(boardID)+"/history", nil)
}

// WriteCoordinatorNotes replaces the notes whole. The expectation always goes
// out, as null where there is none: Minka refuses a write that leaves it out.
// A version newer than the expected one answers 409 with the notes as they
// stand under "notes".
func (c *Client) WriteCoordinatorNotes(ctx context.Context, boardID string, write CoordinatorNotesWrite) (Result[CoordinatorNotes], error) {
	fields := map[string]any{"body": write.Body, "expectedUpdatedAt": write.ExpectedUpdatedAt, "session": write.Session}
	if write.AllowEmpty {
		fields["allowEmpty"] = true
	}
	return request[CoordinatorNotes](ctx, c, http.MethodPut, coordinatorNotesPath(boardID), fields)
}
