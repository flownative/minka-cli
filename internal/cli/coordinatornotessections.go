package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/flownative/minka-cli/internal/api"
	"github.com/flownative/minka-cli/internal/notesections"
	"github.com/spf13/cobra"
)

const (
	defaultNotesSizeLimit = 8000
	// sectionWriteAttempts bounds the writes of one section command: the
	// first and the ones after other sections were written meanwhile.
	sectionWriteAttempts = 3
)

// notesSectionsHelp says how the notes are cut into sections and why a
// running update goes through them.
const notesSectionsHelp = `A section is a "## " heading and the lines below it, up to the next "## "
heading or the end; what stands before the first heading is the preamble.
Headings are compared as written, white space around them trimmed; where
two are alike, the first counts. Lines in fenced code blocks start none.

For running updates write one section at a time with "minka boards
coordinator notes section set" or "section append", and read one with "notes
show --section" or the headings with "notes show --outline": neither sends
nor prints the rest of the notes. Read the notes whole when you take the
board over.`

// notesWritten is what a write answers: never the text, which the writer has.
type notesWritten struct {
	UpdatedAt *string `json:"updatedAt"`
	Section   string  `json:"section,omitempty"`
	Chars     int     `json:"chars"`
}

type notesSectionShown struct {
	Heading   string  `json:"heading"`
	Body      string  `json:"body"`
	Chars     int     `json:"chars"`
	UpdatedAt *string `json:"updatedAt"`
}

type notesOutline struct {
	UpdatedAt     *string               `json:"updatedAt"`
	Chars         int                   `json:"chars"`
	PreambleChars int                   `json:"preambleChars"`
	Sections      []notesOutlineSection `json:"sections"`
}

type notesOutlineSection struct {
	Heading string `json:"heading"`
	Chars   int    `json:"chars"`
}

func (a *app) newCoordinatorNotesSectionCmd(atCoordinator bool) *cobra.Command {
	cmd := group("section", "Replace or extend one section of the coordination notes",
		a.newNotesSectionWriteCmd(false, atCoordinator),
		a.newNotesSectionWriteCmd(true, atCoordinator),
	)
	cmd.Long = notesSectionsHelp
	return cmd
}

