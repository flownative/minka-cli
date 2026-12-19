package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/spf13/cobra"
)

const columnHelp = `A column is given by its ID, by its type (triage, not_now, done) or by its
title, such as "Doing".`

const descriptionHelp = `The description is Markdown by default and is sent as HTML. Minka keeps
headings, bold, italic, strikethrough, inline code, links, lists, quotes, code
blocks with their language, tables and horizontal rules. Images become links
and links Minka does not keep become plain text, each with a warning.
Use --description - to read it from stdin.`

func (a *app) newCardsCmd() *cobra.Command {
	return group("cards", "Show, create, edit, move, assign, complete and delete cards, their steps and their notes",
		a.newCardsMineCmd(),
		a.newCardsNextCmd(),
		a.newCardsShowCmd(),
		a.newCardsCreateCmd(),
		a.newCardsEditCmd(),
		a.newCardsMoveCmd(),
		a.newCardsAssignCmd(),
		a.newCardsUnassignCmd(),
		a.newCardsSubscribeCmd(),
		a.newCardsUnsubscribeCmd(),
		a.newItemLabelCmd(a.cardLabelsTarget(), "cardId", true),
		a.newItemLabelCmd(a.cardLabelsTarget(), "cardId", false),
		a.newCardsDoneCmd(),
		a.newCardsArchiveCmd(),
		a.newCardsUnarchiveCmd(),
		a.newCardsDeleteCmd(),
		a.newCardsRestoreCmd(),
		a.newCardsNotesCmd(),
		a.newCardsStepsCmd(),
	)
}

// apiCodeCardArchived is what Minka answers a write on a card that lies in the
// archive of its board, putting it away a second time included.
const apiCodeCardArchived = "cardArchived"

// apiCodeCardNotArchived is what Minka answers an attempt to bring a card back
// that stands on its board.
const apiCodeCardNotArchived = "cardNotArchived"

// cardInTheTrashHint says where a card that answers like one that never existed
// may have gone. A card in the trash is 404 here, unlike a post, which is
// refused with a code of its own: the two are not told apart by the same word.
const cardInTheTrashHint = "It does not exist, it is in the trash, or it belongs to an area you are not a member of. A card in the trash comes back with: minka cards restore <cardId> — the trash is not the archive."

func (a *app) newCardsArchiveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "archive <cardId>",
		Short: "Put a card away into the archive of its board",
		Long: `Takes a card off its board into the archive of the board, as putting it away on
the web does, and answers with the card, which now says archived: true.

The card stays where it was in one sense only — it goes on naming the column it
was taken from. It stands in no column, it is in no list of this CLI, and every
write on it is refused with 9 (validation) and meta.apiCode cardArchived until
it comes back. "cards show" reads it, "boards archive <boardId>" lists it, and
"cards unarchive" brings it back.

A card that lies in the archive already exits 9 with cardArchived. A card in
the trash exits 2 (not_found): the trash is not the archive.

The board leaves a card of an archive out of the set an agent says it is working
on, so a card a session on this machine has in hand drops out of that list with
the next signal of that session.`,
		Args: requireArgs("cardId"),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			if err := s.resolveCard(a.ctx, &args[0]); err != nil {
				return err
			}
			card, err := s.client.ArchiveCard(a.ctx, args[0])
			if err != nil {
				return cardArchiveRefusal(s, err)
			}

			summary := fmt.Sprintf("Put card %s into the archive of %s", card.Value.Title, card.Value.Board.Title)
			return a.ok(success{
				data:        card.Raw,
				summary:     summary,
				breadcrumbs: cardBreadcrumbs(card.Value.ID),
				text: func(w io.Writer) {
					fmt.Fprintf(w, "%s, out of %s.\n%s\n", summary, card.Value.Column.Title, cardAddress(card.Value))
				},
			})
		},
	}
}

func (a *app) newCardsUnarchiveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "unarchive <cardId>",
		Short: "Bring a card back out of the archive of its board",
		Long: `Brings a card back out of the archive of its board onto the board, and answers
with the card, which says where it landed.

It goes to the top of the column it was taken from. Where that column is gone
from the board, it lands in the first working column, and in Inbox on a board
that has none. The answer names the column either way.

A card comes back off hold, whatever it was when it was put away. Nobody asks
for that and the answer does not say it, so this command does.

A card that stands on its board exits 9 (validation) with meta.apiCode
cardNotArchived. A card in the trash exits 2 (not_found) and comes back with
"cards restore" instead.`,
		Args: requireArgs("cardId"),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			if err := s.resolveCard(a.ctx, &args[0]); err != nil {
				return err
			}
			card, err := s.client.UnarchiveCard(a.ctx, args[0])
			if err != nil {
				return cardArchiveRefusal(s, err)
			}

			summary := fmt.Sprintf("Brought card %s out of the archive to %s", card.Value.Title, card.Value.Column.Title)
			return a.ok(success{
				data:        card.Raw,
				summary:     summary,
				notices:     []string{"a card out of the archive comes back off hold, whatever it was when it was put away"},
				breadcrumbs: cardBreadcrumbs(card.Value.ID),
				text: func(w io.Writer) {
					fmt.Fprintf(w, "%s.\n%s\n", summary, cardAddress(card.Value))
				},
			})
		},
	}
}

