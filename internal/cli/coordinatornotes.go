package cli

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/flownative/minka-cli/internal/claimnote"
	"github.com/spf13/cobra"
)

const (
	apiCodeCoordinatorNotesChanged      = "coordinatorNotesChanged"
	apiCodeCoordinatorNotesClaimMissing = "coordinatorNotesClaimMissing"
	apiCodeCoordinatorNotesNotAllowed   = "coordinatorNotesNotAllowed"
	apiCodeCoordinatorNotesEmpty        = "coordinatorNotesEmpty"
)

// coordinatorNotesHelp says what the coordination notes are and who writes
// them.
const coordinatorNotesHelp = `The coordination notes say where the coordinator of a board stands: what is
running, what waits for whom, what comes next. There is one text per person
and board, kept with the coordinator console: the person and all their agents
read it, also an agent that does not hold the board. Only the agent session
that holds the board writes it, and each write replaces the text whole. Minka
keeps the last 20 versions.

They are what one session hands over to the next: the session that stops
writes its state into them, and the session that takes the board over reads
them after its claim. What belongs to one card stays on the back of that card
("minka cards notes"). Never write a token, a password or any other
credential into them.

For running updates change one section with "notes section set" or "notes
section append" instead of writing the notes whole.`

const coordinatorNotesUnknownHint = "Its Minka is older than this minka expects and has no coordination notes yet. Until it is updated, hand over on the backs of the cards in hand: minka cards notes set."

func (a *app) newBoardsCoordinatorNotesCmd() *cobra.Command {
	cmd := group("notes", "Read and write the coordination notes of a board, and read their versions",
		a.newCoordinatorNotesShowCmd(false),
		a.newCoordinatorNotesSetCmd(false),
		a.newCoordinatorNotesHistoryCmd(false),
		a.newCoordinatorNotesSectionCmd(false),
	)
	cmd.Long = coordinatorNotesHelp
	return cmd
}

// newCoordinatorNotesShowCmd reads the notes through a board, or at a
// coordinator.
func (a *app) newCoordinatorNotesShowCmd(atCoordinator bool) *cobra.Command {
	var section string
	var outline bool
	cmd := &cobra.Command{
		Use:   "show <boardId> [--section <heading> | --outline]",
		Short: "Show the coordination notes of a board",
		Long: `Shows the coordination notes in force: the text as it is stored, who wrote it
last, when, and from which session. data is Minka's answer unchanged: body,
updatedAt, updatedBy and session, the last three null before the first
version.

The text view prints the text alone on standard output; who wrote it, and
the --expect that writes over it, go to standard error. The updatedAt is what
"minka boards coordinator notes set --expect" takes; before the first version
that is --expect none. Reading needs no claim.

--section <heading> shows one section instead: data is heading, body (the
text below the heading), chars and updatedAt. --outline shows the headings
alone, each with the characters of its section, beside updatedAt, the chars
of the whole notes and preambleChars. A heading that is not there is exit 2.

` + coordinatorNotesHelp + "\n\n" + notesSectionsHelp,
		Example: `  minka boards coordinator notes show 0199... --json
  minka boards coordinator notes show 0199... --section Running --json
  minka boards coordinator notes show 0199... --outline --json
  minka boards coordinator notes show 0199... > notes.md`,
		Args: requireArgs("boardId"),
		RunE: func(cmd *cobra.Command, args []string) error {
			one := cmd.Flags().Changed("section")
			if outline && one {
				return usageErrorf(cmd, "--section and --outline exclude each other")
			}
			if one && strings.TrimSpace(section) == "" {
				return usageErrorf(cmd, "--section takes the heading of a section, the text after \"## \"")
			}
			s, err := a.session()
			if err != nil {
				return err
			}
			place, err := a.placeOf(s, args[0], atCoordinator)
			if err != nil {
				return err
			}
			notes, err := s.client.CoordinatorNotes(a.ctx, place.at)
			if err != nil {
				return coordinatorNotesRefusal(s, err, place)
			}
			if outline || one {
				return a.showNotesPart(place, section, outline, notes.Value)
			}
			summary := "No coordination notes of " + place.of() + " yet"
			if notes.Value.UpdatedAt != nil {
				summary = "Coordination notes of " + place.of() + ", last written by " + writerOfNotes(notes.Value)
			}
			return a.ok(success{
				data:        notes.Raw,
				summary:     summary,
				breadcrumbs: coordinatorNotesBreadcrumbs(place, notes.Value),
				// The notes are the answer, and whoever pipes them into a
				// file wants the text alone.
				text: func(w io.Writer) {
					renderCoordinatorNotes(w, notes.Value)
					coordinatorNotesFooter(a.stderr, notes.Value)
				},
			})
		},
	}
	if atCoordinator {
		cmd.Use = "show <coordinator> [--section <heading> | --outline]"
		cmd.Short = "Show the coordination notes of a coordinator"
		cmd.Long = `Shows the coordination notes of a coordinator, one text across all the boards
it holds, as "minka boards coordinator notes show" does for a board: the same
flags, data and views. Reading needs no claim.

` + coordinatorsHelp
		cmd.Example = `  minka coordinators notes show planning --json
  minka coordinators notes show planning --outline --json`
		cmd.Args = requireArgs("coordinator")
	}
	cmd.Flags().StringVar(&section, "section", "", `Show only the section under this "## " heading`)
	cmd.Flags().BoolVar(&outline, "outline", false, "Show only the headings, with the characters of each section")
	return cmd
}