func (a *app) newNotesSectionWriteCmd(appending, atCoordinator bool) *cobra.Command {
	var session string
	var allowEmpty bool
	var keep, sizeLimit int

	cmd := &cobra.Command{
		Use:   "set <boardId> <heading> <text|-> [--session <name>] [--allow-empty]",
		Short: "Replace one section of the coordination notes, or add it at the end",
		Long: `Replaces the body of the section under the "## " heading with the text, and
leaves the preamble and every other section as it stands; give - to read the
text from stdin. A section that is not there is added at the end. A first
line that repeats the heading is dropped; any other "## " line is refused,
since it would start a section of its own. An empty text is refused unless
--allow-empty says that the section is meant to be empty.

` + sectionWriteHelp,
		Example: `  minka boards coordinator notes section set 0199... "Running" - --session planning --json < running.md`,
	}
	if appending {
		cmd.Use = "append <boardId> <heading> <text|-> [--session <name>] [--keep <n>]"
		cmd.Short = "Add lines to one section of the coordination notes"
		cmd.Long = `Adds the text at the end of the body of the section under the "## " heading,
and leaves the preamble and every other section as it stands; give - to read
the text from stdin. A section that is not there is added at the end.

--keep <n> then leaves only the last n entries of the section. Every line
that is neither blank nor indented starts an entry, a list item ("- …",
"* …", "1. …") as well as a line of text; the indented and blank lines after
it belong to it, and so does a fenced code block. The cut entries go with
their blank lines, the blank lines between the entries kept stay.

` + sectionWriteHelp
		cmd.Example = `  echo "- MNK-12 merged" | minka boards coordinator notes section append 0199... "Done" - --keep 10 --session planning --json`
	}
	cmd.Args = requireArgs("boardId", "heading", "text")
	if atCoordinator {
		cmd.Use = strings.Replace(strings.Replace(cmd.Use, "<boardId>", "<coordinator>", 1), " [--session <name>]", "", 1)
		cmd.Example = strings.ReplaceAll(strings.ReplaceAll(cmd.Example, "minka boards coordinator notes", "minka coordinators notes"), "0199... ", "planning ")
		cmd.Example = strings.ReplaceAll(cmd.Example, " --session planning", "")
		cmd.Long += "\n\nAt a coordinator there is no --session: its own agent writes the notes while it holds a board."
		cmd.Args = requireArgs("coordinator", "heading", "text")
	}
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		heading := strings.TrimSpace(args[1])
		if heading == "" || strings.Contains(heading, "\n") {
			return usageErrorf(cmd, "the heading is the text after \"## \" on one line, not %q", args[1])
		}
		if keep < 0 {
			return usageErrorf(cmd, "--keep takes a number of entries, 0 or more (0 = no limit), not %d", keep)
		}
		named := cmd.Flags().Changed("session")
		if err := checkNotesSession(cmd, named, session); err != nil {
			return err
		}
		text, err := a.readValue("the section", args[2])
		if err != nil {
			return err
		}
		text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(notesections.StripHeading(heading, text))
		if notesections.HasHeading(text) {
			return &Error{Code: CodeUsage, Message: "the text holds a \"## \" heading, which would start a section of its own, nothing was sent", Hint: "Write one section per command, or use \"### \" for a heading inside the section."}
		}
		if strings.TrimSpace(text) == "" && (appending || !allowEmpty) {
			hint := "A section that was not meant to be empty would lose its text. Where it is meant, give --allow-empty; where the text came from a file or a command, check that it is there."
			if appending {
				hint = "Give the lines to add."
			}
			return &Error{Code: CodeUsage, Message: "the text is empty, nothing was sent", Hint: hint}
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
		patch := func(doc notesections.Document) (notesections.Document, bool) {
			if appending {
				return doc.Append(heading, text, keep)
			}
			return doc.Set(heading, text)
		}
		written, added, err := a.writeNotesSection(s, place, heading, session, patch)
		if err != nil {
			return err
		}
		section, _ := notesections.Parse(written.Value.Body).Find(heading)
		verb := "Replaced"
		switch {
		case added:
			verb = "Added"
		case appending:
			verb = "Extended"
		}
		summary := fmt.Sprintf("%s the section %q of the coordination notes, %s", verb, heading, plural(section.Chars(), "character", "characters"))
		return a.ok(success{
			data:        notesWritten{UpdatedAt: written.Value.UpdatedAt, Section: heading, Chars: section.Chars()},
			summary:     summary,
			notices:     notesSizeNotices(written.Value.Body, sizeLimit),
			breadcrumbs: coordinatorNotesBreadcrumbs(place, written.Value),
			text: func(w io.Writer) {
				line, _ := visibleInATerminal(summary)
				fmt.Fprintf(w, "%s.\n", line)
			},
		})
	}

	flags := cmd.Flags()
	if !atCoordinator {
		flags.StringVar(&session, "session", "", "The name the board was claimed with (default: the one of this Claude Code session's claim)")
	}
	if appending {
		flags.IntVar(&keep, "keep", 0, "Leave only the last n entries of the section")
	} else {
		flags.BoolVar(&allowEmpty, "allow-empty", false, "Leave the section with its heading alone")
	}
	addNotesSizeLimitFlag(cmd, &sizeLimit)
	return cmd
}

