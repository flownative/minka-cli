package cli

import (
	"fmt"
	"io"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/spf13/cobra"
)

// coordinatorsHelp says what a coordinator is and what it keeps.
const coordinatorsHelp = `A coordinator is an agent of a person under the name of the session it claims
boards with, such as "planning": the claim of a board makes it, and every
board its agent claims under the same name hangs on it. It keeps one console
and one set of coordination notes across all the boards it holds, so that a
person talks to one session in one place. The person reads all of their
coordinators, an agent the ones it is; nobody else learns of them.

A coordinator is named by its ID or by its name; a name that two agents of
the person carry is refused, the ID tells them apart. The console and notes
of each board ("minka boards console", "minka boards coordinator notes") go
on working beside it.`

func (a *app) newCoordinatorsCmd() *cobra.Command {
	console := group("console", "Read, write and mark read the console of a coordinator",
		a.newConsoleShowCmd(true),
		a.newConsoleWriteCmd(true),
		a.newConsoleMarkReadCmd(true),
	)
	console.Long = coordinatorsHelp
	notes := group("notes", "Read and write the coordination notes of a coordinator, and read their versions",
		a.newCoordinatorNotesShowCmd(true),
		a.newCoordinatorNotesSetCmd(true),
		a.newCoordinatorNotesHistoryCmd(true),
		a.newCoordinatorNotesSectionCmd(true),
	)
	notes.Long = coordinatorNotesHelp
	cmd := group("coordinators", "List your coordinators, and read and write their console and notes",
		a.newCoordinatorsListCmd(),
		console,
		notes,
	)
	cmd.Long = coordinatorsHelp
	return cmd
}

func (a *app) newCoordinatorsListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List your coordinators with the boards they hold",
		Long: `Lists the coordinators of the signed-in account, the one written to last
first: for a human all of theirs, for an agent the ones it is. data is
Minka's answer unchanged: coordinators, each with id, name, agent (id, name,
retired), boards (the ones it holds now, each with type, id, title, areaId
and area, all but type null for a board you no longer see), lastSeq,
ownerReadSeq and agentReadSeq.

The text view names each coordinator with its agent, its boards as "Area /
Title" and how many entries of its console your side has not read.

` + coordinatorsHelp,
		Example: `  minka coordinators list --json`,
		Args:    requireArgs(),
		RunE: func(_ *cobra.Command, _ []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			read, err := s.client.Coordinators(a.ctx)
			if err != nil {
				return coordinatorsRefusal(s, err)
			}
			side, err := a.consoleSide(s)
			if err != nil {
				return err
			}
			coordinators := read.Value.Coordinators
			summary := plural(len(coordinators), "coordinator", "coordinators")
			if len(coordinators) == 0 {
				summary = "No coordinators yet"
			}
			listed := success{data: read.Raw, summary: summary, text: func(w io.Writer) {
				if len(coordinators) == 0 {
					fmt.Fprintln(w, "No coordinators yet: an agent's claim of a board under a session name makes one.")
				}
				for i, coordinator := range coordinators {
					if i > 0 {
						fmt.Fprintln(w)
					}
					renderSessionCoordinator(w, coordinator, side)
				}
			}}
			for _, coordinator := range coordinators {
				if coordinator.LastSeq > markOf(coordinator.ConsoleMarks, side) {
					listed.breadcrumbs = append(listed.breadcrumbs, Breadcrumb{Action: "console", Cmd: coordinatorPlace(coordinator.ID).console("show") + " --unread --json", Description: "Read what your side has not read in the console of " + oneLine(coordinator.Name)})
				}
			}
			return a.ok(listed)
		},
	}
}