// cardArchiveRefusal classifies a failed write on the archive of a board. Both
// codes name a state the card is in, and the hint says what to do about it; an
// address that has nothing names the trash, which is where a card that reads
// like one that never existed has most likely gone.
func cardArchiveRefusal(s *session, err error) *Error {
	e := s.fail(err)
	switch {
	case e.APICode == apiCodeCardArchived:
		e.Hint = "The card lies in the archive of its board already. Bring it back with: minka cards unarchive <cardId>"
	case e.APICode == apiCodeCardNotArchived:
		e.Hint = "The card stands on its board. Put it away with: minka cards archive <cardId>"
	case e.Code == CodeNotFound:
		e.Hint = cardInTheTrashHint
	}
	return e
}

func (a *app) newCardsMineCmd() *cobra.Command {
	var boardID, column string
	cmd := &cobra.Command{
		Use:   "mine [--board <boardId>] [--column <columnId|title>]",
		Short: "List the cards you are responsible for, across all areas",
		Long: `Lists the cards the account of the token is assigned to, in every area it is
a member of. Cards in Done, cards completed in another column, cards in the
trash, cards in the archive of their board and cards of an area that was
left are not among them. A card that is missing here is therefore not
necessarily done: it may have been archived.

--board keeps the cards of one board, --column those of one column; each
works alone, and an ID that matches nothing lists no card. Minka narrows the
list, and the answer is narrowed here once more, so that a Minka that ignores
the filters never hands over a card from elsewhere; where a card does not say
where it stands, the filters are refused with exit 7 instead. --column takes the
column's ID, or, together with --board, its type or title, such as
"Als nächstes", looked up on that board first.

The order is the one the web page has: areas by name, and inside an area
the cards by due date, the overdue ones first and those without a date last.
Every card names the area and the board it hangs on.`,
		Example: `  minka cards mine --json
  minka cards mine --board 0199... --column "Als nächstes" --json`,
		Args: requireArgs(),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if cmd.Flags().Changed("board") {
				if err := requireID(cmd, "--board", &boardID); err != nil {
					return err
				}
			}
			columnID, byName := "", false
			if cmd.Flags().Changed("column") {
				if id, ok := asID(column); ok {
					columnID = id
				} else if strings.TrimSpace(column) == "" {
					return usageErrorf(cmd, "--column needs a column: its ID, or its type or title with --board")
				} else if boardID == "" {
					return usageErrorf(cmd, "--column %q is not an ID; a column named by its type or title needs --board, the board it is looked up on", column)
				} else {
					byName = true
				}
			}

			s, err := a.session()
			if err != nil {
				return err
			}
			if byName {
				board, err := s.client.Board(a.ctx, boardID)
				if err != nil {
					return s.fail(err)
				}
				target, err := resolveColumn(board.Value, column)
				if err != nil {
					return err
				}
				columnID = target.ID
			}
			cards, err := s.client.MyCards(a.ctx, boardID, columnID)
			if err != nil {
				return s.fail(err)
			}
			if boardID != "" || columnID != "" {
				if cards.Raw, cards.Value, err = onlyCardsAt(cards.Raw, boardID, columnID); err != nil {
					return err
				}
			}

			return a.ok(success{
				data:    cards.Raw,
				summary: plural(len(cards.Value), "card", "cards"),
				breadcrumbs: []Breadcrumb{
					{Action: "show", Cmd: "minka cards show <cardId>", Description: "Read a card with its description and comments"},
					{Action: "done", Cmd: "minka cards done <cardId>", Description: "Move a card to Done"},
				},
				text: func(w io.Writer) {
					renderMyCards(w, cards.Value, time.Now().Format(dayFormat))
				},
			})
		},
	}
	cmd.Flags().StringVar(&boardID, "board", "", "Only the cards of this board")
	cmd.Flags().StringVar(&column, "column", "", "Only the cards of this column: its ID, or its type or title with --board")
	return cmd
}

// apiCodeBoardHasNoReadyColumn is what Minka answers for the next card on a
// board without a column with the role ready.
const apiCodeBoardHasNoReadyColumn = "boardHasNoReadyColumn"

// nextCardUnknownHint is for a Minka that does not name the next card itself.
// The CLI does not work the order out in its place, so that no two versions
// of the rule can disagree on which card is next.
const nextCardUnknownHint = "Its Minka is older than this minka expects and does not name the card to take up next yet. Until it is updated, read the board with minka boards show <boardId> and your cards on it with minka cards mine --board <boardId>."

