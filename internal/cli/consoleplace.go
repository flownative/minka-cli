package cli

import (
	"errors"
	"fmt"
	"strings"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/flownative/minka-cli/internal/shellword"
)

// consolePlace is a console with its coordination notes as a command
// addresses it: through a board, or at a coordinator. It names the address
// in the API and the commands that go on from there.
type consolePlace struct {
	id          string // the board's or the coordinator's ID
	at          api.ConsoleAt
	coordinator bool
}

func boardPlace(board string) consolePlace {
	return consolePlace{id: board, at: api.BoardConsole(board)}
}

func coordinatorPlace(id string) consolePlace {
	return consolePlace{id: id, at: api.CoordinatorConsole(id), coordinator: true}
}

// console is the command line of a console command at the place.
func (p consolePlace) console(verb string) string {
	if p.coordinator {
		return "minka coordinators console " + verb + " " + p.id
	}
	return "minka boards console " + verb + " " + p.id
}

// notes is the command line of a notes command at the place.
func (p consolePlace) notes(verb string) string {
	if p.coordinator {
		return "minka coordinators notes " + verb + " " + p.id
	}
	return "minka boards coordinator notes " + verb + " " + p.id
}

// of names what the console belongs to, for a summary.
func (p consolePlace) of() string {
	if p.coordinator {
		return "the coordinator"
	}
	return "the board"
}

// resolveCoordinator takes a coordinator by its ID or by its name among the
// coordinators of the person of the token. A name two of them carry, the
// sessions of two agents, has to be told apart by the ID.
func (a *app) resolveCoordinator(s *session, given string) (consolePlace, error) {
	if id, ok := asID(given); ok {
		return coordinatorPlace(id), nil
	}
	read, err := s.client.Coordinators(a.ctx)
	if err != nil {
		return consolePlace{}, coordinatorsRefusal(s, err)
	}
	var found []api.SessionCoordinator
	for _, coordinator := range read.Value.Coordinators {
		if coordinator.Name == given {
			found = append(found, coordinator)
		}
	}
	switch len(found) {
	case 0:
		return consolePlace{}, &Error{Code: CodeNotFound, Message: fmt.Sprintf("you have no coordinator named %q", given), Hint: "minka coordinators list names yours; an agent's claim of a board under a session name makes the coordinator of that name."}
	case 1:
		return coordinatorPlace(found[0].ID), nil
	}
	var ids []string
	for _, coordinator := range found {
		ids = append(ids, coordinator.ID+" ("+oneLine(coordinator.Agent.Name)+")")
	}
	return consolePlace{}, &Error{Code: CodeAmbiguous, Message: fmt.Sprintf("%d coordinators are named %q, nothing was sent", len(found), given), Hint: "Name one by its ID: " + strings.Join(ids, ", ") + "."}
}

// coordinatorsRefusal classifies a failed request on a coordinator. A host
// whose Minka knows no coordinators answers a page without Minka's body.
func coordinatorsRefusal(s *session, err error) *Error {
	e := s.fail(err)
	var apiErr *api.Error
	if e.Code == CodeNotFound && errors.As(err, &apiErr) && apiErr.Body == nil {
		e.Message = s.host + " does not know coordinators yet"
		e.Hint = "Its Minka is older than this minka expects. Until it is updated, use the console and the notes of each board: minka boards console, minka boards coordinator notes."
		return e
	}
	switch e.APICode {
	case apiCodeConsoleNotAllowed:
		e.Hint = "Only a person and the agents that act for them have coordinators; a bot or a feed has none."
	case "coordinatorHoldsNoBoard":
		e.Hint = "Nothing was written. A coordinator is written to only while it holds a board: its agent claims one with minka boards coordinator claim <boardId> --session <name>."
	case "consoleRefNotHeld":
		e.Hint = "Nothing was written. --board names a board the coordinator holds now; minka coordinators list names them."
	case "consoleRefNotAnIdentifier":
		e.Hint = "Nothing was written. --board takes the ID of a board."
	default:
		if e.Code == CodeNotFound {
			e.Hint = "There is no such coordinator of yours: an owner reads their coordinators, an agent the ones it is. minka coordinators list names them."
		}
	}
	return e
}

// heldBoardsLine names the boards a coordinator holds, on one line.
func heldBoardsLine(coordinator api.SessionCoordinator) string {
	if len(coordinator.Boards) == 0 {
		return "no board"
	}
	var names []string
	for _, board := range coordinator.Boards {
		name := heldBoardName(board)
		if board.ID != nil {
			name += " (" + shellword.Quote(*board.ID) + ")"
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}
