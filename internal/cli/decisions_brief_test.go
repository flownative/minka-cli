package cli

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/flownative/minka-cli/internal/fakeapi"
)

func TestSeveralDecisionsAreShownInBriefByTheirIdentifiersAlone(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	f.Decisions.FormerPrefixes = []string{"E"}
	runOK(t, e, "decisions", "edit", "DEC-2", "--decided-by", f.Anke.ID, "--decided-by", "Board")
	runOK(t, e, "decisions", "supersede", "DEC-2", "--title", "We meet on Fridays", "--status", "holds", "--audience", "nobody")

	r := e.run("", "decisions", "show", "e-002", "DEC-03", "--brief")
	expectCode(t, r, ExitOK)
	want := "DEC-2 [" + "Superseded" + "] " + f.Decision.Title + "\n" +
		"Reason: Then everybody has time.\n" +
		"Decided by: " + f.Anke.Name + ", Board\n" +
		"Superseded by: DEC-5\n"
	if !strings.HasPrefix(r.stdout, want) {
		t.Fatalf("brief:\n%s\nwant it to start with:\n%s", r.stdout, want)
	}
	for _, line := range []string{"\nDEC-3 [" + "Proposed" + "] We buy a tent\n"} {
		if !strings.Contains(r.stdout, line) {
			t.Errorf("brief lacks %q:\n%s", line, r.stdout)
		}
	}
	for _, left := range []string{"http", f.Decision.ID, f.Anke.ID, "December", "Fine by me"} {
		if strings.Contains(r.stdout, left) {
			t.Errorf("brief carries %q:\n%s", left, r.stdout)
		}
	}

	r = e.run("", "decisions", "show", "DEC-2", "--brief", "--body")
	expectCode(t, r, ExitOK)
	if !strings.HasSuffix(r.stdout, "\nFrom **December** on.\n") {
		t.Errorf("--body leaves out the body:\n%s", r.stdout)
	}

	env := runOK(t, e, "decisions", "show", "DEC-2", "DEC-3", "--brief")
	if list := listOfObjects(t, env.Data); len(list) != 2 || list[0]["id"] != f.Decision.ID || list[1]["id"] != f.ProposedDecision.ID {
		t.Errorf("data %v", env.Data)
	}
}

func TestOneDecisionThatCannotBeReadShowsNoneOfThem(t *testing.T) {
	e := newTestEnv(t)

	r := e.run("", "decisions", "show", "DEC-2", "DEC-99", "--brief")
	expectCode(t, r, ExitNotFound)
	if r.stdout != "" {
		t.Errorf("stdout %q", r.stdout)
	}
	expectCode(t, e.run("", "decisions", "show", "DEC-2", "--body"), ExitUsage)
}

func TestASearchKeepsTheDecisionsOfItsToolOneLineEach(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	beside := fakeapi.NewDecisionsTool(f.Area.ID, "Other decisions")
	beside.Decisions = []*fakeapi.Decision{{ID: "0199aaaa-0000-7000-8000-000000000001", Title: "We sell the tent", ShortID: "OTH-1",
		StatusID: beside.StatusOfRole("holds").ID, CreatedAt: time.Now(), UpdatedAt: time.Now(), CreatorID: f.Anke.ID}}
	e.server.DecisionsTools = append(e.server.DecisionsTools, beside)
	runOK(t, e, "decisions", "comments", "create", "DEC-3", "A tent for forty people.")

	r := e.run("", "decisions", "search", f.Decisions.ID, "tent")
	expectCode(t, r, ExitOK)
	if want := "DEC-3 [" + "Proposed" + "] We buy a tent\n"; r.stdout != want {
		t.Errorf("search:\n%s\nwant:\n%s", r.stdout, want)
	}

	r = e.run("", "decisions", "search", f.Decisions.ID, "e", "--limit", "1")
	expectCode(t, r, ExitOK)
	if strings.Count(r.stdout, "\n") != 1 || !strings.Contains(r.stderr, "more decisions than the 1 shown") {
		t.Errorf("--limit 1:\n%s\n%s", r.stdout, r.stderr)
	}
	expectCode(t, e.run("", "decisions", "search", f.Decisions.ID), ExitUsage)
	expectCode(t, e.run("", "decisions", "search", f.Decisions.ID, "tent", "--limit", "101"), ExitUsage)
	expectCode(t, e.run("", "decisions", "search", f.Decisions.ID, "tent", "--limit", "100"), ExitOK)
}

