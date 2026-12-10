package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func TestIdentifiersAreEscapedInThePath(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.EscapedPath())
		writeMinkasNotFound(w)
	}))
	defer server.Close()
	client := New(server.URL, "minka_pat_x", "")

	_, _ = client.Card(context.Background(), "../me")
	_, _ = client.Board(context.Background(), "a/b")
	_, _ = client.Boards(context.Background(), "x?y")
	_ = client.UnassignCard(context.Background(), "c/d", "../e")
	_, _ = client.People(context.Background(), "p/q")
	_, _ = client.AddStep(context.Background(), "s/t", "x")
	_ = client.DeleteStep(context.Background(), "c", "../s")
	_, _ = client.Messages(context.Background(), "x/y", MessagesQuery{})
	_ = client.DeleteMessage(context.Background(), "c", "../m")
	_ = client.Unsubscribe(context.Background(), "c", "../p")
	_ = client.DeleteComment(context.Background(), "c", "../k")
	_, _ = client.RestoreCard(context.Background(), "../x")
	_, _ = client.StartConversation(context.Background(), "../p")
	_, _ = client.UploadToConversation(context.Background(), "../c", "plan.png", "image/png", strings.NewReader("x"), 1)
	_, _ = client.ConversationPeople(context.Background(), "../p")
	_, _ = client.Trash(context.Background(), "p/t")
	_, _ = client.UploadToArea(context.Background(), "p/q", "../plan.png", "image/png", strings.NewReader("x"), 1)
	_, _ = client.NextCard(context.Background(), "../b")
	_, _ = client.KeyDocumentPicture(context.Background(), "d", "guide/stage.png", "", "stage.png")
	_, _ = client.ReplaceDocumentPicture(context.Background(), "../d", "a/b?c", "stage.png", "image/png", 2, strings.NewReader("x"), 1)

	want := []string{
		"/api/v1/cards/..%2Fme",
		"/api/v1/boards/a%2Fb",
		"/api/v1/areas/x%3Fy/boards",
		"/api/v1/cards/c%2Fd/assignees/..%2Fe",
		"/api/v1/areas/p%2Fq/people",
		"/api/v1/cards/s%2Ft/steps",
		"/api/v1/cards/c/steps/..%2Fs",
		"/api/v1/chats/x%2Fy/messages",
		"/api/v1/chats/c/messages/..%2Fm",
		"/api/v1/cards/c/subscribers/..%2Fp",
		"/api/v1/cards/c/comments/..%2Fk",
		"/api/v1/cards/..%2Fx/restore",
		"/api/v1/messages/with/..%2Fp",
		"/api/v1/messages/..%2Fc/uploads",
		"/api/v1/messages/..%2Fp/people",
		"/api/v1/areas/p%2Ft/trash",
		"/api/v1/areas/p%2Fq/uploads",
		"/api/v1/boards/..%2Fb/next-card",
		"/api/v1/documents/d/pictures/guide%2Fstage.png",
		"/api/v1/documents/..%2Fd/pictures/a%2Fb%3Fc/replacement",
	}
	if !slices.Equal(paths, want) {
		t.Errorf("paths\n got: %q\nwant: %q", paths, want)
	}
}

func TestErrorsNameTheMethodOfTheRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	client := New(server.URL, "minka_pat_x", "")

	_, err := client.WriteComment(context.Background(), "c", "hi")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Method != http.MethodPost || apiErr.Code != "serverError" {
		t.Errorf("got %#v", err)
	}

	server.Close()
	_, err = client.Me(context.Background())
	var networkErr *NetworkError
	if !errors.As(err, &networkErr) || networkErr.Method != http.MethodGet {
		t.Errorf("got %#v", err)
	}
}

func TestAnEmptyAnswerIsASuccess(t *testing.T) {
	var method, path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path = r.Method, r.URL.EscapedPath()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	if err := New(server.URL, "minka_pat_x", "").DeleteCard(context.Background(), "a/b"); err != nil {
		t.Errorf("got %v", err)
	}
	if method != http.MethodDelete || path != "/api/v1/cards/a%2Fb" {
		t.Errorf("request %s %s", method, path)
	}
}

// Nothing released is the body null, which is no card and no failure.
func TestTheNextCardIsNilWhereNothingIsReleased(t *testing.T) {
	answer := "null"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		_, _ = io.WriteString(w, answer)
	}))
	defer server.Close()
	client := New(server.URL, "minka_pat_x", "")

	next, err := client.NextCard(context.Background(), "b")
	if err != nil || next.Value != nil || string(next.Raw) != "null" {
		t.Errorf("null: %v, %v, %s", err, next.Value, next.Raw)
	}
	answer = `{"id":"c","title":"Next","column":{"title":"Ready"}}`
	next, err = client.NextCard(context.Background(), "b")
	if err != nil || next.Value == nil || next.Value.ID != "c" || next.Value.Column.Title != "Ready" {
		t.Errorf("a card: %v, %+v", err, next.Value)
	}
}

// What rides in the query is escaped, so that a slash or an ampersand of its
// own does not start something else: the name of a file, the content of a
// reaction.
func TestWhatRidesInTheQueryIsEscaped(t *testing.T) {
	var queries []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A read that carries no query is the one before the first file.
		if r.Method != http.MethodGet {
			queries = append(queries, r.URL.RawQuery)
		}
		writeMinkasNotFound(w)
	}))
	defer server.Close()
	client := New(server.URL, "minka_pat_x", "")

	for _, filename := range []string{"../plan.png", "a b&limit=1.png"} {
		_, _ = client.UploadToArea(context.Background(), "p", filename, "image/png", strings.NewReader("x"), 1)
	}
	_ = client.UnreactFromComment(context.Background(), "c", "k", "a b&x=1")
	_ = client.UnreactFromMessage(context.Background(), "c", "m", "👍&x=1")

	want := []string{
		"filename=..%2Fplan.png", "filename=a+b%26limit%3D1.png",
		"content=a+b%26x%3D1", "content=%F0%9F%91%8D%26x%3D1",
	}
	if !slices.Equal(queries, want) {
		t.Errorf("queries\n got: %q\nwant: %q", queries, want)
	}
}