// newCoordinatorNotesSetCmd replaces the notes through a board, under the
// session that holds it, or at a coordinator, which names none.
func (a *app) newCoordinatorNotesSetCmd(atCoordinator bool) *cobra.Command {
	var expect, session string
	var allowEmpty bool
	var sizeLimit int

	cmd := &cobra.Command{
		Use:   "set <boardId> <text|-> --expect <updatedAt|none> [--session <name>] [--allow-empty]",
		Short: "Replace the coordination notes of a board",
		Long: `Replaces the coordination notes whole with the text; give - to read it from
stdin. The text is sent as written, light Markdown that Minka keeps as it
is: at most 100,000 characters, no control characters but tabs and line
breaks, no invisible format characters. Writing notifies nobody.

--expect is required: the updatedAt of the notes as you read them with
"minka boards coordinator notes show", or none before the first version.
Notes written since are left as they stand: the command hands them over,
with their updatedAt, and exits with 9 (meta.apiCode coordinatorNotesChanged).
Merge your text into them and send it again with that updatedAt. There is no
way to write over notes unseen. The text in force again writes no version.

The answer holds updatedAt and the characters of the notes, never their
text. Where the notes are longer than --size-limit, a notice names their
largest sections. For running updates, "notes section set" and "notes
section append" change one section and need no --expect.

A text that is empty or only white space is refused before anything is sent,
so that a file that was not there, or notes read empty by mistake, do not
take the place of the notes. --allow-empty writes it.

Only the session that holds the board writes: Minka asks for the name the
board was claimed with and refuses any other (exit 9, meta.apiCode
coordinatorNotesClaimMissing), also the name of a session another one took
over from. --session gives the name. Without it, inside the Claude Code
session that claimed the board from this machine, the name of that claim is
taken. Where another session has claimed the board since, the command stops
before any request: it never looks up who holds the board now, which would
be the name of the session that took over. A human reads the notes and
writes none (exit 4, meta.apiCode coordinatorNotesNotAllowed).

` + coordinatorNotesHelp,
		Example: `  minka boards coordinator notes set 0199... - --expect 2026-12-06T10:15:02.123456Z < notes.md
  minka boards coordinator notes set 0199... - --expect none --session planning < notes.md`,
		Args: requireArgs("boardId", "text"),
		RunE: func(cmd *cobra.Command, args []string) error {
			expected, err := coordinatorNotesExpectation(cmd, expect, args[0], atCoordinator)
			if err != nil {
				return err
			}
			named := cmd.Flags().Changed("session")
			if err := checkNotesSession(cmd, named, session); err != nil {
				return err
			}
			text, err := a.readValue("the notes", args[1])
			if err != nil {
				return err
			}
			if strings.TrimSpace(text) == "" && !allowEmpty {
				return &Error{
					Code:    CodeUsage,
					Message: "the text is empty, nothing was sent",
					Hint:    "Empty notes would take the place of the ones that stand. Where that is meant, give --allow-empty; where the text came from a file or a command, check that it is there.",
				}
			}

			s, err := a.session()
			if err != nil {
				return err
			}
			place, err := a.placeOf(s, args[0], atCoordinator)
			if err != nil {
				return err
			}
			if !named && !atCoordinator {
				if session, err = a.sessionOfThisClaim(s, place.id); err != nil {
					return err
				}
			}
			notes, err := s.client.WriteCoordinatorNotes(a.ctx, place.at, api.CoordinatorNotesWrite{
				Body: text, ExpectedUpdatedAt: expected, Session: session, AllowEmpty: allowEmpty,
			})
			if err != nil {
				return a.coordinatorNotesFailure(coordinatorNotesRefusal(s, err, place), err, place)
			}

			summary := "Wrote the coordination notes of " + place.of()
			if notes.Value.UpdatedAt == nil {
				summary = "No coordination notes of " + place.of() + ", as before"
			}
			return a.ok(success{
				data:        notesWritten{UpdatedAt: notes.Value.UpdatedAt, Chars: utf8.RuneCountInString(notes.Value.Body)},
				summary:     summary,
				notices:     notesSizeNotices(notes.Value.Body, sizeLimit),
				breadcrumbs: coordinatorNotesBreadcrumbs(place, notes.Value),
				text: func(w io.Writer) {
					fmt.Fprintf(w, "%s.\n", summary)
					coordinatorNotesFooter(w, notes.Value)
				},
			})
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&expect, "expect", "", "The updatedAt of the notes you read, or none before the first version (required)")
	if atCoordinator {
		cmd.Use = "set <coordinator> <text|-> --expect <updatedAt|none> [--allow-empty]"
		cmd.Short = "Replace the coordination notes of a coordinator"
		cmd.Long = `Replaces the coordination notes of a coordinator whole, as "minka boards
coordinator notes set" does through a board: the same text, --expect,
--allow-empty, conflict and answer. There is no --session: the coordinator's
own agent writes them while the coordinator holds a board (else exit 9,
meta.apiCode coordinatorHoldsNoBoard); its person reads them.

` + coordinatorsHelp
		cmd.Example = `  minka coordinators notes set planning - --expect 2026-12-06T10:15:02.123456Z < notes.md`
		cmd.Args = requireArgs("coordinator", "text")
	} else {
		flags.StringVar(&session, "session", "", "The name the board was claimed with (default: the one of this Claude Code session's claim)")
	}
	flags.BoolVar(&allowEmpty, "allow-empty", false, "Write a text that is empty or only white space")
	addNotesSizeLimitFlag(cmd, &sizeLimit)
	return cmd
}

// newCoordinatorNotesHistoryCmd reads the versions through a board, or at a
// coordinator.
func (a *app) newCoordinatorNotesHistoryCmd(atCoordinator bool) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "history <boardId>",
		Short: "Show the versions of the coordination notes of a board",
		Long: `Shows the versions of the coordination notes Minka keeps, the newest first:
the last 20, each with its text, who wrote it, when and from which session.
data is Minka's answer unchanged: versions, each as "notes show" gives the
notes. The first of them is the one in force.

The text view prints one block per version: a line with the time, the writer
and the session at the margin, and the text below it, every line indented.
Reading needs no claim.

` + coordinatorNotesHelp,
		Example: `  minka boards coordinator notes history 0199... --json`,
		Args:    requireArgs("boardId"),
		RunE: func(_ *cobra.Command, args []string) error {
			s, err := a.session()
			if err != nil {
				return err
			}
			place, err := a.placeOf(s, args[0], atCoordinator)
			if err != nil {
				return err
			}
			history, err := s.client.CoordinatorNotesHistory(a.ctx, place.at)
			if err != nil {
				return coordinatorNotesRefusal(s, err, place)
			}
			versions := history.Value.Versions
			summary := plural(len(versions), "version", "versions") + " of the coordination notes"
			if len(versions) == 0 {
				summary = "No coordination notes of " + place.of() + " yet"
			}
			return a.ok(success{
				data:    history.Raw,
				summary: summary,
				breadcrumbs: []Breadcrumb{
					{Action: "show", Cmd: place.notes("show") + " --json", Description: "Read the notes in force, with the updatedAt that writes over them"},
				},
				text: func(w io.Writer) {
					if len(versions) == 0 {
						fmt.Fprintf(w, "%s.\n", summary)
					}
					for i, version := range versions {
						if i > 0 {
							fmt.Fprintln(w)
						}
						renderCoordinatorNotesVersion(w, version)
					}
				},
			})
		},
	}
	if atCoordinator {
		cmd.Use = "history <coordinator>"
		cmd.Short = "Show the versions of the coordination notes of a coordinator"
		cmd.Long = `Shows the versions of the coordination notes of a coordinator that Minka
keeps, the newest first, as "minka boards coordinator notes history" does
for a board.

` + coordinatorsHelp
		cmd.Example = `  minka coordinators notes history planning --json`
		cmd.Args = requireArgs("coordinator")
	}
	return cmd
}

