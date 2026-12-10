package api

import (
	"context"
	"net/http"
	"net/url"
)

// ConsoleAt is where a console and its notes are addressed: through a board,
// the console of the person of the token there, or at a coordinator, which
// holds one stream across all the boards it holds.
type ConsoleAt struct {
	console string
	notes   string
}

// BoardConsole addresses the console of the person of the token on a board.
func BoardConsole(boardID string) ConsoleAt {
	board := "/boards/" + url.PathEscape(boardID)
	return ConsoleAt{console: board + "/console", notes: board + "/coordinator/notes"}
}

// CoordinatorConsole addresses the console of a coordinator.
func CoordinatorConsole(coordinatorID string) ConsoleAt {
	coordinator := "/coordinators/" + url.PathEscape(coordinatorID)
	return ConsoleAt{console: coordinator + "/console", notes: coordinator + "/notes"}
}

// ConsoleRef is a board as a coordinator names it: one it holds, or the one
// an entry refers to. Where the reader no longer sees the board, all but the
// type are nil.
type ConsoleRef struct {
	Type   string         `json:"type"`
	ID     *string        `json:"id"`
	Title  *string        `json:"title"`
	AreaID *string        `json:"areaId"`
	Area   *AreaReference `json:"area"`
}

// SessionCoordinator is a coordinator: an agent of a person under the name of
// its session, with the boards it holds now and the marks of its console.
type SessionCoordinator struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Agent struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Retired bool   `json:"retired"`
	} `json:"agent"`
	Boards []ConsoleRef `json:"boards"`
	ConsoleMarks
}

// HoldsBoard says whether the coordinator holds the board now.
func (c SessionCoordinator) HoldsBoard(boardID string) bool {
	for _, board := range c.Boards {
		if board.ID != nil && *board.ID == boardID {
			return true
		}
	}
	return false
}

// Coordinators is the answer of GET /coordinators.
type Coordinators struct {
	Coordinators []SessionCoordinator `json:"coordinators"`
}

// Coordinators reads the coordinators of the person of the token, the one
// written to last first: a human's all, an agent the ones it is.
func (c *Client) Coordinators(ctx context.Context) (Result[Coordinators], error) {
	return request[Coordinators](ctx, c, http.MethodGet, "/coordinators", nil)
}