func (a *app) newCardsNextCmd() *cobra.Command {
	var boardID string
	cmd := &cobra.Command{
		Use:   "next --board <boardId>",
		Short: "Show the next card released to you on a board",
		Long: `Shows the card to take up next on a board, as Minka names it: of the columns
with the role ready, read from left to right, the first card that is assigned
to the account of the token, not on hold and not completed. Each column is read
from the bottom: the bottom card is usually the one that has waited longest.
Whoever wants a card taken up sooner moves it down.

data is the card as "minka cards mine" lists it, or null where nothing is
released to you; that is no failure and exits 0, with a notice where the board
has no column with the role ready at all. A Minka too old to name the next
card is exit 2 (not_found), and the message says so: the CLI does not work the
order out in its place.

Taking the card up is still yours to do: read it with "minka cards show" and
move it to a column with the role in_progress.`,
		Example: `  minka cards next --board 0199... --json`,
		Args:    requireArgs(),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireID(cmd, "--board", &boardID); err != nil {
				return err
			}
			s, err := a.session()
			if err != nil {
				return err
			}
			next, err := s.client.NextCard(a.ctx, boardID)
			var notices []string
			if err != nil {
				e := s.fail(err)
				var apiErr *api.Error
				switch {
				case e.Code == CodeNotFound && errors.As(err, &apiErr) && apiErr.Body == nil:
					e.Message = s.host + " does not name the next card on a board"
					e.Hint = nextCardUnknownHint
					return e
				case e.APICode != apiCodeBoardHasNoReadyColumn:
					return e
				}
				notices = append(notices, "the board has no column with the role ready, so nothing on it counts as released; minka columns edit --role ready gives one that role")
			}

			if card := next.Value; card != nil {
				summary := "Next for you: " + shortIDBefore(card.ShortID) + card.Title + " in " + card.Column.Title
				return a.ok(success{
					data:    next.Raw,
					summary: summary,
					breadcrumbs: []Breadcrumb{
						{Action: "show", Cmd: "minka cards show " + card.ID, Description: "Read the card before taking it up"},
					},
					text: func(w io.Writer) { fmt.Fprintf(w, "%s.\nCard: %s\n%s\n", summary, card.ID, card.AppURL) },
				})
			}

			summary := "Nothing on board " + boardID + " is released for you"
			return a.ok(success{
				data:    json.RawMessage("null"),
				summary: summary,
				notices: notices,
				breadcrumbs: []Breadcrumb{
					{Action: "wait", Cmd: "minka notifications wait --board " + boardID + " --json", Description: "Wait until something arrives for you"},
				},
				text: func(w io.Writer) { fmt.Fprintf(w, "%s.\n", summary) },
			})
		},
	}
	cmd.Flags().StringVar(&boardID, "board", "", "ID of the board (required)")
	return cmd
}

// onlyCardsAt keeps the cards of a board and a column, each where given, every
// card as Minka sent it. Minka narrows the list itself, but one that predates
// the filters ignores them and sends every card, and an agent would take a card
// that nobody released to it. A card that does not say where it stands cannot
// be told apart, so the list is refused rather than handed over unfiltered.
func onlyCardsAt(raw json.RawMessage, boardID, columnID string) (json.RawMessage, []api.Card, error) {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, nil, &Error{Code: CodeAPI, Message: "Minka's list of your cards is no list: " + err.Error()}
	}
	kept, cards := []json.RawMessage{}, []api.Card{}
	for _, item := range items {
		var place struct {
			ID      string  `json:"id"`
			BoardID *string `json:"boardId"`
			Column  *struct {
				ID *string `json:"id"`
			} `json:"column"`
		}
		var card api.Card
		if json.Unmarshal(item, &place) != nil || json.Unmarshal(item, &card) != nil {
			return nil, nil, &Error{Code: CodeAPI, Message: "Minka's list of your cards holds something that is no card"}
		}
		if (boardID != "" && place.BoardID == nil) || (columnID != "" && (place.Column == nil || place.Column.ID == nil)) {
			return nil, nil, &Error{
				Code:    CodeAPI,
				Message: fmt.Sprintf("Minka does not say on which board and in which column card %s stands, so --board and --column cannot be held to", place.ID),
				Hint:    "This Minka is older than the filters of minka cards mine. List all your cards without --board and --column, and take a card only after reading where it stands with minka cards show.",
			}
		}
		if (boardID == "" || strings.EqualFold(*place.BoardID, boardID)) && (columnID == "" || strings.EqualFold(*place.Column.ID, columnID)) {
			kept = append(kept, item)
			cards = append(cards, card)
		}
	}
	narrowed, err := json.Marshal(kept)
	if err != nil {
		return nil, nil, err
	}
	return narrowed, cards, nil
}