// coordinatorNotesExpectation turns --expect into what the write sends: the
// time as it was read, or nil for none. It is required, since Minka takes no
// write without it and offers none that writes over whatever stands.
func coordinatorNotesExpectation(cmd *cobra.Command, expect, given string, atCoordinator bool) (*string, error) {
	show := boardPlace(given).notes("show")
	if atCoordinator {
		show = coordinatorPlace(given).notes("show")
	}
	switch {
	case !cmd.Flags().Changed("expect"):
		return nil, &Error{
			Code:    CodeUsage,
			Message: "say which notes the text may replace: give --expect",
			Hint:    show + " gives the updatedAt for --expect; --expect none is for a board without notes yet.",
		}
	case expect == expectNone:
		return nil, nil
	case !isATimeMinkaReads(expect):
		return nil, &Error{
			Code:    CodeUsage,
			Message: fmt.Sprintf("--expect takes the updatedAt of the notes as Minka gives it, such as 2026-12-06T10:15:02.123456Z, or none; %q is not", expect),
			Hint:    show + " gives the updatedAt to copy.",
		}
	}
	return &expect, nil
}

// sessionOfThisClaim is the name the Claude Code session of this command
// claimed the board with from this machine, as its claim noted it.
//
// It answers the name only for the claim of this very session and token. A
// session that another one took over from must not learn the name of its
// successor here: sent to Minka, that name would pass for the holder's, and
// the write of the displaced session would go through. For the same reason
// the entry of the board is never asked for the name.
func (a *app) sessionOfThisClaim(s *session, board string) (string, error) {
	claim := "minka boards coordinator claim " + board + " --session <name>"
	byHand := "Give the name your session claimed the board with as --session <name>, or claim the board first: " + claim + ". Do not take the name from minka boards coordinator show: it names whichever session holds the board now, which may have taken over from yours."
	claude := a.claudeSession()
	if claude == "" {
		return "", &Error{Code: CodeUsage, Message: "name the session that holds the board with --session: outside a Claude Code session no claim says which one this is, nothing was sent", Hint: byHand}
	}
	path, err := a.claimNotesPath()
	if err != nil {
		return "", &Error{Code: CodeUsage, Message: "name the session that holds the board with --session: the claims noted on this machine cannot be read, nothing was sent: " + err.Error(), Hint: byHand}
	}
	note, found, err := claimnote.For(path, s.key, board)
	switch {
	case err != nil:
		return "", &Error{Code: CodeUsage, Message: "name the session that holds the board with --session: the claims noted on this machine cannot be read, nothing was sent: " + err.Error(), Hint: byHand}
	case !found:
		return "", &Error{Code: CodeUsage, Message: "name the session that holds the board with --session: this machine has no claim of the board noted for this account, nothing was sent", Hint: byHand}
	case note.Session != claude:
		return "", &Error{
			Code:    CodeUsage,
			Message: "another Claude Code session has claimed the board from this machine since this one did, so the coordination notes are no longer this session's to write, nothing was sent",
			Hint:    "Read the notes with minka boards coordinator notes show " + board + " and say in the coordinator console what you would have written. Only where this session is to coordinate the board again, claim it: " + claim + ".",
		}
	case note.Reader != s.reader:
		return "", &Error{Code: CodeUsage, Message: "name the session that holds the board with --session: the claim noted on this machine was made with another token, nothing was sent", Hint: byHand}
	case note.Name == "":
		return "", &Error{Code: CodeUsage, Message: "name the session that holds the board with --session: the claim noted on this machine does not say under which name it was made, nothing was sent", Hint: byHand}
	}
	return note.Name, nil
}

