package cli

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func stdoutAsATerminal(a *app) { a.stdoutIsTerminal = func() bool { return true } }

func TestADecisionGoesIntoTheArchiveAndComesBack(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	listed := func() []string {
		ids := []string{}
		for _, decision := range listOfObjects(t, runOK(t, e, "decisions", "list", f.Decisions.ID).Data) {
			ids = append(ids, decision["id"].(string))
		}
		return ids
	}

	env := runOK(t, e, "decisions", "archive", "dec-2")
	if decode(t, env.Data)["archived"] != true || !f.Decision.Archived {
		t.Fatal("the answer does not say archived")
	}
	if crumb := crumbFor(t, env.Breadcrumbs, "unarchive"); crumb != "minka decisions unarchive "+f.Decision.ID {
		t.Fatalf("breadcrumb %q", crumb)
	}
	if slices.Contains(listed(), f.Decision.ID) {
		t.Fatal("an archived decision is listed")
	}
	env, r := e.runJSON("", "decisions", "archive", "DEC-2")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != apiCodeDecisionArchived || env.Hint != decisionArchivedAlreadyHint || strings.Contains(env.Hint, "unarchive") {
		t.Fatalf("apiCode %v, hint %q", env.Meta["apiCode"], env.Hint)
	}

	r = e.runWith(stdoutAsATerminal, "", "decisions", "unarchive", "DEC-2")
	expectCode(t, r, ExitOK)
	if want := "Brought decision DEC-2 " + f.Decision.Title + " back from the archive.\n" + e.server.URL + "/go/decision/DEC-2\n"; r.stdout != want {
		t.Fatalf("text %q, want %q", r.stdout, want)
	}
	if !slices.Contains(listed(), f.Decision.ID) {
		t.Fatal("the decision is not back on the list")
	}
	env, r = e.runJSON("", "decisions", "unarchive", "DEC-2")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != apiCodeDecisionNotArchived || !strings.Contains(env.Hint, "not in the archive") {
		t.Fatalf("apiCode %v, hint %q", env.Meta["apiCode"], env.Hint)
	}
}

func TestTheArchiveOfADecisionsToolIsListedTheOneArchivedLastFirst(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	runOK(t, e, "decisions", "archive", f.ProposedDecision.ID)

	env := runOK(t, e, "decisions", "list", f.Decisions.ID, "--archived")
	archive := listOfObjects(t, env.Data)
	if len(archive) != 2 || archive[0]["id"] != f.ProposedDecision.ID || archive[1]["id"] != f.ArchivedDecision.ID {
		t.Fatalf("archive %v, want the one archived now first", archive)
	}
	if by := archive[1]["archivedBy"].(map[string]any); by["id"] != f.Anke.ID || archive[1]["shortId"] != "DEC-1" {
		t.Fatalf("a line of the archive: %v", archive[1])
	}
	if env.Summary != "2 decisions in the archive" || crumbFor(t, env.Breadcrumbs, "unarchive") == "" {
		t.Fatalf("summary %q, breadcrumbs %v", env.Summary, env.Breadcrumbs)
	}

	// Minka notes no moment and nobody for some, and has not numbered others.
	f.ArchivedDecision.ArchivedAt, f.ArchivedDecision.ArchivedByID, f.ArchivedDecision.ShortID = time.Time{}, "", ""
	r := e.runWith(stdoutAsATerminal, "", "decisions", "list", f.Decisions.ID, "--archived")
	expectCode(t, r, ExitOK)
	if !strings.HasPrefix(r.stdout, "- DEC-3  "+f.ProposedDecision.ID+"  We buy a tent\n  archived ") ||
		!strings.HasSuffix(r.stdout, "\n- "+f.ArchivedDecision.ID+"  We met on Tuesdays\n") {
		t.Fatalf("text %q", r.stdout)
	}

	before := len(e.server.Requests())
	for _, flag := range []string{"--holds", "--status=all", "--label=Plain", "--set-by-agent"} {
		_, r := e.runJSON("", "decisions", "list", f.Decisions.ID, "--archived", flag)
		expectCode(t, r, ExitUsage)
	}
	if len(e.server.Requests()) != before {
		t.Fatal("a request went out")
	}
	env, r = e.runJSON("", "decisions", "list", f.OtherDecisions.ID, "--archived")
	expectCode(t, r, ExitNotFound)
	if env.Hint != decisionsToolNotFoundHint {
		t.Fatalf("hint %q", env.Hint)
	}
}