// The bytes of a file may come from a store of their own, and the token must
// not travel there: the store knows nothing of Minka's tokens, and one that
// arrives is a secret in a log that does not belong to it.
func TestTheTokenStaysBehindWhereTheBytesComeFromSomewhereElse(t *testing.T) {
	var sentToTheStore http.Header
	store := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sentToTheStore = r.Header.Clone()
		_, _ = io.WriteString(w, "the bytes")
	}))
	defer store.Close()

	minka := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, store.URL+"/signed", http.StatusFound)
	}))
	defer minka.Close()

	client := New(minka.URL, "minka_pat_x", "")
	client.downloads.Transport = store.Client().Transport

	bytes, err := client.FileBytes(context.Background(), "b", "original")
	if err != nil {
		t.Fatalf("got %v", err)
	}
	defer bytes.Body.Close()

	if got := sentToTheStore.Get("Authorization"); got != "" {
		t.Errorf("the store was sent %q", got)
	}
	content, _ := io.ReadAll(bytes.Body)
	if string(content) != "the bytes" {
		t.Errorf("content %q", content)
	}
}

// Within the host that was signed in to the token belongs on the request, so
// a redirect that stays there carries it.
func TestTheTokenTravelsOnWithinTheHostSignedInTo(t *testing.T) {
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization"))
		if r.URL.Path != "/elsewhere" {
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
			return
		}
		_, _ = io.WriteString(w, "the bytes")
	}))
	defer server.Close()

	bytes, err := New(server.URL, "minka_pat_x", "").FileBytes(context.Background(), "b", "original")
	if err != nil {
		t.Fatalf("got %v", err)
	}
	defer bytes.Body.Close()

	if len(seen) != 2 || seen[0] != "Bearer minka_pat_x" || seen[1] != "Bearer minka_pat_x" {
		t.Errorf("authorization headers %q", seen)
	}
}

// A refused redirect is a refusal and not a failure of the network: trying
// again leads to the same address.
func TestTheBytesAreNotFetchedFromAnAddressThatIsNotHttps(t *testing.T) {
	asked := 0
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked++ }))
	defer elsewhere.Close()

	minka := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL+"/signed?signature=secret", http.StatusFound)
	}))
	defer minka.Close()

	_, err := New(minka.URL, "minka_pat_x", "").FileBytes(context.Background(), "b", "original")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != CodeRedirectRefused {
		t.Fatalf("got %#v", err)
	}
	// The status is the one the answer carried, not a zero that would read
	// like no server having said anything.
	if apiErr.StatusCode != http.StatusFound {
		t.Errorf("status %d, want the %d that sent us on", apiErr.StatusCode, http.StatusFound)
	}
	// An address of a store is signed, and what signs it is a secret while it
	// lasts, so the refusal names the host and nothing else of it.
	for _, secret := range []string{"signed", "signature"} {
		if strings.Contains(apiErr.Message, secret) {
			t.Errorf("the refusal repeats the address: %q", apiErr.Message)
		}
	}
	if asked != 0 {
		t.Errorf("%d requests to an address that is not https", asked)
	}
}

// An answer may spell the host it sends us to differently from the way it was
// signed in to, and the two are still the same address: the token belongs on
// that request, and taking it off would turn a download into a 401. What only
// looks like it belongs is another host and keeps nothing.
func TestTheHostSignedInToIsRecognisedHoweverItIsSpelled(t *testing.T) {
	client := New("https://minka.example.com", "minka_pat_x", "")

	for _, address := range []string{
		"https://minka.example.com/api/v1/uploads/b/original",
		"https://MINKA.Example.com/x",
		"https://minka.example.com:443/x",
	} {
		if !client.isTheHostSignedInTo(mustParse(t, address)) {
			t.Errorf("%s is the host signed in to and was taken for another", address)
		}
	}

	for _, address := range []string{
		"http://minka.example.com/x",        // the same name, in the clear
		"https://files.minka.example.com/x", // a host below ours is not ours
		"https://minka.example.com:8443/x",
		"https://minka.example.com.example.net/x",
	} {
		if client.isTheHostSignedInTo(mustParse(t, address)) {
			t.Errorf("%s is another host and was taken for ours", address)
		}
	}
}

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// A client with a redirect check of its own gets none of Go's, so the number
// of hops is counted here or not at all. The server gives up sending people on
// long before a client without a limit would, so the test says how many hops
// were taken and does not wait for a timeout to say it.
func TestTheBytesFollowAtMostFiveRedirects(t *testing.T) {
	hops := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hops++; hops > maxRedirects+3 {
			_, _ = io.WriteString(w, "the bytes")
			return
		}
		http.Redirect(w, r, "/again", http.StatusFound)
	}))
	defer server.Close()

	_, err := New(server.URL, "minka_pat_x", "").FileBytes(context.Background(), "b", "original")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.Code != "redirectRefused" {
		t.Fatalf("got %#v after %d hops", err, hops)
	}
	if hops > maxRedirects+1 {
		t.Errorf("%d hops, want no more than %d", hops, maxRedirects+1)
	}
}