func (a *app) newCardsRestoreCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "restore <cardId>",
		Short: "Take a card out of the trash",
		Long: `Takes a card out of the trash and puts it back on top of the column it hung in.
A card that was in the archive of its board before it went into the trash comes
back onto the board, not into the archive.

Only a card that is in the trash can be restored. A card that was never there,
a card restored already and a card whose board or area is itself in the
trash all answer with 2 (not_found), and so does a second restore.

A card in the trash goes by no short identifier, so give its ID, which
"minka trash list <areaId>" shows.`,
		Args: requireArgs("cardId"),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			if err := s.resolveCard(a.ctx, &args[0]); err != nil {
				return err
			}
			card, err := s.client.RestoreCard(a.ctx, args[0])
			if err != nil {
				e := s.fail(err)
				if e.Code == CodeNotFound {
					e.Hint = "The card is not in the trash, or its board or area is. A card can only be restored once."
				}
				return e
			}

			summary := fmt.Sprintf("Restored card %s to %s", card.Value.Title, card.Value.Column.Title)
			return a.ok(success{
				data:        card.Raw,
				summary:     summary,
				breadcrumbs: cardBreadcrumbs(card.Value.ID),
				text: func(w io.Writer) {
					fmt.Fprintf(w, "%s.\n%s\n", summary, cardAddress(card.Value))
				},
			})
		},
	}
}

func (a *app) newCardsShowCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "show <cardId>",
		Short: "Show a card with its description and comments",
		Long: `Shows a card with its column, description and comments. In text output the
description is converted to Markdown, which cards edit --description turns back
into the same HTML; in JSON it is the HTML the server stores.

A card in the archive of its board is shown as well, and says so: it stands in
no column, and the one it names is the column it was taken from. Reading it
works, writing on it is refused.

The comments shown count as read on this machine, for comments unread and for
comments create.`,
		Args: requireArgs("cardId"),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			if err := s.resolveCard(a.ctx, &args[0]); err != nil {
				return err
			}
			card, err := s.client.Card(a.ctx, args[0])
			if err != nil {
				return s.fail(err)
			}

			return a.ok(success{
				data:        card.Raw,
				summary:     cardSummary(card.Value),
				notices:     a.rememberShown(s, card.Value),
				breadcrumbs: commentBreadcrumbs(card.Value),
				text:        func(w io.Writer) { renderCard(w, card.Value) },
			})
		},
	}
}

