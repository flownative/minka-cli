package cli

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/flownative/minka-cli/internal/shellword"
	"github.com/spf13/cobra"
)

const (
	apiCodeConsoleNotOpened    = "consoleNotOpened"
	apiCodeConsoleNotAllowed   = "consoleNotAllowed"
	apiCodeConsoleClaimMissing = "consoleClaimMissing"
)

// consoleHelp says what the console of a board is and whose it is.
const consoleHelp = `The coordinator console is the direct line between a person and their agents
that coordinate a board: one console per person and board, opened by the
first claim of one of the person's agents ("minka boards coordinator claim").
A human's token means the console they own, an agent's token the console of
the human it acts for; all agents of one person share it. Nobody else reads
it or learns that it exists.

Every entry has a number (seq), a kind, an author and, for an agent, the
session it coordinated the board with. Each side keeps one mark of how far it
has read: the owner's, and one for all of the owner's agents together.`

const consoleUnknownHint = "Its Minka is older than this minka expects and has no coordinator console yet. Until it is updated, talk to your person in a comment on a card or in a chat."

const consoleNotFoundHint = "The board does not exist, lies in the trash, or belongs to an area you are not on the team of; a client of the area has no console."

func (a *app) newBoardsConsoleCmd() *cobra.Command {
	cmd := group("console", "Read, write and mark read the line between a person and their agents coordinating a board",
		a.newBoardsConsoleShowCmd(),
		a.newBoardsConsoleWriteCmd(),
		a.newBoardsConsoleMarkReadCmd(),
		a.newBoardsConsoleMirrorCmd(),
	)
	cmd.Long = consoleHelp
	return cmd
}

// consoleSide is whose mark of a console the person of the token moves:
// "agents" for an agent, "owner" for a human. Anybody else has no console,
// which Minka says to every request on one.
func (a *app) consoleSide(s *session) (string, error) {
	me, err := s.client.Me(a.ctx)
	if err != nil {
		return "", s.fail(err)
	}
	if me.Value.Kind == "agent" {
		return "agents", nil
	}
	return "owner", nil
}

// markOf is how far a side has read.
func markOf(marks api.ConsoleMarks, side string) int {
	if side == "agents" {
		return marks.AgentReadSeq
	}
	return marks.OwnerReadSeq
}

func (a *app) newBoardsConsoleShowCmd() *cobra.Command {
	return a.newConsoleShowCmd(false)
}