// coordinatorNotesFailure adds to a refused write what an agent needs to
// merge: the notes as they stand, as the data of the error and printed for a
// person.
func (a *app) coordinatorNotesFailure(e *Error, err error, place consolePlace) *Error {
	current, conflict := notesInConflict(e, err)
	if !conflict {
		return e
	}
	e.Message = "the coordination notes were written since they were read, nothing was written"
	e.Data = current
	e.Hint = "Merge your text into the notes as they stand and send it again: " + place.notes("set") + " - --expect " + expectationOfCoordinatorNotes(current)
	e.Text = func(w io.Writer) {
		fmt.Fprintln(a.stderr, "The notes as they stand:")
		fmt.Fprintln(a.stderr)
		renderCoordinatorNotes(w, current)
		coordinatorNotesFooter(a.stderr, current)
	}
	return e
}

// coordinatorNotesRefusal classifies a failed request on the notes and names
// the way on. The notes hang on the console, so what the console refuses is
// told as the console tells it; only a host that knows no address of the
// notes is told as one without notes.
func coordinatorNotesRefusal(s *session, err error, place consolePlace) *Error {
	var apiErr *api.Error
	if !place.coordinator && errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound && apiErr.Body == nil {
		e := s.fail(err)
		e.Message = s.host + " does not know the coordination notes yet"
		e.Hint = coordinatorNotesUnknownHint
		return e
	}
	e := consoleRefusal(s, err, place)
	board, show := place.id, place.notes("show")
	switch e.APICode {
	case apiCodeCoordinatorNotesClaimMissing:
		e.Hint = "Nothing was written. Only the session that holds the board writes its coordination notes, under the name it claimed the board with. Where another session of your account took the board over, the notes are that session's to write: read them with " + show + ". Where your claim lapsed or was made under another name, claim the board and write again with that name: minka boards coordinator claim " + board + " --session <name>."
	case apiCodeCoordinatorNotesNotAllowed:
		e.Hint = "Nothing was written. Only an agent that coordinates the board writes its coordination notes; the person it acts for reads them: " + show + ". To tell the coordinator something, write into the console: " + place.console("write") + " <text|->."
	case apiCodeCoordinatorNotesEmpty:
		e.Hint = "Nothing was written. Empty notes are written only when asked for: give --allow-empty."
	case "coordinatorNotesTooLong":
		e.Hint = "Nothing was written. The notes take at most 100,000 characters. They say where the coordinator stands; what belongs to one card goes on the back of that card."
	case "coordinatorNotesHasControlCharacters":
		e.Hint = "Nothing was written. The notes take no control characters but tabs and line breaks. Remove them and send the text again."
	case "coordinatorNotesHasInvisibleCharacters":
		e.Hint = "Nothing was written. " + invisibleCharactersHint
	}
	return e
}