const sectionWriteHelp = `No --expect: the command reads the notes, changes the one section and writes
them over the version it read. Where somebody wrote the notes meanwhile, it
looks at the section again: unchanged, the change goes onto the notes as
they stand now and is written again; changed, nothing is written, the
command exits with 9 (meta.apiCode coordinatorNotesChanged) and hands over
the section as it stands, as data and as text. Merge into it and send again.
After three writes over other sections it stops the same way and says that
the notes kept changing elsewhere; the section is as read, send it again.

The answer holds updatedAt, the heading and the characters of the section,
never the notes. Where the notes are longer than --size-limit afterwards, a
notice names their largest sections.

Only the session that holds the board writes, as with "notes set": --session
names it, or the claim this Claude Code session noted on this machine.

` + notesSectionsHelp

// writeNotesSection reads the notes, patches them and writes them over the
// version read. Where the notes were written meanwhile and the section is
// still as it was read, the patch goes onto them again.
func (a *app) writeNotesSection(s *session, place consolePlace, heading, session string, patch func(notesections.Document) (notesections.Document, bool)) (api.Result[api.CoordinatorNotes], bool, error) {
	read, err := s.client.CoordinatorNotes(a.ctx, place.at)
	if err != nil {
		return api.Result[api.CoordinatorNotes]{}, false, coordinatorNotesRefusal(s, err, place)
	}
	base := read.Value
	before, wasThere := notesections.Parse(base.Body).Find(heading)
	for attempt := 1; ; attempt++ {
		patched, added := patch(notesections.Parse(base.Body))
		written, err := s.client.WriteCoordinatorNotes(a.ctx, place.at, api.CoordinatorNotesWrite{
			Body: patched.String(), ExpectedUpdatedAt: base.UpdatedAt, Session: session,
		})
		if err == nil {
			return written, added, nil
		}
		refusal := coordinatorNotesRefusal(s, err, place)
		current, conflict := notesInConflict(refusal, err)
		if !conflict {
			return written, false, refusal
		}
		now, isThere := notesections.Parse(current.Body).Find(heading)
		sectionChanged := isThere != wasThere || now.Body() != before.Body()
		if sectionChanged || attempt == sectionWriteAttempts {
			return written, false, a.sectionConflict(refusal, place, heading, current, now, isThere, sectionChanged)
		}
		base = current
	}
}

// notesInConflict is the notes a 409 hands over as they stand.
func notesInConflict(refusal *Error, err error) (api.CoordinatorNotes, bool) {
	var apiErr *api.Error
	if refusal.APICode != apiCodeCoordinatorNotesChanged || !errors.As(err, &apiErr) || apiErr.StatusCode != http.StatusConflict {
		return api.CoordinatorNotes{}, false
	}
	var body struct {
		Notes *api.CoordinatorNotes `json:"notes"`
	}
	if json.Unmarshal(apiErr.Body, &body) != nil || body.Notes == nil {
		return api.CoordinatorNotes{}, false
	}
	return *body.Notes, true
}

// sectionConflict hands over the section as it stands, for the writer to
// merge into.
func (a *app) sectionConflict(e *Error, place consolePlace, heading string, current api.CoordinatorNotes, section notesections.Section, found, sectionChanged bool) *Error {
	e.Data = notesSectionShown{Heading: heading, Body: section.Body(), Chars: section.Chars(), UpdatedAt: current.UpdatedAt}
	e.Hint = "Merge your text into the section as it stands and send it again: " + place.notes("section set") + " " + shellQuoted(heading) + " -"
	switch {
	case !sectionChanged:
		e.Message = fmt.Sprintf("the coordination notes kept changing elsewhere while the section %q was written, %d tries, nothing was written", heading, sectionWriteAttempts)
		e.Hint = "The section is as it was read; send the command again."
	case !found:
		e.Message = fmt.Sprintf("the section %q of the coordination notes was removed since it was read, nothing was written", heading)
	default:
		e.Message = fmt.Sprintf("the section %q of the coordination notes was written since it was read, nothing was written", heading)
	}
	e.Text = func(w io.Writer) {
		fmt.Fprintln(a.stderr, "The section as it stands:")
		fmt.Fprintln(a.stderr)
		if body := section.Body(); body != "" {
			fmt.Fprintln(w, body)
		}
	}
	return e
}

