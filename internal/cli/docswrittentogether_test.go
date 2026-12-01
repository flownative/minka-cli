package cli

import (
	"strings"
	"testing"
)

// A title refused while the document is written together on its page is no
// document written over: the refusal says so, is retryable, and gives no
// advice that would send a body and end the co-editing, nor an expectation
// that would only meet the same refusal.
func TestATitleRefusedWhileWrittenTogetherIsToBeSentAgainLater(t *testing.T) {
	for name, extra := range map[string][]string{
		"with --force":                     {"--force"},
		"with the updatedAt as it stands":  nil,
		"with the place in the navigation": {"--force", "--not-in-navigation"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newTestEnv(t)
			document := e.fixture.DocumentInFolder
			read, _ := e.runJSON("", "docs", "show", document.ID)
			updatedAt := decode(t, read.Data)["updatedAt"].(string)
			if extra == nil {
				extra = []string{"--expect", updatedAt}
			}
			e.server.CoEditDocument(document.ID)

			env, r := e.runJSON("", append([]string{"docs", "edit", document.ID, "--title", "Renamed"}, extra...)...)
			expectCode(t, r, ExitValidation)
			if env.Meta["apiCode"] != apiCodeDocumentChanged || !env.Retryable {
				t.Fatalf("apiCode %v, retryable %v", env.Meta["apiCode"], env.Retryable)
			}
			if !strings.Contains(env.Error, "written together") || strings.Contains(env.Error, "written over") {
				t.Fatalf("error %q", env.Error)
			}
			if strings.Contains(env.Error, "navigation") != (len(extra) == 2 && extra[1] == "--not-in-navigation") {
				t.Fatalf("error %q does not say what stays as it was", env.Error)
			}
			for _, advice := range []string{"--body", "--expect", "Merge", "merge"} {
				if strings.Contains(env.Hint, advice) {
					t.Fatalf("hint %q advises %s", env.Hint, advice)
				}
			}
			if !strings.Contains(env.Hint, "again later") {
				t.Fatalf("hint %q does not say to try again later", env.Hint)
			}
			if decode(t, env.Data)["title"] != document.Title || document.Title == "Renamed" || document.OutOfNavigation {
				t.Fatal("the refusal does not hand over the document as it stands, or something was written")
			}

			human := e.run("", append([]string{"docs", "edit", document.ID, "--title", "Renamed", "--styled"}, extra...)...)
			if !strings.Contains(human.stderr, "as it stands") || !strings.Contains(human.stdout, document.Title) {
				t.Fatalf("the document as it stands is not printed:\n%s\n%s", human.stderr, human.stdout)
			}
		})
	}
}

// A stale expectation over a title may be either refusal; it names both and
// what tells them apart, and is no retry of the same command.
func TestATitleWithAStaleExpectationNamesBothRefusals(t *testing.T) {
	e := newTestEnv(t)
	document := e.fixture.DocumentInFolder
	read, _ := e.runJSON("", "docs", "show", document.ID)
	stale := decode(t, read.Data)["updatedAt"].(string)
	expectCode(t, e.run("", "docs", "edit", document.ID, "--title", "Meanwhile", "--force"), ExitOK)

	env, r := e.runJSON("", "docs", "edit", document.ID, "--title", "Renamed", "--expect", stale)
	expectCode(t, r, ExitValidation)
	current := decode(t, env.Data)["updatedAt"].(string)
	if env.Retryable || !strings.Contains(env.Error, "written over") || !strings.Contains(env.Error, "written together") {
		t.Fatalf("error %q, retryable %v", env.Error, env.Retryable)
	}
	if !strings.Contains(env.Hint, "--expect "+current) || strings.Contains(env.Hint, "Merge") {
		t.Fatalf("hint %q", env.Hint)
	}
	if strings.Contains(env.Error, "navigation") {
		t.Fatalf("error %q names a navigation that was not sent", env.Error)
	}

	env, r = e.runJSON("", "docs", "edit", document.ID, "--title", "Renamed", "--expect", stale, "--not-in-navigation")
	expectCode(t, r, ExitValidation)
	if !strings.Contains(env.Error, "the place in the navigation") || document.OutOfNavigation {
		t.Fatalf("error %q does not say the navigation stayed as it was", env.Error)
	}
}