// renderCoordinatorNotes prints the notes as they are stored and nothing
// else; before the first version that is nothing at all.
func renderCoordinatorNotes(w io.Writer, notes api.CoordinatorNotes) {
	if notes.Body == "" {
		return
	}
	fmt.Fprintln(w, strings.TrimRight(notes.Body, "\n"))
}

// coordinatorNotesFooter says who wrote the notes last and what writes over
// them.
func coordinatorNotesFooter(w io.Writer, notes api.CoordinatorNotes) {
	if notes.UpdatedAt == nil {
		fmt.Fprintln(w, "No coordination notes yet. To write the first: --expect none")
		return
	}
	line, _ := visibleInATerminal(fmt.Sprintf("Last written by %s, %s.", writerOfNotes(notes), formatTime(*notes.UpdatedAt)))
	fmt.Fprintf(w, "\n%s To write over it: --expect %s\n", line, oneLine(*notes.UpdatedAt))
}

// writerOfNotes names who wrote a version, what they are and from which
// session, on one line whatever the names hold.
func writerOfNotes(notes api.CoordinatorNotes) string {
	return describeNotesWriter(notes.UpdatedBy, notes.Session)
}

func describeNotesWriter(writer *api.NotesWriter, session *string) string {
	name, kind := "somebody", ""
	if writer != nil {
		name, kind = oneLine(writer.Name), oneLine(writer.Kind)
	}
	var details []string
	if kind != "" {
		details = append(details, kind)
	}
	if session != nil && *session != "" {
		details = append(details, "session "+oneLine(*session))
	}
	if len(details) == 0 {
		return name
	}
	return name + " (" + strings.Join(details, ", ") + ")"
}