// notesSizeNotices warns where the notes outgrow the limit, naming the
// sections to shorten first.
func notesSizeNotices(body string, limit int) []string {
	chars := utf8.RuneCountInString(body)
	if limit <= 0 || chars <= limit {
		return nil
	}
	sections := slices.Clone(notesections.Parse(body).Sections)
	slices.SortStableFunc(sections, func(x, y notesections.Section) int { return y.Chars() - x.Chars() })
	var largest []string
	for _, section := range sections[:min(3, len(sections))] {
		largest = append(largest, fmt.Sprintf("%q (%d)", section.Heading, section.Chars()))
	}
	notice := fmt.Sprintf("the coordination notes hold %d characters, more than %d", chars, limit)
	if len(largest) > 0 {
		notice += "; the largest sections: " + strings.Join(largest, ", ")
	}
	notice += ". Shorten them: drop what no longer holds with notes section set, keep lists short with section append --keep"
	line, _ := visibleInATerminal(notice)
	return []string{line}
}

func addNotesSizeLimitFlag(cmd *cobra.Command, limit *int) {
	cmd.Flags().IntVar(limit, "size-limit", defaultNotesSizeLimit, "Characters of the notes above which a notice names their largest sections; 0 for none")
}

// checkNotesSession checks a session named by hand before anything is read.
func checkNotesSession(cmd *cobra.Command, named bool, session string) error {
	if named && !isABoardSession(session) {
		return usageErrorf(cmd, "--session takes the name the board was claimed with, 1 to %d characters, none of them a control or format character, not %q", maxCoordinatorSession, session)
	}
	return nil
}

// showNotesPart answers one section of the notes, or their outline.
func (a *app) showNotesPart(place consolePlace, heading string, outline bool, notes api.CoordinatorNotes) error {
	doc := notesections.Parse(notes.Body)
	if outline {
		data := notesOutline{UpdatedAt: notes.UpdatedAt, Chars: utf8.RuneCountInString(notes.Body), PreambleChars: utf8.RuneCountInString(strings.TrimSpace(doc.Preamble)), Sections: []notesOutlineSection{}}
		for _, section := range doc.Sections {
			data.Sections = append(data.Sections, notesOutlineSection{Heading: section.Heading, Chars: section.Chars()})
		}
		return a.ok(success{
			data:        data,
			summary:     plural(len(data.Sections), "section", "sections") + " in the coordination notes, " + plural(data.Chars, "character", "characters"),
			breadcrumbs: coordinatorNotesBreadcrumbs(place, notes),
			text: func(w io.Writer) {
				if data.PreambleChars > 0 {
					fmt.Fprintf(w, "(preamble)  %d\n", data.PreambleChars)
				}
				for _, section := range data.Sections {
					line, _ := visibleInATerminal(fmt.Sprintf("## %s  %d", section.Heading, section.Chars))
					fmt.Fprintln(w, line)
				}
				coordinatorNotesFooter(a.stderr, notes)
			},
		})
	}
	section, found := doc.Find(heading)
	if !found {
		return &Error{
			Code:    CodeNotFound,
			Message: fmt.Sprintf("the coordination notes have no section %q", strings.TrimSpace(heading)),
			Hint:    place.notes("show") + " --outline lists the headings; notes section set adds a section.",
		}
	}
	return a.ok(success{
		data:        notesSectionShown{Heading: section.Heading, Body: section.Body(), Chars: section.Chars(), UpdatedAt: notes.UpdatedAt},
		summary:     fmt.Sprintf("The section %q of the coordination notes", section.Heading),
		breadcrumbs: coordinatorNotesBreadcrumbs(place, notes),
		text: func(w io.Writer) {
			if body := section.Body(); body != "" {
				fmt.Fprintln(w, body)
			}
			coordinatorNotesFooter(a.stderr, notes)
		},
	})
}

// shellQuoted quotes a word for a command line to copy.
func shellQuoted(word string) string {
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}