// The trash is not the archive: archiving a decision there names the trash,
// even in an archived area, and bringing one back does not find it at all.
func TestADecisionInTheTrashIsNamedAsSuchOnlyWhenItIsArchived(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	runOK(t, e, "decisions", "delete", f.Decision.ID)

	for _, areaArchived := range []bool{false, true} {
		f.Area.Archived = areaArchived
		env, r := e.runJSON("", "decisions", "archive", f.Decision.ID)
		expectCode(t, r, ExitValidation)
		if env.Meta["apiCode"] != apiCodeDecisionInTrash || !strings.Contains(env.Hint, "web") {
			t.Fatalf("apiCode %v, hint %q", env.Meta["apiCode"], env.Hint)
		}
	}
	f.Area.Archived = false
	_, r := e.runJSON("", "decisions", "archive", "DEC-2")
	expectCode(t, r, ExitNotFound)
	_, r = e.runJSON("", "decisions", "unarchive", f.Decision.ID)
	expectCode(t, r, ExitNotFound)

	asTheClient(e)
	env, r := e.runJSON("", "decisions", "archive", f.Decision.ID)
	expectCode(t, r, ExitNotFound)
	if env.Hint != decisionArchiveNotFoundHint {
		t.Fatalf("hint %q", env.Hint)
	}
}

func TestAClientArchivesOnlyTheirOwnDecisionAndBringsNoneBack(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	asTheClient(e)

	env, r := e.runJSON("", "decisions", "archive", "DEC-2")
	expectCode(t, r, ExitNotFound)
	if env.Hint != decisionArchiveNotFoundHint {
		t.Fatalf("hint %q", env.Hint)
	}
	f.Decision.CreatorID = f.Client.ID
	runOK(t, e, "decisions", "archive", "DEC-2")
	env, r = e.runJSON("", "decisions", "unarchive", "DEC-2")
	expectCode(t, r, ExitNotFound)
	if env.Hint != decisionUnarchiveNotFoundHint || !f.Decision.Archived {
		t.Fatalf("hint %q, archived %v", env.Hint, f.Decision.Archived)
	}
	// The other one in the archive is not shown to clients.
	if archive := listOfObjects(t, runOK(t, e, "decisions", "list", f.Decisions.ID, "--archived").Data); len(archive) != 1 || archive[0]["id"] != f.Decision.ID {
		t.Fatalf("archive %v", archive)
	}
}

// A Minka without the addresses answers with a page of its web, and neither
// the decision nor the tool is then at fault.
func TestTheArchiveOfDecisionsAgainstAMinkaWithoutItSaysSo(t *testing.T) {
	e := newTestEnv(t)
	e.server.KnowsNoDecisionArchive = true
	for _, args := range [][]string{
		{"decisions", "archive", "DEC-2"},
		{"decisions", "unarchive", "DEC-1"},
		{"decisions", "list", e.fixture.Decisions.ID, "--archived"},
	} {
		env, r := e.runJSON("", args...)
		expectCode(t, r, ExitNotFound)
		if !strings.Contains(env.Error, "cannot archive decisions") || !strings.HasPrefix(env.Hint, olderMinkaHint(archivingDecisions)) {
			t.Errorf("%v: error %q, hint %q", args, env.Error, env.Hint)
		}
	}
}