// renderCoordinatorNotesVersion prints a version as a line of the CLI about
// it and its text below, every line of the text indented, so that a text
// cannot pass for the line of another version.
func renderCoordinatorNotesVersion(w io.Writer, version api.CoordinatorNotes) {
	when := "at no time"
	if version.UpdatedAt != nil {
		when = formatTime(*version.UpdatedAt)
	}
	header, _ := visibleInATerminal(when + ", " + writerOfNotes(version))
	fmt.Fprintln(w, header)
	text, _ := visibleInATerminal(strings.TrimRight(version.Body, "\n"))
	if text == "" {
		fmt.Fprintln(w, "  (empty)")
		return
	}
	for _, line := range strings.Split(text, "\n") {
		fmt.Fprintf(w, "  %s\n", line)
	}
}

// expectationOfCoordinatorNotes is the value of --expect that writes over
// the notes.
func expectationOfCoordinatorNotes(notes api.CoordinatorNotes) string {
	if notes.UpdatedAt == nil {
		return expectNone
	}
	return *notes.UpdatedAt
}

func coordinatorNotesBreadcrumbs(place consolePlace, notes api.CoordinatorNotes) []Breadcrumb {
	writer := "only the session that holds the board"
	if place.coordinator {
		writer = "only the coordinator's agent while it holds a board"
	}
	return []Breadcrumb{
		{Action: "section", Cmd: place.notes("section set") + " <heading> -", Description: "Replace one section and leave the rest as it stands; the way for running updates"},
		{Action: "outline", Cmd: place.notes("show") + " --outline --json", Description: "Read the headings of the notes, with the size of each section"},
		{Action: "set", Cmd: place.notes("set") + " - --expect " + expectationOfCoordinatorNotes(notes), Description: "Replace the notes, unless they were written since; " + writer},
		{Action: "show", Cmd: place.notes("show") + " --json", Description: "Read the notes in force"},
		{Action: "history", Cmd: place.notes("history") + " --json", Description: "Read the versions that are kept"},
	}
}

// claimedNotes is what a claim says about the notes that stand on the board:
// a notice and the command that reads them, or nothing where there are none.
func claimedNotes(board string, notes *api.CoordinatorNotesSummary) (string, []Breadcrumb) {
	if notes == nil {
		return "", nil
	}
	show := "minka boards coordinator notes show " + board
	notice, _ := visibleInATerminal(fmt.Sprintf("the board has coordination notes, last written by %s, %s; read them before you go on: %s",
		describeNotesWriter(notes.UpdatedBy, notes.Session), formatTime(notes.UpdatedAt), show))
	return notice, []Breadcrumb{{Action: "notes", Cmd: show + " --json", Description: "Read the coordination notes the last session left"}}
}