func (a *app) newCardsCreateCmd() *cobra.Command {
	var boardID, column, title, description, descriptionFormat, due, number string
	var assignees, labels []string

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a card on a board",
		Long: "Creates a card in Inbox, or in the column given with --column.\n" +
			"Not now and Done take no new cards. A new card goes to the top of its column.\n\n" +
			columnHelp + "\n\n" + descriptionHelp + "\n\n" +
			"--assignee assigns a member of the area and can be given more than once.\n" +
			"The card is created together with its people, or not at all. " + personHelp + "\n\n" +
			newCardLabelHelp + "\n\n" +
			"--due sets the day the card is due, as YYYY-MM-DD.\n\n" +
			"--number chooses the card's number instead of the next, spelled as the\n" +
			"board's sequence spells it, such as 196 or 18Z. It has to be free: a number\n" +
			"a card on the board's number sequence bears, shared sequences spanning\n" +
			"boards, exits 9 (validation) with meta.apiCode\n" +
			"cardNumberTaken, one that is no number with cardNumberInvalid; nothing is\n" +
			"created then. One at or above the next number moves the sequence behind it.",
		Example: `  minka cards create --board 0199... --title "Fix the login"
  minka cards create --board 0199... --title "Fix the login" --label "Priority::High" --label Bug
  minka cards create --board 0199... --column Doing --title "Review" --description - < notes.md
  minka cards create --board 0199... --title "Moved over" --number 196`,
		Args: requireArgs(),
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireID(cmd, "--board", &boardID); err != nil {
				return err
			}
			if err := checkDescriptionFormat(cmd, descriptionFormat); err != nil {
				return err
			}
			if err := checkLabelValues(cmd, labels); err != nil {
				return err
			}
			if cmd.Flags().Changed("number") && strings.TrimSpace(number) == "" {
				return usageErrorf(cmd, "--number is empty; name the number, or leave the flag out for the next")
			}

			input := api.CreateCardInput{Title: title}
			var notices []string
			if cmd.Flags().Changed("description") {
				html, warnings, err := a.descriptionHTML(cmd, description, descriptionFormat)
				if err != nil {
					return err
				}
				input.Description = &html
				notices = warnings
			}

			s, err := a.session()
			if err != nil {
				return err
			}

			var board *api.Board
			if cmd.Flags().Changed("column") || len(assignees) > 0 {
				result, err := s.client.Board(a.ctx, boardID)
				if err != nil {
					return s.fail(err)
				}
				board = &result.Value
			}

			// A name that matches nobody is refused before a card exists.
			people, err := a.resolveMembers(s, board, assignees)
			if err != nil {
				return err
			}
			if input.LabelIDs, err = a.labelsForANewCard(s, boardID, labels); err != nil {
				return err
			}

			if cmd.Flags().Changed("column") {
				target, err := resolveColumn(*board, column)
				if err != nil {
					return err
				}
				if target.Type == api.ColumnNotNow || target.Type == api.ColumnDone {
					return &Error{
						Code:    CodeUsage,
						Message: fmt.Sprintf("cards cannot be created in %s", target.Title),
						Hint:    "Create the card in Inbox (type triage) or a working column, then move it with: minka cards move <cardId> --column " + target.ID,
					}
				}
				input.ColumnID = &target.ID
			}

			for _, person := range people {
				input.AssigneeIDs = append(input.AssigneeIDs, person.ID)
			}
			if cmd.Flags().Changed("due") {
				input.DueOn = &due
			}
			if cmd.Flags().Changed("number") {
				input.Number = &number
			}

			card, err := s.client.CreateCard(a.ctx, boardID, input)
			if err != nil {
				return newCardRefusal(s.fail(err), boardID)
			}

			return a.ok(success{
				data:        card.Raw,
				summary:     fmt.Sprintf("Created card %s in %s", card.Value.Title, card.Value.Column.Title),
				notices:     notices,
				breadcrumbs: cardBreadcrumbs(card.Value.ID),
				text: func(w io.Writer) {
					fmt.Fprintf(w, "Created card %s in %s: %s%s\n%s\n", card.Value.ID, card.Value.Column.Title, shortIDBefore(card.Value.ShortID), card.Value.Title, cardAddress(card.Value))
					labelLine(w, card.Value.Labels)
				},
			})
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&boardID, "board", "", "ID of the board")
	flags.StringVar(&title, "title", "", "Title of the card")
	flags.StringVar(&column, "column", "", "Column for the card (default: Inbox, type triage)")
	flags.StringArrayVar(&assignees, "assignee", nil, "Person to assign: ID, me, e-mail address or name (repeatable)")
	flags.StringArrayVar(&labels, "label", nil, "Label to put on: ID or name of a label of the board or its area (repeatable)")
	flags.StringVar(&due, "due", "", "Day the card is due, as YYYY-MM-DD")
	flags.StringVar(&number, "number", "", "Free number to give the card instead of the next, such as 196 or 18Z")
	flags.StringVar(&description, "description", "", "Description, or - to read it from stdin")
	flags.StringVar(&descriptionFormat, "description-format", "markdown", "Format of the description: markdown or html")
	_ = cmd.MarkFlagRequired("board")
	_ = cmd.MarkFlagRequired("title")

	return cmd
}

