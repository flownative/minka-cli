package fakeapi

import (
	"net/http"
	"testing"
	"time"
)

// While a document is written together on its page, a new title without a
// body is refused with the document as it stands, guarded or not, and the
// navigation sent with it stays unwritten. The refusal comes after the title,
// the archive and the lock, and after the text that stands already.
func TestATitleWaitsWhileTheDocumentIsWrittenTogether(t *testing.T) {
	s, f := newSpeakingArea(t)
	withTokens(s, f)
	document := f.DocumentInFolder
	path := "/api/v1/documents/" + document.ID
	title, updatedAt := document.Title, timestamp(document.UpdatedAt)
	s.CoEditDocument(document.ID)

	for _, body := range []string{
		`{"title":"New"}`,
		`{"title":"New","inNavigation":false}`,
		`{"title":"New","expectedUpdatedAt":"` + updatedAt + `"}`,
		`{"title":"New","expectedUpdatedAt":"2020-01-01T00:00:00.000000Z"}`,
	} {
		got, answer := answerTo(t, s, f.Token, http.MethodPatch, path, body)
		current, _ := answer["document"].(map[string]any)
		if got != "409 documentChanged" || current["title"] != title || current["updatedAt"] != updatedAt {
			t.Fatalf("%s: %s %v", body, got, answer)
		}
		if document.Title != title || document.OutOfNavigation || timestamp(document.UpdatedAt) != updatedAt || document.CoEditing == nil {
			t.Fatalf("%s: a refused title wrote something", body)
		}
	}

	orderSteps(t, s, []orderStep{
		{"an empty title", f.Token, http.MethodPatch, path, `{"title":""}`, "422 documentTitleMissing"},
		{"the title that stands", f.Token, http.MethodPatch, path, `{"title":"` + title + `"}`, "200"},
		{"no title", f.Token, http.MethodPatch, path, `{"title":null,"expectedUpdatedAt":"2020-01-01T00:00:00.000000Z"}`, "200"},
		{"the navigation alone", f.Token, http.MethodPatch, path, `{"inNavigation":false}`, "200"},
		{"the navigation with the title that stands", f.Token, http.MethodPatch, path, `{"title":"` + title + `","inNavigation":true}`, "200"},
	})
	if document.CoEditing == nil || document.OutOfNavigation {
		t.Fatal("a request that wrote no text ended the co-editing, or left the navigation unwritten")
	}

	document.Archived = true
	orderSteps(t, s, []orderStep{{"in the archive", f.Token, http.MethodPatch, path, `{"title":"New"}`, "422 documentArchived"}})
	document.Archived = false
	s.LockDocument(document.ID)
	s.CoEditDocument(document.ID)
	orderSteps(t, s, []orderStep{{"locked", f.Token, http.MethodPatch, path, `{"title":"New"}`, "422 documentLocked"}})
	document.Lock = nil

	// A body is not held back: it writes and ends the co-editing.
	if got, answer := answerTo(t, s, f.Token, http.MethodPatch, path, `{"title":"New","body":"<p>Typed over.</p>"}`); got != "200" || answer["title"] != "New" {
		t.Fatalf("a body: %s %v", got, answer)
	}
	if document.CoEditing != nil {
		t.Fatal("a written body left the co-editing standing")
	}
	if got, _ := answerTo(t, s, f.Token, http.MethodPatch, path, `{"title":"Newer"}`); got != "200" || document.Title != "Newer" {
		t.Fatalf("a title once nobody writes together: %s", got)
	}
}

// A restored version writes its text past the co-editing and ends it. One that
// says what the document says writes nothing and leaves it standing.
func TestARestoredVersionEndsTheCoEditingOnlyWhereItWrites(t *testing.T) {
	s, f := newSpeakingArea(t)
	document := f.DocumentInFolder
	path := "/api/v1/documents/" + document.ID
	if got, _ := answerTo(t, s, f.Token, http.MethodPatch, path, `{"title":"Second"}`); got != "200" {
		t.Fatalf("a second version: %s", got)
	}
	versions := document.versions()
	first, newest := versions[0].ID, versions[len(versions)-1].ID
	s.CoEditDocument(document.ID)

	if got, _ := answerTo(t, s, f.Token, http.MethodPost, path+"/versions/"+newest+"/restore", ""); got != "200" || document.CoEditing == nil {
		t.Fatalf("the text that stands: %s, written together %v", got, document.CoEditing != nil)
	}
	if got, _ := answerTo(t, s, f.Token, http.MethodPost, path+"/versions/"+first+"/restore", ""); got != "200" || document.CoEditing != nil {
		t.Fatalf("an earlier text: %s, written together %v", got, document.CoEditing != nil)
	}
}