func renderSessionCoordinator(w io.Writer, coordinator api.SessionCoordinator, side string) {
	agent := oneLine(coordinator.Agent.Name)
	if coordinator.Agent.Retired {
		agent += ", retired"
	}
	header, _ := visibleInATerminal(fmt.Sprintf("%s (%s), agent %s", oneLine(coordinator.Name), coordinator.ID, agent))
	fmt.Fprintln(w, header)
	boards, _ := visibleInATerminal(heldBoardsLine(coordinator))
	fmt.Fprintf(w, "  Boards:  %s\n", boards)
	fmt.Fprintf(w, "  Console: last entry %d, %s for you\n", coordinator.LastSeq, plural(coordinator.LastSeq-markOf(coordinator.ConsoleMarks, side), "unread entry", "unread entries"))
}

// placeOf is the console a command names: a board's, or a coordinator's by
// its ID or name.
func (a *app) placeOf(s *session, given string, atCoordinator bool) (consolePlace, error) {
	if atCoordinator {
		return a.resolveCoordinator(s, given)
	}
	return boardPlace(given), nil
}

// markTheCoordinatorsAlong moves the side's mark of each of the caller's
// coordinators that holds the board over the entries their boards' marks
// have covered: an entry stands in a board's console and in its
// coordinator's, under a number of each. It gives up quietly where Minka
// knows no coordinators.
func (a *app) markTheCoordinatorsAlong(s *session, board, side string) []string {
	read, err := s.client.Coordinators(a.ctx)
	if err != nil {
		return nil
	}
	var notices []string
	for _, coordinator := range read.Value.Coordinators {
		mark := markOf(coordinator.ConsoleMarks, side)
		if !coordinator.HoldsBoard(board) || mark >= coordinator.LastSeq {
			continue
		}
		upTo, err := a.readOnTheBoards(s, coordinator.ID, mark, side)
		if err == nil && upTo > mark {
			_, err = s.client.MarkConsoleRead(a.ctx, api.CoordinatorConsole(coordinator.ID), upTo)
		}
		name := oneLine(coordinator.Name)
		switch {
		case err != nil:
			notices = append(notices, fmt.Sprintf("the console of the coordinator %q could not be marked along: %s; mark it with %s --up-to <seq>", name, s.fail(err).Message, coordinatorPlace(coordinator.ID).console("mark-read")))
		case upTo > mark:
			notices = append(notices, fmt.Sprintf("marked the console of the coordinator %q read up to %d along with it", name, upTo))
		}
	}
	return notices
}

// readOnTheBoards is how far the coordinator's entries above its mark are
// read in the consoles of the boards they refer to. It stops at an entry
// that refers to no board, which no board's mark can tell read.
func (a *app) readOnTheBoards(s *session, coordinatorID string, mark int, side string) (int, error) {
	most := api.MostConsoleEntriesOnAPage
	unread, err := s.client.Console(a.ctx, api.CoordinatorConsole(coordinatorID), api.ConsoleQuery{After: &mark, Limit: &most})
	if err != nil {
		return mark, err
	}
	readOn := map[string]map[string]bool{}
	upTo := mark
	for _, entry := range unread.Value.Entries {
		if entry.Ref == nil || entry.Ref.ID == nil {
			break
		}
		board := *entry.Ref.ID
		if readOn[board] == nil {
			page, err := s.client.Console(a.ctx, api.BoardConsole(board), api.ConsoleQuery{Limit: &most})
			if err != nil {
				return upTo, err
			}
			readOn[board] = map[string]bool{}
			for _, read := range page.Value.Entries {
				if read.Seq <= markOf(page.Value.ConsoleMarks, side) {
					readOn[board][sameEntry(read)] = true
				}
			}
		}
		if !readOn[board][sameEntry(entry)] {
			break
		}
		upTo = entry.Seq
	}
	return upTo, nil
}

// sameEntry tells an entry apart under either of its numbers.
func sameEntry(entry api.ConsoleEntry) string {
	return entry.CreatedAt + "\x00" + entry.Author.ID + "\x00" + entry.Kind + "\x00" + entry.Text
}