func (a *app) newCardsEditCmd() *cobra.Command {
	var title, description, descriptionFormat, due string
	var dropAttachments bool

	cmd := &cobra.Command{
		Use:   "edit <cardId>",
		Short: "Rename a card, change its description or its due date",
		Long: "Changes the title, the description, the due date or several of them. An\n" +
			"empty description or due date removes it. A due date is written as YYYY-MM-DD.\n\n" +
			descriptionHelp + "\n\n" +
			"Files and mentions stand in a description as action-text-attachment elements,\n" +
			"which Markdown cannot hold. To keep them, take descriptionSource from\n" +
			"cards show --json, change it and send it back with --description-format html.\n" +
			"A new description that would drop them is refused unless --drop-attachments\n" +
			"is given.",
		Example: `  minka cards edit 0199... --title "Fix the login form"
  minka cards edit 0199... --description - < notes.md
  minka cards edit 0199... --description ""`,
		Args: requireArgs("cardId"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := checkDescriptionFormat(cmd, descriptionFormat); err != nil {
				return err
			}

			var input api.UpdateCardInput
			var notices []string
			if cmd.Flags().Changed("title") {
				input.Title = &title
			}
			if cmd.Flags().Changed("description") {
				html, warnings, err := a.descriptionHTML(cmd, description, descriptionFormat)
				if err != nil {
					return err
				}
				input.Description = &html
				notices = warnings
			}
			if cmd.Flags().Changed("due") {
				input.DueOn = &due
			}
			if input.Title == nil && input.Description == nil && input.DueOn == nil {
				return usageErrorf(cmd, "nothing to change, give --title, --description or --due")
			}

			s, err := a.session()
			if err != nil {
				return err
			}
			if err := s.resolveCard(a.ctx, &args[0]); err != nil {
				return err
			}
			if input.Description != nil {
				current, err := s.client.Card(a.ctx, args[0])
				if err != nil {
					return s.fail(err)
				}
				// A card of the archive takes no description at all.
				dropped, err := a.guardOverFiles(s, current.Value.AreaID, closedIf(current.Value.Archived), firstNonEmpty(current.Value.DescriptionSource, current.Value.Description), *input.Description, dropAttachments,
					"the description has %s, and the new description would drop them",
					"Change descriptionSource from cards show --json and send it back with --description-format html, or give --drop-attachments.")
				if err != nil {
					return err
				}
				notices = append(notices, dropped...)
			}
			card, err := s.client.UpdateCard(a.ctx, args[0], input)
			if err != nil {
				return s.fail(err)
			}

			return a.ok(success{
				data:        card.Raw,
				summary:     fmt.Sprintf("Updated card %s", card.Value.Title),
				notices:     notices,
				breadcrumbs: cardBreadcrumbs(card.Value.ID),
				text: func(w io.Writer) {
					fmt.Fprintf(w, "Updated card %s: %s\n%s\n", card.Value.ID, card.Value.Title, cardAddress(card.Value))
				},
			})
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&title, "title", "", "New title")
	flags.StringVar(&description, "description", "", "New description, - to read it from stdin, empty to remove it")
	flags.StringVar(&due, "due", "", "Day the card is due as YYYY-MM-DD, empty to remove it")
	flags.StringVar(&descriptionFormat, "description-format", "markdown", "Format of the description: markdown or html")
	flags.BoolVar(&dropAttachments, "drop-attachments", false, "Replace a description that has attachments, mentions or references, which drops them")

	return cmd
}

func (a *app) newCardsMoveCmd() *cobra.Command {
	var column, after, before string
	var top, bottom, onHold bool

	cmd := &cobra.Command{
		Use:   "move <cardId>",
		Short: "Move a card to a column of its board",
		Long: `Moves a card within its board. Without a placement it goes to the top of the
column. Moving into Done completes the card, moving out of Done reopens it.
Done is ordered by completion, so it takes no placement.

--on-hold puts the card on the column's shelf for cards on hold, which only a
working column can have and which "minka columns on-hold" switches on. There
the placement is one among the cards on hold. A card on hold that is moved
without --on-hold comes off hold, also within its own column.

A card a session on this machine says it is working on leaves its list here as
soon as it lands in another column, is put on hold or reaches Done; a card that
only changes place where it already is stays in the list. Where it was this
session's card the board is told at once, otherwise, or where that does not get
through, with the next signal of the session that held it. An agent that
takes a card up moves it first and says 'minka work start' afterwards.

` + columnHelp,
		Example: `  minka cards move 0199... --column Doing --bottom
  minka cards move 0199... --column Doing --after 0199...
  minka cards move MNK-1A --column Doing --after MNK-2B
  minka cards move 0199... --column triage
  minka cards move MNK-1A --column Doing --on-hold --bottom`,
		Args: requireArgs("cardId"),
		RunE: func(cmd *cobra.Command, args []string) error {
			placements := 0
			for _, given := range []bool{top, bottom, after != "", before != ""} {
				if given {
					placements++
				}
			}
			if placements > 1 {
				return usageErrorf(cmd, "give only one of --top, --bottom, --after and --before")
			}
			neighbour := after
			if neighbour == "" {
				neighbour = before
			}
			if neighbour != "" {
				if err := requireID(cmd, neighbourCard, &neighbour); err != nil {
					return err
				}
				if strings.EqualFold(neighbour, args[0]) {
					return usageErrorf(cmd, "a card cannot be placed next to itself")
				}
			}

			s, err := a.session()
			if err != nil {
				return err
			}
			if err := s.resolveCard(a.ctx, &args[0]); err != nil {
				return err
			}
			if neighbour != "" {
				if err := s.resolveCard(a.ctx, &neighbour); err != nil {
					return err
				}
				if neighbour == args[0] {
					return usageErrorf(cmd, "a card cannot be placed next to itself")
				}
				if after != "" {
					after = neighbour
				} else {
					before = neighbour
				}
			}
			card, err := s.client.Card(a.ctx, args[0])
			if err != nil {
				return s.fail(err)
			}
			board, err := s.client.Board(a.ctx, card.Value.BoardID)
			if err != nil {
				return s.fail(err)
			}
			target, err := resolveColumn(board.Value, column)
			if err != nil {
				return err
			}

			if target.Type == api.ColumnDone && (bottom || neighbour != "") {
				return &Error{
					Code:    CodeUsage,
					Message: "Done is ordered by completion and takes no placement",
					Hint:    "Leave out --bottom, --after and --before, or run: minka cards done " + card.Value.ID,
				}
			}
			// The server puts a card whose neighbour is not on the same shelf of
			// the column at the top of that shelf without saying so. Where the
			// shelf the move names is not there at all, the server says so
			// itself, and that is the answer somebody needs.
			if neighbour != "" && (!onHold || target.OnHoldEnabled) && !shelfHasCard(target, onHold, neighbour) {
				if onHold {
					return usageErrorf(cmd, "card %s is not on hold in column %s", neighbour, target.Title)
				}
				return usageErrorf(cmd, "card %s is not in column %s, apart from the cards on hold", neighbour, target.Title)
			}

			input := api.MoveCardInput{ColumnID: target.ID, OnHold: onHold}
			switch {
			case top:
				input.Position = "top"
			case bottom:
				input.Position = "bottom"
			case after != "":
				input.PreviousCardID = after
			case before != "":
				input.NextCardID = before
			}

			moved, err := s.client.MoveCard(a.ctx, card.Value.ID, input)
			if err != nil {
				e := s.fail(err)
				if e.APICode == apiCodeColumnHasNoOnHoldArea {
					e.Hint = "Only a working column can have a shelf for cards on hold."
					if target.Type == api.ColumnWork {
						e.Hint = "Switch it on with: minka columns on-hold " + target.ID
					}
				}
				return e
			}

			where := moved.Value.Column.Title
			if moved.Value.OnHold {
				where += ", on hold"
			}
			// A card that stays where it was, in the order of its column, is one
			// nobody has let go of. Putting one aside is letting go of it even
			// within the column, and so is finishing it — which a move into
			// Done is, whether or not the card was there before.
			letGo := moved.Value.Column.ID != card.Value.Column.ID ||
				(moved.Value.OnHold && !card.Value.OnHold) ||
				moved.Value.Column.Type == api.ColumnDone
			var notices []string
			if letGo {
				if letGo, told := a.letGoOfTheCard(s, moved.Value.ID); letGo {
					notices = append(notices, noLongerInHand(told))
				}
			}
			return a.ok(success{
				data:        moved.Raw,
				summary:     fmt.Sprintf("Moved card %s to %s", moved.Value.Title, where),
				notices:     notices,
				breadcrumbs: cardBreadcrumbs(moved.Value.ID),
				text: func(w io.Writer) {
					fmt.Fprintf(w, "Moved card %s to %s: %s\n%s\n", moved.Value.ID, where, moved.Value.Title, cardAddress(moved.Value))
				},
			})
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&column, "column", "", "Target column")
	flags.BoolVar(&top, "top", false, "Put the card at the top of the column")
	flags.BoolVar(&bottom, "bottom", false, "Put the card at the bottom of the column")
	flags.StringVar(&after, "after", "", "Put the card below this card (ID or short identifier)")
	flags.StringVar(&before, "before", "", "Put the card above this card (ID or short identifier)")
	flags.BoolVar(&onHold, "on-hold", false, "Put the card on the column's shelf for cards on hold")
	_ = cmd.MarkFlagRequired("column")

	return cmd
}

func (a *app) newCardsDoneCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "done <cardId>",
		Short: "Complete a card by moving it to Done",
		Long: `Moves a card into the Done column of its board, which completes it. A card that
is already done stays as it is. To reopen a card, move it out of Done.

A card a session on this machine says it is working on leaves its list here.
Where it was this session's card the board is told at once, otherwise, or where
that does not get through, with the next signal of the session that held it.`,
		Args: requireArgs("cardId"),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			if err := s.resolveCard(a.ctx, &args[0]); err != nil {
				return err
			}
			card, err := s.client.Card(a.ctx, args[0])
			if err != nil {
				return s.fail(err)
			}

			if card.Value.Column.Type == api.ColumnDone {
				var notices []string
				if letGo, told := a.letGoOfTheCard(s, card.Value.ID); letGo {
					notices = append(notices, noLongerInHand(told))
				}
				return a.ok(success{
					data:        card.Raw,
					summary:     fmt.Sprintf("Card %s is already done", card.Value.Title),
					notices:     notices,
					breadcrumbs: cardBreadcrumbs(card.Value.ID),
					text: func(w io.Writer) {
						fmt.Fprintf(w, "Card %s is already done: %s\n%s\n", card.Value.ID, card.Value.Title, cardAddress(card.Value))
					},
				})
			}

			board, err := s.client.Board(a.ctx, card.Value.BoardID)
			if err != nil {
				return s.fail(err)
			}
			var done *api.Column
			for i := range board.Value.Columns {
				if board.Value.Columns[i].Type == api.ColumnDone {
					done = &board.Value.Columns[i]
				}
			}
			if done == nil {
				return &Error{Code: CodeAPI, Message: fmt.Sprintf("board %s has no Done column", board.Value.Title)}
			}

			moved, err := s.client.MoveCard(a.ctx, card.Value.ID, api.MoveCardInput{ColumnID: done.ID, Position: "top"})
			if err != nil {
				return s.fail(err)
			}

			var notices []string
			if letGo, told := a.letGoOfTheCard(s, moved.Value.ID); letGo {
				notices = append(notices, noLongerInHand(told))
			}
			return a.ok(success{
				data:        moved.Raw,
				summary:     fmt.Sprintf("Completed card %s", moved.Value.Title),
				notices:     notices,
				breadcrumbs: cardBreadcrumbs(moved.Value.ID),
				text: func(w io.Writer) {
					fmt.Fprintf(w, "Completed card %s: %s\n%s\n", moved.Value.ID, moved.Value.Title, cardAddress(moved.Value))
				},
			})
		},
	}
}