// A line takes what the search tells, one request per page; a decision found by
// its comments alone is read for its status, and --json reads each one kept.
func TestASearchTellsTheDecisionsFromItsHits(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	unnumbered := &fakeapi.Decision{ID: "0199aaaa-0000-7000-8000-000000000002", Title: "We rent a tent first",
		StatusID: f.Decisions.StatusOfRole("holds").ID, CreatedAt: time.Now(), UpdatedAt: time.Now(), CreatorID: f.Anke.ID}
	f.Decisions.Decisions = append(f.Decisions.Decisions, unnumbered)
	runOK(t, e, "decisions", "comments", "create", "DEC-3", "A tent for forty people.")
	reads := func(since int) (searches, decisions int) {
		for _, r := range e.server.Requests()[since:] {
			switch {
			case r.Path == "/api/v1/search":
				searches++
			case strings.HasPrefix(r.Path, "/api/v1/decisions/"):
				decisions++
			}
		}
		return searches, decisions
	}

	sent := len(e.server.Requests())
	r := e.run("", "decisions", "search", f.Decisions.ID, "tent")
	expectCode(t, r, ExitOK)
	for _, line := range []string{"DEC-3 [Proposed] We buy a tent\n", unnumbered.ID + " [In force] We rent a tent first\n"} {
		if !strings.Contains(r.stdout, line) {
			t.Errorf("search lacks %q:\n%s", line, r.stdout)
		}
	}
	if searches, decisions := reads(sent); searches != 1 || decisions != 0 {
		t.Errorf("%d searches and %d decisions read, want one search alone", searches, decisions)
	}

	sent = len(e.server.Requests())
	r = e.run("", "decisions", "search", f.Decisions.ID, "forty")
	expectCode(t, r, ExitOK)
	if want := "DEC-3 [Proposed] We buy a tent\n"; r.stdout != want {
		t.Errorf("found by its comment:\n%s\nwant:\n%s", r.stdout, want)
	}
	if searches, decisions := reads(sent); searches != 1 || decisions != 1 {
		t.Errorf("%d searches and %d decisions read for a comment, want one each", searches, decisions)
	}

	sent = len(e.server.Requests())
	r = e.run("", "decisions", "search", f.Decisions.ID, "tent", "--json")
	expectCode(t, r, ExitOK)
	if !strings.Contains(r.stdout, `"statusSetBy"`) {
		t.Errorf("--json lacks the fields of a decision:\n%s", r.stdout)
	}
	if searches, decisions := reads(sent); searches != 1 || decisions != 2 {
		t.Errorf("%d searches and %d decisions read with --json, want one search and two decisions", searches, decisions)
	}
}

// A search that meets the deepest page Minka serves knows nothing of further
// decisions of its tool, and says so instead of naming more than were shown.
func TestASearchThatStopsAtTheDeepestPageSaysSo(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	beside := fakeapi.NewDecisionsTool(f.Area.ID, "Other decisions")
	for i := range 560 {
		beside.Decisions = append(beside.Decisions, &fakeapi.Decision{ID: fmt.Sprintf("0199aaaa-0000-7000-8000-%012d", i), Title: fmt.Sprintf("Tent %03d", i),
			StatusID: beside.StatusOfRole("holds").ID, CreatedAt: time.Now(), UpdatedAt: time.Now(), CreatorID: f.Anke.ID})
	}
	e.server.DecisionsTools = append(e.server.DecisionsTools, beside)

	r := e.run("", "decisions", "search", f.Decisions.ID, "tent")
	expectCode(t, r, ExitOK)
	if !strings.Contains(r.stderr, "deepest page Minka serves") || strings.Contains(r.stderr, "more decisions than") {
		t.Errorf("deepest page:\n%s\n%s", r.stdout, r.stderr)
	}
}
