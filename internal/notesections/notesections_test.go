package notesections

import (
	"reflect"
	"testing"
)

const notes = "Board notes\n\n## Running\n\n- MNK-1 with Bruno\n\n## Done\n\n- MNK-2\n- MNK-3\n  merged\n\n```\n## not a heading\n```\n\n## Next\n\nMNK-4\n"

func TestASectionRunsToTheNextHeadingOutsideCodeFences(t *testing.T) {
	doc := Parse(notes)
	if doc.Preamble != "Board notes\n\n" {
		t.Errorf("preamble %q", doc.Preamble)
	}
	var headings []string
	for _, section := range doc.Sections {
		headings = append(headings, section.Heading)
	}
	if !reflect.DeepEqual(headings, []string{"Running", "Done", "Next"}) {
		t.Fatalf("headings %q", headings)
	}
	done, _ := doc.Find(" Done ")
	if done.Body() != "- MNK-2\n- MNK-3\n  merged\n\n```\n## not a heading\n```" {
		t.Errorf("body %q", done.Body())
	}
	if doc.String() != notes {
		t.Errorf("a parsed text does not come back as it was: %q", doc.String())
	}
	if _, found := doc.Find("Missing"); found {
		t.Error("found a heading that is not there")
	}
}

func TestAFenceClosesOnlyWithItsOwnCharacterAtItsLengthOrLonger(t *testing.T) {
	for _, text := range []string{
		"````\n## x\n```\n## y\n````",
		"~~~\n## x\n```\n## y\n~~~~ \n",
		"```\n## x\n``` not a close\n## y\n```",
		"   ```go\n## x\n```",
	} {
		if doc := Parse(text); len(doc.Sections) != 0 {
			t.Errorf("%q: sections inside the fence: %+v", text, doc.Sections)
		}
	}
	if doc := Parse("``` a ` b\n## x\n"); len(doc.Sections) != 1 {
		t.Error("a backtick run with a backtick after it opened a fence")
	}
	if doc := Parse("    ```\n## x\n"); len(doc.Sections) != 1 {
		t.Error("a run indented by four blanks opened a fence")
	}
}

func TestSetReplacesOneSectionAndLeavesTheOthersAsTheyStood(t *testing.T) {
	doc, added := Parse(notes).Set("Running", "\n- MNK-5 with Clara\n\n")
	if added {
		t.Error("a section that is there was added")
	}
	want := "Board notes\n\n## Running\n\n- MNK-5 with Clara\n\n## Done\n\n- MNK-2\n- MNK-3\n  merged\n\n```\n## not a heading\n```\n\n## Next\n\nMNK-4\n"
	if doc.String() != want {
		t.Errorf("got %q", doc.String())
	}

	doc, _ = Parse(notes).Set("Next", "MNK-6")
	if got := doc.String(); got != notes[:len(notes)-len("MNK-4\n")]+"MNK-6\n" {
		t.Errorf("the last section: %q", got)
	}
}

func TestSetAddsAMissingSectionAtTheEnd(t *testing.T) {
	for _, tc := range []struct{ text, want string }{
		{notes, notes + "\n## Pitfalls\n\nnone\n"},
		{"## A\n\nx", "## A\n\nx\n\n## Pitfalls\n\nnone\n"},
		{"Only a preamble\n", "Only a preamble\n\n## Pitfalls\n\nnone\n"},
		{"", "## Pitfalls\n\nnone\n"},
	} {
		doc, added := Parse(tc.text).Set("Pitfalls", "none")
		if !added || doc.String() != tc.want {
			t.Errorf("%q: added %v, got %q", tc.text, added, doc.String())
		}
	}
}

func TestAppendKeepsTheLastEntries(t *testing.T) {
	doc, _ := Parse(notes).Append("Done", "- MNK-7\n", 0)
	done, _ := doc.Find("Done")
	if done.Body() != "- MNK-2\n- MNK-3\n  merged\n\n```\n## not a heading\n```\n- MNK-7" {
		t.Errorf("appended: %q", done.Body())
	}

	doc, _ = Parse("## Done\n\n- a\n- b\n  more of b\n\n- c\n\n## Next\n\nx\n").Append("Done", "- d\n- e", 3)
	if want := "## Done\n\n- c\n- d\n- e\n\n## Next\n\nx\n"; doc.String() != want {
		t.Errorf("kept: %q", doc.String())
	}

	doc, _ = Parse("## Done\n\n- a\n- b\n  more of b\n").Append("Done", "- c", 2)
	if want := "## Done\n\n- b\n  more of b\n- c\n"; doc.String() != want {
		t.Errorf("a continuation line goes with its entry: %q", doc.String())
	}

	doc, _ = Parse("## Done\n\n- a\n\n- b\n\n- c\n").Append("Done", "- d", 3)
	if want := "## Done\n\n- b\n\n- c\n- d\n"; doc.String() != want {
		t.Errorf("blank lines between the entries kept stay: %q", doc.String())
	}

	doc, _ = Parse("## Done\n\n- a\n- b\n```\n- inside\n\n~~~\n```\n- c\n").Append("Done", "- d", 3)
	if want := "## Done\n\n- b\n```\n- inside\n\n~~~\n```\n- c\n- d\n"; doc.String() != want {
		t.Errorf("a fenced block goes with the entry before it: %q", doc.String())
	}

	doc, added := Parse("## Running\n\nx\n").Append("Done", "- a", 5)
	if !added || doc.String() != "## Running\n\nx\n\n## Done\n\n- a\n" {
		t.Errorf("a missing section: %q", doc.String())
	}
}

func TestEntriesStartAtEveryLineThatIsNeitherBlankNorIndented(t *testing.T) {
	got := Entries("Done today:\n- a\n  wrapped\n\n- b\n* c\n1. d")
	want := []string{"Done today:", "- a\n  wrapped", "- b", "* c", "1. d"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("entries %q", got)
	}
	got = Entries("```\nx\n```\n- a\n~~~\ny\n~~~")
	if want := []string{"```\nx\n```", "- a\n~~~\ny\n~~~"}; !reflect.DeepEqual(got, want) {
		t.Errorf("entries with fences %q", got)
	}
}

func TestAHeadingLineInTheNewTextIsRecognised(t *testing.T) {
	if StripHeading("Done", "## Done\n\n- a\n") != "\n- a" {
		t.Errorf("stripped %q", StripHeading("Done", "## Done\n\n- a\n"))
	}
	if StripHeading("Done", "## Other\n- a") != "## Other\n- a" {
		t.Error("another heading was stripped")
	}
	if !HasHeading("- a\n## Other\n") || HasHeading("- a\n### Small\n```\n## code\n```") {
		t.Error("HasHeading")
	}
}