func (a *app) newCardsDeleteCmd() *cobra.Command {
	return &cobra.Command{
		Use:     "delete <cardId>",
		Aliases: []string{"trash"},
		Short:   "Move a card to the trash",
		Long: `Moves a card to the trash, as removing it on the web does.

A card in the trash reads like one that never existed. Showing, moving,
commenting on or deleting it again exits with 2 (not_found). Deleting twice
leaves the card in the trash all the same; only the second exit code differs.

A card in the archive of its board goes into the trash from there, and leaves
the archive behind: cards restore puts it back on the board.`,
		Args: requireArgs("cardId"),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			if err := s.resolveCard(a.ctx, &args[0]); err != nil {
				return err
			}
			if err := s.client.DeleteCard(a.ctx, args[0]); err != nil {
				e := s.fail(err)
				if e.Code == CodeNotFound {
					e.Hint = "It does not exist, is already in the trash, or belongs to an area you are not a member of."
				}
				return e
			}

			return a.ok(success{
				data:    map[string]any{"id": args[0], "deleted": true},
				summary: "Moved card " + args[0] + " to the trash",
				text: func(w io.Writer) {
					fmt.Fprintf(w, "Moved card %s to the trash.\n", args[0])
				},
			})
		},
	}
}

func checkDescriptionFormat(cmd *cobra.Command, format string) error {
	if format != "markdown" && format != "html" {
		return usageErrorf(cmd, "--description-format is markdown or html, not %q", format)
	}
	return nil
}