// newConsoleShowCmd reads a console through a board, or at a coordinator.
func (a *app) newConsoleShowCmd(atCoordinator bool) *cobra.Command {
	var unread bool
	var after, before, limit int

	cmd := &cobra.Command{
		Use:   "show <boardId> [--unread | --after <seq>] [--before <seq>] [--limit <n>]",
		Short: "Show entries of your coordinator console on a board",
		Long: `Shows entries of the console, the oldest first. Without a flag these are the
latest ones. --after gives the entries above a number, --before those below
one, both the entries between them from --after upwards. --limit is 50
unless given; Minka cuts more than 200 to 200.

--unread shows what your side has not read: the CLI asks Minka for the marks
first, takes the agents' mark for an agent and the owner's for a human, and
reads on from there. It cannot be combined with --after.

data is Minka's answer unchanged: entries, each with seq, kind, author,
session, text, html and createdAt, then lastSeq, ownerReadSeq, agentReadSeq
and hasEarlier. The text view prints the text of an entry, never its html,
indented under a line with number, kind, author and time, and shows control
and invisible format characters as <U+XXXX>, with a notice.

Showing marks nothing read. Where entries were shown, a breadcrumb names the
command that marks exactly them read; where the console goes on behind the
page, a notice says so and a breadcrumb names the command that reads on.
Reading needs no claim.

` + consoleHelp,
		Example: `  minka boards console show 0199... --unread --json
  minka boards console show 0199... --after 12 --limit 20 --json
  minka boards console show 0199... --before 12`,
		Args: requireArgs("boardId"),
		RunE: func(cmd *cobra.Command, args []string) error {
			flags := cmd.Flags()
			if unread && flags.Changed("after") {
				return usageErrorf(cmd, "--unread reads on from your own mark; it cannot be combined with --after")
			}
			query := api.ConsoleQuery{}
			for name, number := range map[string]*int{"after": &after, "before": &before} {
				if !flags.Changed(name) {
					continue
				}
				if *number < 0 {
					return usageErrorf(cmd, "--%s takes the number of an entry, a whole number of at least 0, not %d", name, *number)
				}
			}
			if flags.Changed("after") {
				query.After = &after
			}
			if flags.Changed("before") {
				query.Before = &before
			}
			if flags.Changed("limit") {
				if limit < 1 {
					return usageErrorf(cmd, "--limit takes a whole number of at least 1, not %d", limit)
				}
				query.Limit = &limit
			}

			s, err := a.session()
			if err != nil {
				return err
			}
			place, err := a.placeOf(s, args[0], atCoordinator)
			if err != nil {
				return err
			}
			if unread {
				side, err := a.consoleSide(s)
				if err != nil {
					return err
				}
				one := 1
				marks, err := s.client.Console(a.ctx, place.at, api.ConsoleQuery{Limit: &one})
				if err != nil {
					return consoleRefusal(s, err, place)
				}
				mark := markOf(marks.Value.ConsoleMarks, side)
				query.After = &mark
			}
			page, err := s.client.Console(a.ctx, place.at, query)
			if err != nil {
				return consoleRefusal(s, err, place)
			}
			return a.ok(consolePageSuccess(place, page, query, unread))
		},
	}
	if atCoordinator {
		cmd.Use = "show <coordinator> [--unread | --after <seq>] [--before <seq>] [--limit <n>]"
		cmd.Short = "Show entries of the console of a coordinator"
		cmd.Long = `Shows entries of the console of a coordinator, across all the boards it
holds, as "minka boards console show" does for the console of a board: the
same flags, the same data, numbered in the coordinator's own stream. Every
entry carries ref, the board it refers to, or null for one meant for the
coordinator as a whole; the text view names the board after the author.

` + coordinatorsHelp
		cmd.Example = `  minka coordinators console show planning --unread --json
  minka coordinators console show 0199... --after 12 --limit 20 --json`
		cmd.Args = requireArgs("coordinator")
	}
	flags := cmd.Flags()
	flags.BoolVar(&unread, "unread", false, "Show what your side has not read yet")
	flags.IntVar(&after, "after", 0, "Show the entries above this number, oldest first")
	flags.IntVar(&before, "before", 0, "Show the entries below this number")
	flags.IntVar(&limit, "limit", 0, "Show at most this many entries (default 50, at most 200)")
	return cmd
}

// consolePageSuccess hands a page out with the calls that follow from it:
// the one that marks exactly the entries shown read, and the one that reads
// on where the console goes on behind the page.
func consolePageSuccess(place consolePlace, page api.Result[api.ConsolePage], query api.ConsoleQuery, unread bool) success {
	entries, marks := page.Value.Entries, page.Value.ConsoleMarks
	summary := plural(len(entries), "entry", "entries") + " of the coordinator console"
	switch {
	case unread && len(entries) == 0:
		summary = "Nothing unread in the coordinator console"
	case unread:
		summary = plural(len(entries), "unread entry", "unread entries") + " of the coordinator console"
	case len(entries) == 0:
		// A console that holds entries is not called empty for a page that
		// was asked for beside them.
		summary = "No entries of the coordinator console"
		if query.After != nil {
			summary += fmt.Sprintf(" above %d", *query.After)
		}
		if query.Before != nil {
			summary += fmt.Sprintf(" below %d", *query.Before)
		}
	}

	s := success{data: page.Raw, summary: summary}
	hidden := 0
	for _, entry := range entries {
		_, count := visibleInATerminal(entry.Text)
		hidden += count
	}
	if hidden > 0 {
		s.notices = append(s.notices, fmt.Sprintf("the entries hold %s, which the text view shows as <U+XXXX>; --json carries the text as stored", plural(hidden, "control or invisible format character", "control or invisible format characters")))
	}

	var markRead, readOn, earlier string
	if len(entries) > 0 {
		first, last := entries[0].Seq, entries[len(entries)-1].Seq
		markRead = fmt.Sprintf("%s --up-to %d", place.console("mark-read"), last)
		s.breadcrumbs = append(s.breadcrumbs, Breadcrumb{Action: "mark-read", Cmd: markRead, Description: "Mark the entries shown read, once you have read them"})
		if last < marks.LastSeq {
			readOn = fmt.Sprintf("%s --after %d", place.console("show"), last)
			s.notices = append(s.notices, fmt.Sprintf("the console goes on behind this page: it ends at entry %d, and the last entry is %d", last, marks.LastSeq))
			s.breadcrumbs = append(s.breadcrumbs, Breadcrumb{Action: "next", Cmd: readOn + " --json", Description: "Read on behind the last entry shown"})
		}
		if page.Value.HasEarlier {
			earlier = fmt.Sprintf("%s --before %d", place.console("show"), first)
			s.breadcrumbs = append(s.breadcrumbs, Breadcrumb{Action: "earlier", Cmd: earlier + " --json", Description: "Read the entries before the first one shown"})
		}
	}
	s.breadcrumbs = append(s.breadcrumbs, Breadcrumb{Action: "write", Cmd: place.console("write") + " <text|-> --kind <kind>", Description: "Write an entry into the console"})

	s.text = func(w io.Writer) {
		for _, entry := range entries {
			renderConsoleEntry(w, entry)
			fmt.Fprintln(w)
		}
		if len(entries) == 0 {
			fmt.Fprintf(w, "%s.\n", summary)
		}
		fmt.Fprintf(w, "Last entry: %d. Read by the owner up to %d, by the agents up to %d.\n", marks.LastSeq, marks.OwnerReadSeq, marks.AgentReadSeq)
		if markRead != "" {
			fmt.Fprintf(w, "Mark these read: %s\n", markRead)
		}
		if readOn != "" {
			fmt.Fprintf(w, "Read on:         %s\n", readOn)
		}
		if earlier != "" {
			fmt.Fprintf(w, "Earlier entries: %s\n", earlier)
		}
	}
	return s
}