// A lock writes past the co-editing on the page and ends it.
func TestALockEndsTheCoEditing(t *testing.T) {
	s, f := newSpeakingArea(t)
	s.CoEditDocument(f.DocumentInFolder.ID)
	s.LockDocument(f.DocumentInFolder.ID)
	if f.DocumentInFolder.CoEditing != nil {
		t.Fatal("a lock left the co-editing standing")
	}
}

// A body the server keeps as the text that stands counts as not named: with a
// new title it waits while the document is written together, guarded or not,
// and ends nothing. A different body is not held back and ends it.
func TestATitleWithTheTextThatStandsWaitsWhileWrittenTogether(t *testing.T) {
	s, f := newSpeakingArea(t)
	withTokens(s, f)
	document := f.DocumentInFolder
	path := "/api/v1/documents/" + document.ID
	title, updatedAt := document.Title, timestamp(document.UpdatedAt)
	s.CoEditDocument(document.ID)

	for _, body := range []string{
		`{"title":"New","body":"<p>Four hundred.</p>"}`,
		`{"title":"New","body":"  <p>Four hundred.</p>\n"}`,
		`{"title":"New","body":"<p>Four hundred.</p>","expectedUpdatedAt":"` + updatedAt + `"}`,
	} {
		got, answer := answerTo(t, s, f.Token, http.MethodPatch, path, body)
		current, _ := answer["document"].(map[string]any)
		if got != "409 documentChanged" || current["title"] != title {
			t.Fatalf("%s: %s %v", body, got, answer)
		}
		if document.Title != title || document.CoEditing == nil {
			t.Fatalf("%s: a refused title wrote something or ended the co-editing", body)
		}
	}
	orderSteps(t, s, []orderStep{
		{"the text alone", f.Token, http.MethodPatch, path, `{"body":"<p>Four hundred.</p>","expectedUpdatedAt":"2020-01-01T00:00:00.000000Z"}`, "200"},
		{"the title and the text that stand", f.Token, http.MethodPatch, path, `{"title":"` + title + `","body":"<p>Four hundred.</p>"}`, "200"},
	})
	if document.CoEditing == nil {
		t.Fatal("the text that stands ended the co-editing")
	}

	if got, answer := answerTo(t, s, f.Token, http.MethodPatch, path, `{"title":"New","body":"<p>Five hundred.</p>"}`); got != "200" || answer["title"] != "New" {
		t.Fatalf("a different body: %s %v", got, answer)
	}
	if document.CoEditing != nil {
		t.Fatal("a different body left the co-editing standing")
	}
}

// A step on the page holds a title back for a while. One never saved holds it
// back however long nobody types, until a different text ends the co-editing.
func TestAStepNeverSavedHoldsTheTitleBackUntilTheTextChanges(t *testing.T) {
	s, f := newSpeakingArea(t)
	withTokens(s, f)
	document := f.DocumentInFolder
	path := "/api/v1/documents/" + document.ID
	began := s.now

	s.CoEditDocument(document.ID)
	s.SetNow(began.Add(coEditingKeepsOthersOut - time.Second))
	orderSteps(t, s, []orderStep{{"within the window", f.Token, http.MethodPatch, path, `{"title":"New"}`, "409 documentChanged"}})
	s.SetNow(began.Add(coEditingKeepsOthersOut))
	orderSteps(t, s, []orderStep{{"after the window", f.Token, http.MethodPatch, path, `{"title":"New"}`, "200"}})
	if document.CoEditing != nil {
		t.Fatal("a title taken after the window left the co-editing standing")
	}

	s.LeaveACoEditingStepUnsaved(document.ID)
	s.SetNow(s.now.Add(24 * time.Hour))
	orderSteps(t, s, []orderStep{
		{"a title alone", f.Token, http.MethodPatch, path, `{"title":"Newer"}`, "409 documentChanged"},
		{"a title with the text that stands", f.Token, http.MethodPatch, path, `{"title":"Newer","body":"<p>Four hundred.</p>"}`, "409 documentChanged"},
		{"a different text", f.Token, http.MethodPatch, path, `{"body":"<p>Five hundred.</p>"}`, "200"},
		{"a title once the text changed", f.Token, http.MethodPatch, path, `{"title":"Newer"}`, "200"},
	})
}
