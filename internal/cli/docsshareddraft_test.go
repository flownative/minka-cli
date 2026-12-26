package cli

import (
	"strings"
	"testing"
)

const sharedDraftRefusal = "This document has unpublished changes, so nothing was written. Publish or discard the changes on the document’s page, then try again."

// Every write of a document's title or text meets changes waiting on its page
// as Minka's own refusal: its words as they are, exit 9 with the API code, no
// retry, and nothing written.
func TestAWriteOverAWaitingSharedDraftIsRefusedInMinkasWords(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	document := f.Document.ID
	f.Document.SetPictureKey(pictureInDocument(e, "stage.png").ID, "stage")
	earlier := listOfObjects(t, runOK(t, e, "docs", "versions", "list", document).Data)[0]["id"].(string)
	expectCode(t, e.run("", "docs", "edit", document, "--title", "Later", "--force"), ExitOK)
	e.server.DraftDocument(document, f.Bruno.ID)
	title, body := f.Document.Title, f.Document.Body

	for name, args := range map[string][]string{
		"docs edit --title":     {"docs", "edit", document, "--title", "Renamed", "--force"},
		"docs edit --body":      {"docs", "edit", document, "--body", "Other words", "--force", "--drop-attachments"},
		"docs versions restore": {"docs", "versions", "restore", document, earlier},
		"docs pictures replace": {"docs", "pictures", "replace", document, "stage", writeOtherPicture(t, 1)},
	} {
		t.Run(name, func(t *testing.T) {
			before := len(e.server.WritingRequests())
			env, r := e.runJSON("", args...)
			expectCode(t, r, ExitValidation)
			if env.Meta["apiCode"] != apiCodeSharedDraftWaiting || env.Retryable || env.Error != sharedDraftRefusal {
				t.Fatalf("apiCode %v, retryable %v, error %q", env.Meta["apiCode"], env.Retryable, env.Error)
			}
			if !strings.Contains(env.Hint, "minka docs show") {
				t.Fatalf("hint %q does not say where to see who saved the changes", env.Hint)
			}
			if writes := len(e.server.WritingRequests()) - before; writes != 1 {
				t.Fatalf("%d writing requests, want exactly one and no retry", writes)
			}
			if f.Document.Title != title || f.Document.Body != body {
				t.Fatal("something was written")
			}

			human := e.run("", append(args, "--styled")...)
			expectCode(t, human, ExitValidation)
			if !strings.Contains(human.stderr, sharedDraftRefusal) {
				t.Fatalf("Minka's words are not printed:\n%s", human.stderr)
			}
		})
	}

	// The place in the navigation is no write of the text.
	expectCode(t, e.run("", "docs", "edit", document, "--not-in-navigation"), ExitOK)
}

// docs show names changes waiting on the page, passes them through in --json,
// and says nothing where Minka names none.
func TestDocsShowNamesAWaitingSharedDraft(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	document := f.Document.ID

	if shown := e.run("", "docs", "show", document, "--styled"); strings.Contains(shown.stdout, "Unpublished") {
		t.Fatalf("a document without a draft names one:\n%s", shown.stdout)
	}
	read, _ := e.runJSON("", "docs", "show", document)
	if got, given := decode(t, read.Data)["sharedDraft"]; !given || got != nil {
		t.Fatalf("sharedDraft %v, given %v", got, given)
	}

	e.server.DraftDocument(document, f.Bruno.ID)
	shown := e.run("", "docs", "show", document, "--styled")
	if !strings.Contains(shown.stdout, "Unpublished changes: saved ") || !strings.Contains(shown.stdout, " by "+f.Bruno.Name+", title and body") {
		t.Fatalf("the waiting changes are not named:\n%s", shown.stdout)
	}
	read, _ = e.runJSON("", "docs", "show", document)
	draft, _ := decode(t, read.Data)["sharedDraft"].(map[string]any)
	savedBy, _ := draft["savedBy"].(map[string]any)
	if savedAt, _ := draft["savedAt"].(string); savedAt == "" || savedBy["id"] != f.Bruno.ID || savedBy["name"] != f.Bruno.Name {
		t.Fatalf("sharedDraft %v", draft)
	}
	if guest, given := draft["savedByGuest"]; !given || guest != nil {
		t.Fatalf("savedByGuest %v, given %v", guest, given)
	}

	// A person's name stays on the line as well.
	f.Bruno.Name = "Bruno\nLocked: yes"
	if shown := e.run("", "docs", "show", document, "--styled"); !strings.Contains(shown.stdout, " by Bruno Locked: yes, title and body") {
		t.Fatalf("a person's name leaves the line:\n%q", shown.stdout)
	}

	// Whoever may not edit the document now is told of no draft.
	e.server.LockDocument(document)
	if shown := e.run("", "docs", "show", document, "--styled"); strings.Contains(shown.stdout, "Unpublished") {
		t.Fatalf("a locked document names a draft:\n%s", shown.stdout)
	}
}

// A guest without an account is named as a guest. The name is a stranger's
// text: it stays on the line and makes no terminal act, while --json passes
// it through as Minka sent it.
func TestDocsShowNamesTheGuestWhoSavedASharedDraft(t *testing.T) {
	for name, names := range map[string]struct{ sent, printed string }{
		"a plain name":                     {"Mira", "Mira"},
		"a name a terminal would act on":   {"Mi\x1b[31mra\u202e", "Mi<U+001B>[31mra<U+202E>"},
		"a name that starts a line itself": {"Mira\nLocked: yes", "Mira Locked: yes"},
	} {
		t.Run(name, func(t *testing.T) {
			e := newTestEnv(t)
			document := e.fixture.Document.ID
			e.server.DraftDocumentAsGuest(document, names.sent)

			shown := e.run("", "docs", "show", document, "--styled")
			expectCode(t, shown, ExitOK)
			if !strings.Contains(shown.stdout, " by the guest "+names.printed+", title and body") {
				t.Fatalf("the guest is not named as one:\n%q", shown.stdout)
			}

			read, _ := e.runJSON("", "docs", "show", document)
			draft, _ := decode(t, read.Data)["sharedDraft"].(map[string]any)
			if savedBy, given := draft["savedBy"]; !given || savedBy != nil || draft["savedByGuest"] != names.sent {
				t.Fatalf("sharedDraft %v", draft)
			}
		})
	}
}