// renderConsoleEntry prints an entry as a line of the CLI about it and its
// text below, every line of the text indented. Only a line of the CLI starts
// at the margin, so a text cannot pass for another entry or for a line that
// names a command.
func renderConsoleEntry(w io.Writer, entry api.ConsoleEntry) {
	author := fmt.Sprintf("%s (%s)", oneLine(entry.Author.Name), oneLine(entry.Author.Kind))
	if entry.Session != nil && *entry.Session != "" {
		author = fmt.Sprintf("%s (%s, session %s)", oneLine(entry.Author.Name), oneLine(entry.Author.Kind), oneLine(*entry.Session))
	}
	if entry.Ref != nil {
		author += ", on " + heldBoardName(*entry.Ref)
	}
	header, _ := visibleInATerminal(fmt.Sprintf("#%d %s, %s, %s", entry.Seq, oneLine(entry.Kind), author, formatTime(entry.CreatedAt)))
	fmt.Fprintln(w, header)
	text, _ := visibleInATerminal(strings.TrimRight(entry.Text, "\n"))
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r", "\n"), "\n") {
		fmt.Fprintf(w, "  %s\n", line)
	}
}

// breaksOutOfALine says whether a character makes a terminal act or starts a
// line that the text does not show as one: a control character but tab and
// line breaks, and the separators of lines and paragraphs, which Minka takes
// in a text.
func breaksOutOfALine(r rune) bool {
	return isAControlATerminalActsOn(r) || r == '\u2028' || r == '\u2029'
}

// visibleInATerminal writes as <U+XXXX>, and counts, what would let a text
// read otherwise than it says or make a terminal act: the format characters
// Minka refuses as invisible, every control character but tab and line
// breaks, and the separators of lines and paragraphs.
func visibleInATerminal(text string) (string, int) {
	text, replaced := visibleFormatCharacters(text)
	if !strings.ContainsFunc(text, breaksOutOfALine) {
		return text, replaced
	}
	var b strings.Builder
	for _, r := range text {
		if breaksOutOfALine(r) {
			fmt.Fprintf(&b, "<U+%04X>", r)
			replaced++
			continue
		}
		b.WriteRune(r)
	}
	return b.String(), replaced
}

func (a *app) newBoardsConsoleWriteCmd() *cobra.Command {
	return a.newConsoleWriteCmd(false)
}

