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
