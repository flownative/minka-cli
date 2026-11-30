package fakeapi

import (
	"net/http"
	"testing"
)

// While a document is written together on its page, a new title without a
// body is refused with the document as it stands, guarded or not, and the
// navigation sent with it stays unwritten. The refusal comes after the title,
// the archive and the lock, and after the text that stands already.
func TestATitleWaitsWhileTheDocumentIsWrittenTogether(t *testing.T) {
	s, f := New(t)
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
		if document.Title != title || document.OutOfNavigation || timestamp(document.UpdatedAt) != updatedAt || !document.WrittenTogether {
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
	if !document.WrittenTogether || document.OutOfNavigation {
		t.Fatal("a request that wrote no text ended the co-editing, or left the navigation unwritten")
	}

	document.Archived = true
	orderSteps(t, s, []orderStep{{"in the archive", f.Token, http.MethodPatch, path, `{"title":"New"}`, "422 documentArchived"}})
	document.Archived = false
	s.LockDocument(document.ID)
	document.WrittenTogether = true
	orderSteps(t, s, []orderStep{{"locked", f.Token, http.MethodPatch, path, `{"title":"New"}`, "422 documentLocked"}})
	document.Lock = nil

	// A body is not held back: it writes and ends the co-editing.
	if got, answer := answerTo(t, s, f.Token, http.MethodPatch, path, `{"title":"New","body":"<p>Typed over.</p>"}`); got != "200" || answer["title"] != "New" {
		t.Fatalf("a body: %s %v", got, answer)
	}
	if document.WrittenTogether {
		t.Fatal("a written body left the co-editing standing")
	}
	if got, _ := answerTo(t, s, f.Token, http.MethodPatch, path, `{"title":"Newer"}`); got != "200" || document.Title != "Newer" {
		t.Fatalf("a title once nobody writes together: %s", got)
	}
}

// A restored version writes its text past the co-editing and ends it. One that
// says what the document says writes nothing and leaves it standing.
func TestARestoredVersionEndsTheCoEditingOnlyWhereItWrites(t *testing.T) {
	s, f := New(t)
	document := f.DocumentInFolder
	path := "/api/v1/documents/" + document.ID
	if got, _ := answerTo(t, s, f.Token, http.MethodPatch, path, `{"title":"Second"}`); got != "200" {
		t.Fatalf("a second version: %s", got)
	}
	versions := document.versions()
	first, newest := versions[0].ID, versions[len(versions)-1].ID
	s.CoEditDocument(document.ID)

	if got, _ := answerTo(t, s, f.Token, http.MethodPost, path+"/versions/"+newest+"/restore", ""); got != "200" || !document.WrittenTogether {
		t.Fatalf("the text that stands: %s, written together %v", got, document.WrittenTogether)
	}
	if got, _ := answerTo(t, s, f.Token, http.MethodPost, path+"/versions/"+first+"/restore", ""); got != "200" || document.WrittenTogether {
		t.Fatalf("an earlier text: %s, written together %v", got, document.WrittenTogether)
	}
}

// A lock writes past the co-editing on the page and ends it.
func TestALockEndsTheCoEditing(t *testing.T) {
	s, f := New(t)
	s.CoEditDocument(f.DocumentInFolder.ID)
	s.LockDocument(f.DocumentInFolder.ID)
	if f.DocumentInFolder.WrittenTogether {
		t.Fatal("a lock left the co-editing standing")
	}
}