// newConsoleWriteCmd writes into a console through a board, or into the
// console of a coordinator with an optional board the entry refers to.
func (a *app) newConsoleWriteCmd(atCoordinator bool) *cobra.Command {
	var kind, clientEntryID, refBoard string

	cmd := &cobra.Command{
		Use:   "write <boardId> <text|-> [--kind <kind>] [--client-entry-id <uuid>]",
		Short: "Write an entry into your coordinator console on a board",
		Long: `Writes an entry into the console; give - to read the text from stdin. The
text is sent as written, light Markdown that Minka keeps as it is: at most
20,000 characters, no control characters but tabs and line breaks, no
invisible format characters.

--kind says what the entry is: ` + strings.Join(api.ConsoleEntryKinds, ", ") + `.
Without it Minka takes the entry as free. A kind that is none of these is
refused here, before anything is sent. An agent's entry of the kind waiting
is the only one that rings the owner's bell; every entry of the owner rings
the agents that coordinate the board.

Every entry is sent with an identifier, a fresh UUID unless
--client-entry-id gives one, and Minka writes an entry with the same
identifier of the same author only once. Where the connection breaks or the
server fails, the error names this command with the identifier it sent:
running that writes the entry at most once. An entry that was there already
succeeds, with a notice.

The owner writes at any time. An agent writes only while it coordinates the
board: without a live claim Minka refuses with exit 9 and meta.apiCode
consoleClaimMissing. Where the Claude Code session that claimed the board
writes an entry itself, the closing message of that turn is not mirrored into
the console as well ("minka boards console mirror"): the turn has said there
what it had to say. Nobody writes into the console of a board whose area
is archived: that is exit 9 with meta.apiCode areaArchived. Never write a
token, a password or any other credential into the console.

` + consoleHelp,
		Example: `  minka boards console write 0199... "Taking up MNK-12 next" --kind status
  minka boards console write 0199... - --kind question < question.md`,
		Args: requireArgs("boardId", "text"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if kind != "" && !slices.Contains(api.ConsoleEntryKinds, kind) {
				return usageErrorf(cmd, "--kind is one of %s, not %q", strings.Join(api.ConsoleEntryKinds, ", "), kind)
			}
			if cmd.Flags().Changed("client-entry-id") {
				id, ok := asID(clientEntryID)
				if !ok {
					return usageErrorf(cmd, "--client-entry-id has to be a UUID")
				}
				clientEntryID = id
			} else {
				clientEntryID = newClientEntryID()
			}
			if refBoard != "" {
				if err := requireID(cmd, "--board", &refBoard); err != nil {
					return err
				}
			}
			text, err := a.readValue("the entry", args[1])
			if err != nil {
				return err
			}

			s, err := a.session()
			if err != nil {
				return err
			}
			place, err := a.placeOf(s, args[0], atCoordinator)
			if err != nil {
				return err
			}
			entry, err := s.client.WriteConsoleEntry(a.ctx, place.at, text, kind, clientEntryID, refBoard)
			if err != nil {
				e := consoleRefusal(s, err, place)
				if e.Code == CodeNetwork || e.Code == CodeAPI && e.HTTPStatus >= 500 {
					e.Retryable = true
					e.Hint = "The entry may or may not have been written. Send it again with the identifier it was sent with, which writes it at most once: " + consoleWriteAgain(place, args[1], kind, clientEntryID, refBoard)
				}
				return e
			}

			written := entry.Value
			summary := fmt.Sprintf("Wrote entry %d (%s) into the coordinator console", written.Seq, oneLine(written.Kind))
			var notices []string
			switch {
			case !place.coordinator:
				notices = a.noteTheWrite(s, place.id)
			case written.Session != nil:
				notices = a.noteTheWriteOf(s, *written.Session)
			}
			if entry.StatusCode == http.StatusOK {
				summary = fmt.Sprintf("Entry %d was written with this --client-entry-id already", written.Seq)
				notices = append(notices, fmt.Sprintf("nothing was written: entry %d stood in the console with this --client-entry-id already", written.Seq))
			}
			return a.ok(success{
				data:    entry.Raw,
				summary: summary,
				notices: notices,
				breadcrumbs: []Breadcrumb{
					{Action: "show", Cmd: place.console("show") + " --unread --json", Description: "Read what your side has not read in the console"},
				},
				text: func(w io.Writer) { fmt.Fprintf(w, "%s.\n", summary) },
			})
		},
	}
	if atCoordinator {
		cmd.Use = "write <coordinator> <text|-> [--board <boardId>] [--kind <kind>] [--client-entry-id <uuid>]"
		cmd.Short = "Write an entry into the console of a coordinator"
		cmd.Long = `Writes an entry into the console of a coordinator, as "minka boards console
write" does into the console of a board: the same text, kinds, identifier
and retry. --board names a board the coordinator holds that the entry
refers to; without it the entry is meant for the coordinator as a whole.
Minka keeps it with the board the coordinator renewed last.

The owner writes at any time, the coordinator's agent too; both only while
the coordinator holds a board: else exit 9 with meta.apiCode
coordinatorHoldsNoBoard, and with consoleRefNotHeld for a --board it does
not hold. Never write a token, a password or any other credential into the
console.

` + coordinatorsHelp
		cmd.Example = `  minka coordinators console write planning "Taking up MNK-12 next" --kind status
  minka coordinators console write 0199... - --board 0199... --kind question < question.md`
		cmd.Args = requireArgs("coordinator", "text")
		cmd.Flags().StringVar(&refBoard, "board", "", "The ID of a board the coordinator holds that the entry refers to")
	}
	cmd.Flags().StringVar(&kind, "kind", "", "What the entry is: "+strings.Join(api.ConsoleEntryKinds, ", ")+" (default: free)")
	cmd.Flags().StringVar(&clientEntryID, "client-entry-id", "", "A UUID that makes sending this entry again safe (default: a fresh one)")
	return cmd
}