// descriptionHTML reads and converts a description. Markdown that holds text
// but nothing Minka keeps is refused, because sending the empty result would
// remove the description.
func (a *app) descriptionHTML(cmd *cobra.Command, value, format string) (string, []string, error) {
	return a.richTextHTML("the description", "--description", value, format)
}

// richTextHTML reads and converts a text written with the editor, named by
// what it is and the flag that carries it. The flag of its format is that
// flag's name followed by "-format".
func (a *app) richTextHTML(what, flag, value, format string) (string, []string, error) {
	text, err := a.readValue(what, value)
	if err != nil {
		return "", nil, err
	}
	if format == "html" {
		return text, markupNotice(text), nil
	}

	result, err := markdownToHTML(text, what, flag+"-format")
	if err != nil {
		return "", nil, err
	}
	if result.HTML == "" && strings.TrimSpace(text) != "" {
		return "", nil, &Error{
			Code:    CodeUsage,
			Message: fmt.Sprintf("Minka keeps nothing of %s, which would go out empty", what),
			Hint:    fmt.Sprintf(`To send %s empty on purpose, give %s "".`, what, flag),
		}
	}
	return result.HTML, result.Warnings, nil
}

// resolveColumn finds a column of a board by ID, type or title. A value that
// names a type and also the title of another column is ambiguous.
func resolveColumn(board api.Board, value string) (api.Column, error) {
	id, _ := asID(strings.TrimSpace(value))
	for _, column := range board.Columns {
		if column.ID == id {
			return column, nil
		}
	}

	wanted := strings.TrimSpace(value)
	kind := strings.ReplaceAll(strings.ToLower(wanted), "-", "_")
	var matches []api.Column
	for _, column := range board.Columns {
		namesType := kind != api.ColumnWork && column.Type == kind
		if namesType || strings.EqualFold(column.Title, wanted) {
			matches = append(matches, column)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}

	describe := func(columns []api.Column) string {
		var names []string
		for _, column := range columns {
			names = append(names, fmt.Sprintf("%s (%s, %s)", column.Title, column.Type, column.ID))
		}
		return strings.Join(names, "; ")
	}
	if len(matches) > 1 {
		return api.Column{}, &Error{
			Code:    CodeAmbiguous,
			Message: fmt.Sprintf("%q matches %d columns of board %s", value, len(matches), board.Title),
			Hint:    "Give the column ID. Candidates: " + describe(matches),
		}
	}

	return api.Column{}, &Error{
		Code:    CodeUsage,
		Message: fmt.Sprintf("board %s has no column %q", board.Title, value),
		Hint:    "Columns: " + describe(board.Columns),
	}
}

// shelfHasCard says whether a card is among the cards on hold of a column, or
// among the rest of it.
func shelfHasCard(column api.Column, onHold bool, cardID string) bool {
	cards := column.Cards
	if onHold {
		cards = column.OnHoldCards
	}
	for _, card := range cards {
		if card.ID == cardID {
			return true
		}
	}
	return false
}