// A body is not held back by the co-editing, and its refusal stays the one of
// a document written over: merge, and send it again at the new updatedAt.
func TestABodyRefusedStaysADocumentWrittenOver(t *testing.T) {
	e := newTestEnv(t)
	document := e.fixture.DocumentInFolder
	read, _ := e.runJSON("", "docs", "show", document.ID)
	stale := decode(t, read.Data)["updatedAt"].(string)
	e.server.CoEditDocument(document.ID)
	expectCode(t, e.run("", "docs", "edit", document.ID, "--body", "Typed over", "--force"), ExitOK)
	if document.CoEditing != nil {
		t.Fatal("a written body left the co-editing standing")
	}

	e.server.CoEditDocument(document.ID)
	env, r := e.runJSON("", "docs", "edit", document.ID, "--body", "Later still", "--expect", stale)
	expectCode(t, r, ExitValidation)
	current := decode(t, env.Data)["updatedAt"].(string)
	if env.Retryable || env.Error != "the document was written over since it was read, nothing was written" {
		t.Fatalf("error %q, retryable %v", env.Error, env.Retryable)
	}
	if env.Hint != "Merge your change into the document as it stands and send it again with --expect "+current+"." {
		t.Fatalf("hint %q", env.Hint)
	}

	// The text that stands alone is no write: it goes through and keeps
	// the co-editing, also where its last step was never saved.
	e.server.LeaveACoEditingStepUnsaved(document.ID)
	expectCode(t, e.run("", "docs", "edit", document.ID, "--body", document.Body, "--body-format", "html", "--force"), ExitOK)
	if document.CoEditing == nil {
		t.Fatal("the text that stands ended the co-editing")
	}
}

// A new title with the text that stands is held back like a title alone. With
// --force or an --expect the document still stands at, it is the co-editing:
// retryable, the way past a step never saved named, and no advice that would
// send a different text, merge or guard anew.
func TestATitleWithTheTextThatStandsIsToBeSentAgainLater(t *testing.T) {
	for name, extra := range map[string][]string{
		"with --force":                    {"--force"},
		"with the updatedAt as it stands": nil,
	} {
		t.Run(name, func(t *testing.T) {
			e := newTestEnv(t)
			document := e.fixture.DocumentInFolder
			read, _ := e.runJSON("", "docs", "show", document.ID)
			updatedAt := decode(t, read.Data)["updatedAt"].(string)
			appURL := decode(t, read.Data)["appUrl"].(string)
			if extra == nil {
				extra = []string{"--expect", updatedAt}
			}
			e.server.LeaveACoEditingStepUnsaved(document.ID)

			env, r := e.runJSON("", append([]string{"docs", "edit", document.ID, "--title", "Renamed", "--body", document.Body, "--body-format", "html"}, extra...)...)
			expectCode(t, r, ExitValidation)
			if env.Meta["apiCode"] != apiCodeDocumentChanged || !env.Retryable {
				t.Fatalf("apiCode %v, retryable %v", env.Meta["apiCode"], env.Retryable)
			}
			if env.Error != "the document is being written together on its page; nothing was written, the title and the body stay as they were" {
				t.Fatalf("error %q", env.Error)
			}
			for _, advice := range []string{"--body", "--expect", "Merge", "merge"} {
				if strings.Contains(env.Hint, advice) {
					t.Fatalf("hint %q advises %s", env.Hint, advice)
				}
			}
			for _, says := range []string{"again later", "never have been saved", appURL + ") and save", "reset the co-editing", "Never send a different text"} {
				if !strings.Contains(env.Hint, says) {
					t.Fatalf("hint %q does not say %q", env.Hint, says)
				}
			}
			if document.Title == "Renamed" || document.CoEditing == nil {
				t.Fatal("the refusal wrote the title or ended the co-editing")
			}
		})
	}
}

// A stale expectation over a title and a body may be either refusal: merge,
// and know that the text that stands may meet the co-editing again.
func TestATitleAndABodyWithAStaleExpectationNameBothRefusals(t *testing.T) {
	e := newTestEnv(t)
	document := e.fixture.DocumentInFolder
	read, _ := e.runJSON("", "docs", "show", document.ID)
	stale := decode(t, read.Data)["updatedAt"].(string)
	expectCode(t, e.run("", "docs", "edit", document.ID, "--title", "Meanwhile", "--force"), ExitOK)
	e.server.CoEditDocument(document.ID)

	env, r := e.runJSON("", "docs", "edit", document.ID, "--title", "Renamed", "--body", document.Body, "--body-format", "html", "--expect", stale, "--not-in-navigation")
	expectCode(t, r, ExitValidation)
	current := decode(t, env.Data)["updatedAt"].(string)
	if env.Retryable || env.Error != "the document was written over since it was read, or is being written together on its page; nothing was written, the title, the body and the place in the navigation stay as they were" {
		t.Fatalf("error %q, retryable %v", env.Error, env.Retryable)
	}
	for _, says := range []string{"If the body is your own change, merge it", "ends the co-editing", "If only the title is your change, send it with the text as it stands and --expect " + current, "refused again", "never send a different text"} {
		if !strings.Contains(env.Hint, says) {
			t.Fatalf("hint %q does not say %q", env.Hint, says)
		}
	}
}