// newClientEntryID is a fresh random UUID.
func newClientEntryID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// consoleWriteAgain is the command line that sends an entry once more with
// the identifier it was sent with. A text from stdin is named as "-": it has
// to be piped in again. A text that starts with a dash stands behind "--", so
// that it is not read as a flag.
func consoleWriteAgain(place consolePlace, text, kind, clientEntryID, refBoard string) string {
	words := []string{place.console("write")}
	if refBoard != "" {
		words = append(words, "--board", refBoard)
	}
	if kind != "" {
		words = append(words, "--kind", kind)
	}
	words = append(words, "--client-entry-id", clientEntryID)
	if text != "-" && strings.HasPrefix(text, "-") {
		words = append(words, "--")
	}
	return strings.Join(append(words, shellword.Quote(text)), " ")
}

func (a *app) newBoardsConsoleMarkReadCmd() *cobra.Command {
	return a.newConsoleMarkReadCmd(false)
}

// newConsoleMarkReadCmd moves a side's mark of a console through a board, or
// at a coordinator.
func (a *app) newConsoleMarkReadCmd(atCoordinator bool) *cobra.Command {
	var upTo string

	cmd := &cobra.Command{
		Use:   "mark-read <boardId> --up-to <seq>",
		Short: "Mark your coordinator console on a board read up to an entry",
		Long: `Moves the mark of your side up to the entry with the number --up-to: the
owner's mark for a human, the one mark of all the owner's agents for an
agent. The mark moves neither back nor past the last entry: a lower number
changes nothing and is no error. data is where the console stands after it:
lastSeq, ownerReadSeq and agentReadSeq.

--up-to is required, a whole number of at least 0, and there is no default:
a mark without a number would settle entries nobody was shown. Take the
number from "minka boards console show", whose breadcrumb names this command
with the last entry it showed. Never mark read what you have not read.

Marking also settles the unread lines of your side's bell about this
console, whatever the number says. It needs no claim.

` + consoleHelp,
		Example: `  minka boards console mark-read 0199... --up-to 12 --json`,
		Args:    requireArgs("boardId"),
		RunE: func(cmd *cobra.Command, args []string) error {
			if !cmd.Flags().Changed("up-to") {
				return usageErrorf(cmd, "name the last entry you have read with --up-to <seq>; minka boards console show names it")
			}
			number, err := strconv.Atoi(upTo)
			if err != nil || number < 0 || strings.TrimLeft(upTo, "0123456789") != "" {
				return usageErrorf(cmd, "--up-to takes the number of an entry, a whole number of at least 0, not %q", upTo)
			}

			s, err := a.session()
			if err != nil {
				return err
			}
			place, err := a.placeOf(s, args[0], atCoordinator)
			if err != nil {
				return err
			}
			side, err := a.consoleSide(s)
			if err != nil {
				return err
			}
			marks, err := s.client.MarkConsoleRead(a.ctx, place.at, number)
			if err != nil {
				return consoleRefusal(s, err, place)
			}

			m := marks.Value
			mark := markOf(m, side)
			summary := fmt.Sprintf("You have read the coordinator console up to %d of %d", mark, m.LastSeq)
			if side == "agents" {
				summary = fmt.Sprintf("Your person's agents have read the coordinator console up to %d of %d", mark, m.LastSeq)
			}
			var notices []string
			switch {
			case number > m.LastSeq:
				notices = append(notices, fmt.Sprintf("the console has no entry %d: its last one is %d, and a mark never moves past it", number, m.LastSeq))
			case mark > number:
				notices = append(notices, fmt.Sprintf("the mark stood at %d already and never moves back", mark))
			}
			if !place.coordinator {
				notices = append(notices, a.markTheCoordinatorsAlong(s, place.id, side)...)
			}
			marked := success{data: marks.Raw, summary: summary, notices: notices, text: func(w io.Writer) { fmt.Fprintf(w, "%s.\n", summary) }}
			if mark < m.LastSeq {
				marked.breadcrumbs = append(marked.breadcrumbs, Breadcrumb{Action: "show", Cmd: place.console("show") + " --unread --json", Description: "Read what your side has not read yet"})
			}
			return a.ok(marked)
		},
	}
	if atCoordinator {
		cmd.Use = "mark-read <coordinator> --up-to <seq>"
		cmd.Short = "Mark the console of a coordinator read up to an entry"
		cmd.Long = `Moves the mark of your side of the coordinator's console up to the entry
with the number --up-to, as "minka boards console mark-read" does for the
console of a board: required, never back, never past the last entry. It
settles your side's bell lines about the coordinator's console, and is what
"minka coordinators list" counts as unread.

` + coordinatorsHelp
		cmd.Example = `  minka coordinators console mark-read planning --up-to 12 --json`
		cmd.Args = requireArgs("coordinator")
	}
	cmd.Flags().StringVar(&upTo, "up-to", "", "The number of the last entry you have read (required)")
	return cmd
}

