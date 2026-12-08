// Package notesections reads and patches the "## " sections of a Markdown
// text, so that a writer changes one section and leaves every other one as
// it stood, byte for byte.
package notesections

import (
	"strings"
	"unicode/utf8"
)

const headingPrefix = "## "

// Section is one "## " heading and the lines below it, up to the next one.
type Section struct {
	Heading string // as written after "## ", white space around it trimmed
	raw     string // the heading line and everything up to the next heading
}

// Body is the text of the section without its heading line, blank lines
// around it trimmed.
func (s Section) Body() string {
	_, rest, _ := strings.Cut(s.raw, "\n")
	return trimBlankLines(rest)
}

// Chars counts the characters of Body, as Minka counts the notes.
func (s Section) Chars() int {
	return utf8.RuneCountInString(s.Body())
}

// Document is a text cut at its "## " headings. The preamble is what stands
// before the first heading.
type Document struct {
	Preamble string
	Sections []Section
}

// Parse cuts a text at the lines that start with "## ", outside fenced code
// blocks. Line breaks are read as "\n" only, as Minka stores them.
func Parse(text string) Document {
	var doc Document
	var current *strings.Builder
	preamble := &strings.Builder{}
	current = preamble
	var fence codeFence
	for _, line := range splitKeepingBreaks(text) {
		bare := strings.TrimRight(line, "\n")
		if !fence.step(bare) && isHeading(bare) {
			doc.flush(preamble, current)
			doc.Sections = append(doc.Sections, Section{Heading: headingOf(bare)})
			current = &strings.Builder{}
		}
		current.WriteString(line)
	}
	doc.flush(preamble, current)
	return doc
}

// Find returns the first section with the heading, compared after trimming.
func (d Document) Find(heading string) (Section, bool) {
	heading = strings.TrimSpace(heading)
	for _, section := range d.Sections {
		if section.Heading == heading {
			return section, true
		}
	}
	return Section{}, false
}

// String puts the text back together; a document nobody patched comes out as
// it was parsed.
func (d Document) String() string {
	var b strings.Builder
	b.WriteString(d.Preamble)
	for _, section := range d.Sections {
		b.WriteString(section.raw)
	}
	return b.String()
}

// Set replaces the body of the first section with the heading, or adds the
// section at the end where there is none. It reports whether it added it.
func (d Document) Set(heading, body string) (Document, bool) {
	heading = strings.TrimSpace(heading)
	sections := append([]Section(nil), d.Sections...)
	for i, section := range sections {
		if section.Heading != heading {
			continue
		}
		sections[i] = newSection(heading, body, i < len(sections)-1)
		return Document{Preamble: d.Preamble, Sections: sections}, false
	}
	preamble := d.Preamble
	if len(sections) == 0 {
		preamble = separated(preamble)
	} else {
		last := &sections[len(sections)-1]
		last.raw = separated(last.raw)
	}
	sections = append(sections, newSection(heading, body, false))
	return Document{Preamble: preamble, Sections: sections}, true
}

// Append adds lines to the end of the body of the section, which is created
// where there is none. keep above 0 then leaves only the last keep entries
// of the body (see Entries).
func (d Document) Append(heading, lines string, keep int) (Document, bool) {
	body := trimBlankLines(lines)
	if existing, found := d.Find(heading); found && existing.Body() != "" {
		body = existing.Body() + "\n" + body
	}
	if keep > 0 {
		lines := strings.Split(body, "\n")
		if starts := entryStarts(lines); len(starts) > keep {
			body = strings.Join(lines[starts[len(starts)-keep]:], "\n")
		}
	}
	return d.Set(heading, body)
}

// Entries cuts a body into its entries: every line that is neither blank nor
// indented starts one, such as "- item" or a line of text; indented and blank
// lines after it belong to it as its continuation, and so does a fenced code
// block with all its lines.
func Entries(body string) []string {
	lines := strings.Split(body, "\n")
	starts := entryStarts(lines)
	entries := make([]string, len(starts))
	for i, start := range starts {
		end := len(lines)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		entries[i] = strings.TrimRight(strings.Join(lines[start:end], "\n"), "\n ")
	}
	return entries
}

// entryStarts is the index of the first line of every entry; the first line
// starts one in any case.
func entryStarts(lines []string) []int {
	starts := []int{0}
	var fence codeFence
	for i, line := range lines {
		inFence := fence.step(line)
		if i > 0 && !inFence && strings.TrimSpace(line) != "" && line[0] != ' ' && line[0] != '\t' {
			starts = append(starts, i)
		}
	}
	return starts
}

// HasHeading tells whether a text holds a line that would start a section of
// its own.
func HasHeading(text string) bool {
	return len(Parse(text).Sections) > 0
}

// StripHeading drops a first line that repeats the heading, so that a section
// given with its heading line is taken as its body.
func StripHeading(heading, text string) string {
	trimmed := trimBlankLines(text)
	first, rest, _ := strings.Cut(trimmed, "\n")
	if isHeading(first) && headingOf(first) == strings.TrimSpace(heading) {
		return rest
	}
	return text
}

func (d *Document) flush(preamble, current *strings.Builder) {
	if current == preamble {
		d.Preamble = preamble.String()
		return
	}
	d.Sections[len(d.Sections)-1].raw = current.String()
}

func newSection(heading, body string, followed bool) Section {
	raw := headingPrefix + heading + "\n"
	if body = trimBlankLines(body); body != "" {
		raw += "\n" + body + "\n"
	}
	if followed {
		raw += "\n"
	}
	return Section{Heading: heading, raw: raw}
}

// separated ends a non-empty text with a blank line, for a heading to follow.
func separated(text string) string {
	if strings.TrimSpace(text) == "" {
		return ""
	}
	return strings.TrimRight(text, "\n") + "\n\n"
}

func isHeading(line string) bool {
	return strings.HasPrefix(line, headingPrefix) && strings.TrimSpace(line[len(headingPrefix):]) != ""
}

func headingOf(line string) string {
	return strings.TrimSpace(line[len(headingPrefix):])
}

// codeFence follows the fenced code blocks of a text line by line, as
// CommonMark opens and closes them.
type codeFence struct {
	char   byte
	length int
}

// step reads the next line and tells whether it belongs to a fenced block,
// its opening and closing lines included.
func (f *codeFence) step(line string) bool {
	char, length, rest := fenceRun(line)
	if f.length == 0 {
		if length == 0 || char == '`' && strings.ContainsRune(rest, '`') {
			return false
		}
		f.char, f.length = char, length
		return true
	}
	if char == f.char && length >= f.length && strings.Trim(rest, " \t") == "" {
		f.length = 0
	}
	return true
}

// fenceRun is the run of three or more backticks or tildes a line starts
// with, indented by three blanks at most, and what follows it.
func fenceRun(line string) (byte, int, string) {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > 3 || trimmed == "" || trimmed[0] != '`' && trimmed[0] != '~' {
		return 0, 0, ""
	}
	length := len(trimmed) - len(strings.TrimLeft(trimmed, trimmed[:1]))
	if length < 3 {
		return 0, 0, ""
	}
	return trimmed[0], length, trimmed[length:]
}

func splitKeepingBreaks(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func trimBlankLines(text string) string {
	lines := strings.Split(text, "\n")
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}
	for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}