// consoleRefusal classifies a failed request on a console and names the way
// on. Minka's own 404 carries its JSON body; the page of a host whose Minka
// does not know the address at all carries none.
func consoleRefusal(s *session, err error, place consolePlace) *Error {
	e := s.fail(err)
	board := place.id
	claim := "minka boards coordinator claim " + board + " --session <name>"
	if place.coordinator && !strings.HasPrefix(e.APICode, "consoleEntry") {
		return coordinatorsRefusal(s, err)
	}
	switch e.APICode {
	case apiCodeConsoleNotOpened:
		e.Hint = "There is no console for you on this board yet: it opens with the first claim of the board by an agent of the person, made with " + claim + ". A human's own claim opens none."
		return e
	case apiCodeConsoleNotAllowed:
		e.Hint = "Only a person and the agents that act for them have a coordinator console; a bot or a feed has none."
		return e
	case apiCodeConsoleClaimMissing:
		e.Hint = "This request wrote nothing. An agent writes into the console only while it coordinates the board. Claim the board, then write again: " + claim + ". Where this was a repeat with --client-entry-id, read the console first to see whether the first try arrived: " + place.console("show") + " --unread. Reading and marking read need no claim."
		return e
	case "consoleEntryMissing":
		e.Hint = "Nothing was written. An entry needs a text that is more than white space."
		return e
	case "consoleEntryTooLong":
		e.Hint = "Nothing was written. An entry takes at most 20,000 characters; what is longer belongs on the back of a card or in a document."
		return e
	case "consoleEntryHasControlCharacters":
		e.Hint = "Nothing was written. An entry takes no control characters but tabs and line breaks. Remove them and send the text again."
		return e
	case "consoleEntryHasInvisibleCharacters":
		e.Hint = "Nothing was written. " + invisibleCharactersHint
		return e
	}
	if e.Code != CodeNotFound {
		return e
	}
	e.Hint = consoleNotFoundHint
	var apiErr *api.Error
	if errors.As(err, &apiErr) && apiErr.Body == nil {
		e.Message = s.host + " does not know the coordinator console yet"
		e.Hint = consoleUnknownHint
	}
	return e
}
