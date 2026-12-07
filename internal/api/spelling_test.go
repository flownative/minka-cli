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

const minkasNotFound = `{"error":{"code":"notFound","message":"There is nothing at this address."}}`

func writeMinkasNotFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusNotFound)
	_, _ = io.WriteString(w, minkasNotFound)
}

func writeNoAddress(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html")
	w.WriteHeader(http.StatusNotFound)
	_, _ = io.WriteString(w, "<html><body>Not found</body></html>")
}

// formerMinka knows the areas at their former addresses alone. It records
// every request and what a handler was handed.
type formerMinka struct {
	*httptest.Server
	asked   []string // method and address of every request
	handled []string // the bodies that reached a handler
	answer  func(w http.ResponseWriter, r *http.Request)
}

func newFormerMinka(t *testing.T) *formerMinka {
	m := &formerMinka{}
	m.answer = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[]`)
	}
	m.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.asked = append(m.asked, r.Method+" "+r.URL.RequestURI())
		if !strings.HasPrefix(r.URL.Path, "/api/v1/projects") {
			writeNoAddress(w)
			return
		}
		body, _ := io.ReadAll(r.Body)
		m.handled = append(m.handled, string(body))
		m.answer(w, r)
	}))
	t.Cleanup(m.Close)
	return m
}

// A host that has no address of the areas is asked at the former one, once,
// and from then on at the former ones at once.
func TestAHostOfTheFormerSpellingIsAskedAtItsAddresses(t *testing.T) {
	minka := newFormerMinka(t)
	client := New(minka.URL, "minka_pat_x", "")

	if _, err := client.Areas(context.Background(), false); err != nil {
		t.Fatalf("the areas of a former Minka: %v", err)
	}
	if _, err := client.Boards(context.Background(), "a1"); err != nil {
		t.Fatalf("the boards of a former Minka: %v", err)
	}
	if _, err := client.Areas(context.Background(), true); err != nil {
		t.Fatalf("the archived areas of a former Minka: %v", err)
	}
	want := []string{"GET /api/v1/areas", "GET /api/v1/projects", "GET /api/v1/projects/a1/boards", "GET /api/v1/projects?status=archived"}
	if !slices.Equal(minka.asked, want) {
		t.Errorf("asked %q\n want %q", minka.asked, want)
	}
}

// Minka's own "not found" is the answer of a handler: it is never asked a
// second time, and says nothing about the spelling of the host.
func TestMinkasOwnNotFoundIsNotAskedAgain(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path)
		writeMinkasNotFound(w)
	}))
	defer server.Close()
	client := New(server.URL, "minka_pat_x", "")

	_, err := client.Boards(context.Background(), "a1")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Body == nil {
		t.Fatalf("answered %v", err)
	}
	_, _ = client.AddAreaMember(context.Background(), "a1", "p1")
	if want := []string{"GET /api/v1/areas/a1/boards", "POST /api/v1/areas/a1/people"}; !slices.Equal(asked, want) {
		t.Errorf("asked %q, want %q", asked, want)
	}
}

// A write that met no address ran nowhere, so asking at the former address
// hands it to a handler exactly once, with its body whole.
func TestAWriteReachesAFormerMinkaExactlyOnce(t *testing.T) {
	minka := newFormerMinka(t)
	minka.answer = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"p1","name":"Anke"}`)
	}
	client := New(minka.URL, "minka_pat_x", "")

	answer, err := client.AddAreaMember(context.Background(), "a1", "p1")
	if err != nil || answer.StatusCode != http.StatusCreated {
		t.Fatalf("answered %v, %v", answer.StatusCode, err)
	}
	if want := []string{`{"personId":"p1"}`}; !slices.Equal(minka.handled, want) {
		t.Errorf("a handler was handed %q, want %q", minka.handled, want)
	}
	if want := []string{"POST /api/v1/areas/a1/people", "POST /api/v1/projects/a1/people"}; !slices.Equal(minka.asked, want) {
		t.Errorf("asked %q, want %q", minka.asked, want)
	}
}

// onceOnly are bytes that can be read a single time, as a file is while it
// is sent, and that say when somebody starts over.
type onceOnly struct {
	t    *testing.T
	left io.Reader
	done bool
}

func (o *onceOnly) Read(p []byte) (int, error) {
	if o.done {
		o.t.Error("the bytes were read again after their end")
	}
	n, err := o.left.Read(p)
	o.done = err == io.EOF
	return n, err
}

// The bytes of a file are read while they are sent, so they go out exactly
// once. Where the spelling of the host is not known yet, a read of the areas
// settles it before the first byte leaves, and settles it for every file
// after.
func TestAFileGoesOutOnceToAHostOfTheFormerSpelling(t *testing.T) {
	minka := newFormerMinka(t)
	minka.answer = func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, `[]`)
			return
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"id":"b1"}`)
	}
	client := New(minka.URL, "minka_pat_x", "")

	// Large enough that a server which answers before reading leaves the
	// transport in the middle of the file.
	const size = 8 << 20
	file := &onceOnly{t: t, left: io.LimitReader(zeros{}, size)}
	if _, err := client.UploadToArea(context.Background(), "a1", "plan.bin", "application/octet-stream", file, size); err != nil {
		t.Fatalf("the upload: %v", err)
	}
	second := &onceOnly{t: t, left: strings.NewReader("the second plan")}
	if _, err := client.UploadToArea(context.Background(), "a1", "second.txt", "text/plain", second, 15); err != nil {
		t.Fatalf("the second upload: %v", err)
	}

	want := []string{
		"GET /api/v1/areas", "GET /api/v1/projects",
		"POST /api/v1/projects/a1/uploads?filename=plan.bin",
		"POST /api/v1/projects/a1/uploads?filename=second.txt",
	}
	if !slices.Equal(minka.asked, want) {
		t.Errorf("asked %q\n want %q", minka.asked, want)
	}
	if len(minka.handled) != 3 || len(minka.handled[1]) != size || minka.handled[2] != "the second plan" {
		t.Errorf("the handlers were handed %d bodies, the file as %d bytes", len(minka.handled), len(minka.handled[min(1, len(minka.handled)-1)]))
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// A host whose spelling is known is asked nothing before a file, and neither
// is one the file does not go to an area of.
func TestTheSpellingIsAskedForOnlyWhereItIsNotKnown(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path)
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"b1"}`)
	}))
	defer server.Close()
	file := func() io.Reader { return &onceOnly{t: t, left: strings.NewReader("x")} }

	client := New(server.URL, "minka_pat_x", "")
	_, _ = client.UploadToConversation(context.Background(), "c1", "plan.txt", "text/plain", file(), 1)
	if want := []string{"POST /api/v1/messages/c1/uploads"}; !slices.Equal(asked, want) {
		t.Errorf("a file into a conversation: asked %q", asked)
	}

	asked = nil
	_, _ = client.UploadToArea(context.Background(), "a1", "plan.txt", "text/plain", file(), 1)
	_, _ = client.UploadToArea(context.Background(), "a1", "plan.txt", "text/plain", file(), 1)
	if want := []string{"GET /api/v1/areas", "POST /api/v1/areas/a1/uploads", "POST /api/v1/areas/a1/uploads"}; !slices.Equal(asked, want) {
		t.Errorf("two files into an area: asked %q", asked)
	}

	asked = nil
	known := New(server.URL, "minka_pat_x", "")
	_, _ = known.Boards(context.Background(), "a1")
	_, _ = known.UploadToArea(context.Background(), "a1", "plan.txt", "text/plain", file(), 1)
	if want := []string{"GET /api/v1/areas/a1/boards", "POST /api/v1/areas/a1/uploads"}; !slices.Equal(asked, want) {
		t.Errorf("a file after a read: asked %q", asked)
	}
}

// What the read before a file meets decides what becomes of the file. Minka's
// own refusal there names the spelling, and the file meets the same refusal
// itself. A host with neither address is asked once and the file goes to the
// areas. Something in front of Minka says nothing of the spelling: the file
// stays, and the failure is the one of the read.
func TestTheReadBeforeAFileIsNotTakenForASpelling(t *testing.T) {
	for name, c := range map[string]struct {
		answer     func(w http.ResponseWriter, r *http.Request)
		asked      []string
		status     int
		method     string
		refusedBy  bool
		bodyIsJSON bool
	}{
		"Minka refuses the token at the former addresses": {
			answer: func(w http.ResponseWriter, r *http.Request) {
				if !strings.HasPrefix(r.URL.Path, "/api/v1/projects") {
					writeNoAddress(w)
					return
				}
				w.Header().Set("WWW-Authenticate", minkasChallenge)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = io.WriteString(w, `{"error":{"code":"unauthenticated","message":"No."}}`)
			},
			asked:  []string{"GET /api/v1/areas", "GET /api/v1/projects", "POST /api/v1/projects/a1/uploads"},
			status: 401, method: http.MethodPost, refusedBy: true, bodyIsJSON: true,
		},
		"a host with neither address": {
			answer: func(w http.ResponseWriter, _ *http.Request) { writeNoAddress(w) },
			asked:  []string{"GET /api/v1/areas", "GET /api/v1/projects", "POST /api/v1/areas/a1/uploads"},
			status: 404, method: http.MethodPost,
		},
		"a proxy that fails": {
			answer: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "text/html")
				w.WriteHeader(http.StatusBadGateway)
				_, _ = io.WriteString(w, "<html>Bad gateway</html>")
			},
			asked:  []string{"GET /api/v1/areas"},
			status: 502, method: http.MethodGet,
		},
		"a proxy that fails at the former address": {
			answer: func(w http.ResponseWriter, r *http.Request) {
				if !strings.HasPrefix(r.URL.Path, "/api/v1/projects") {
					writeNoAddress(w)
					return
				}
				w.Header().Set("Content-Type", "text/html")
				w.WriteHeader(http.StatusBadGateway)
			},
			asked:  []string{"GET /api/v1/areas", "GET /api/v1/projects"},
			status: 502, method: http.MethodGet,
		},
	} {
		var asked []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked = append(asked, r.Method+" "+r.URL.Path)
			_, _ = io.Copy(io.Discard, r.Body)
			c.answer(w, r)
		}))
		client := New(server.URL, "minka_pat_x", "")

		_, err := client.UploadToArea(context.Background(), "a1", "plan.txt", "text/plain", &onceOnly{t: t, left: strings.NewReader("x")}, 1)
		var apiErr *Error
		if !errors.As(err, &apiErr) || apiErr.StatusCode != c.status || apiErr.Method != c.method || apiErr.RefusedByMinka != c.refusedBy || (apiErr.Body != nil) != c.bodyIsJSON {
			t.Errorf("%s: answered %+v", name, err)
		}
		if !slices.Equal(asked, c.asked) {
			t.Errorf("%s: asked %q\n want %q", name, asked, c.asked)
		}
		server.Close()
	}

	// A host that cannot be reached fails the read, and nothing of the file
	// has left.
	gone := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	gone.Close()
	_, err := New(gone.URL, "minka_pat_x", "").UploadToArea(context.Background(), "a1", "plan.txt", "text/plain", &onceOnly{t: t, left: strings.NewReader("x")}, 1)
	var networkErr *NetworkError
	if !errors.As(err, &networkErr) || networkErr.Method != http.MethodGet {
		t.Errorf("a host that is gone: %v", err)
	}
}

// A host with neither address is asked for its spelling once, not before
// every file.
func TestAHostWithNeitherAddressIsAskedForItsSpellingOnce(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.Method+" "+r.URL.Path)
		_, _ = io.Copy(io.Discard, r.Body)
		writeNoAddress(w)
	}))
	defer server.Close()
	client := New(server.URL, "minka_pat_x", "")

	for range 2 {
		_, _ = client.UploadToArea(context.Background(), "a1", "plan.txt", "text/plain", &onceOnly{t: t, left: strings.NewReader("x")}, 1)
	}
	want := []string{"GET /api/v1/areas", "GET /api/v1/projects", "POST /api/v1/areas/a1/uploads", "POST /api/v1/areas/a1/uploads"}
	if !slices.Equal(asked, want) {
		t.Errorf("asked %q\n want %q", asked, want)
	}
}

// Only an answer of Minka says where the host knows the areas. Something in
// front of a Minka of the former spelling answers in JSON as well, and a page
// can come with a 200: after either, the next request still finds the former
// address.
func TestAnAnswerInFrontOfMinkaDoesNotPinTheAreas(t *testing.T) {
	for name, inFront := range map[string]func(w http.ResponseWriter){
		"a gateway's JSON 404": func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"message":"no Route matched"}`)
		},
		"a JSON 429 without a code": func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"error":"slow down"}`)
		},
		"a page with a 200": func(w http.ResponseWriter) {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<html>Sign in</html>")
		},
	} {
		first := true
		var asked []string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked = append(asked, r.URL.Path)
			switch {
			case first:
				first = false
				inFront(w)
			case strings.HasPrefix(r.URL.Path, "/api/v1/projects"):
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `[]`)
			default:
				writeNoAddress(w)
			}
		}))
		client := New(server.URL, "minka_pat_x", "")

		_, _ = client.Areas(context.Background(), false)
		if _, err := client.Areas(context.Background(), false); err != nil {
			t.Errorf("%s: the areas after it: %v", name, err)
		}
		want := []string{"/api/v1/areas", "/api/v1/areas", "/api/v1/projects"}
		if !slices.Equal(asked, want) {
			t.Errorf("%s: asked %q, want %q", name, asked, want)
		}
		server.Close()
	}
}

// A refusal of Minka names its code, and settles where the host knows the
// areas as an answer does. So does a success that carries nothing.
func TestMinkasRefusalSettlesTheSpelling(t *testing.T) {
	for name, answer := range map[string]func(w http.ResponseWriter){
		"the token is refused": func(w http.ResponseWriter) {
			w.Header().Set("WWW-Authenticate", minkasChallenge)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"code":"unauthenticated","message":"No."}}`)
		},
		"nothing is found":   writeMinkasNotFound,
		"an empty success":   func(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) },
		"a success in JSON":  func(w http.ResponseWriter) { _, _ = io.WriteString(w, `[]`) },
		"a write is refused": func(w http.ResponseWriter) { writeRefusal(w, 422, "areaNameMissing") },
	} {
		minka := newFormerMinka(t)
		minka.answer = func(w http.ResponseWriter, _ *http.Request) { answer(w) }
		client := New(minka.URL, "minka_pat_x", "")

		_, _ = client.Areas(context.Background(), false)
		_, _ = client.Areas(context.Background(), false)
		want := []string{"GET /api/v1/areas", "GET /api/v1/projects", "GET /api/v1/projects"}
		if !slices.Equal(minka.asked, want) {
			t.Errorf("%s: asked %q, want %q", name, minka.asked, want)
		}
	}
}

func writeRefusal(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `{"error":{"code":"`+code+`","message":"No."}}`)
}

// Something in front of Minka that answers an address of the areas is not
// taken for Minka knowing it: the next request asks the areas again.
func TestAnAnswerThatIsNotMinkasSettlesNothing(t *testing.T) {
	minka := newFormerMinka(t)
	failing := true
	minka.answer = func(w http.ResponseWriter, _ *http.Request) {
		if failing {
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[]`)
	}
	client := New(minka.URL, "minka_pat_x", "")

	if _, err := client.Areas(context.Background(), false); err == nil {
		t.Fatal("a failing proxy passed for an answer")
	}
	failing = false
	if _, err := client.Areas(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Areas(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	want := []string{"GET /api/v1/areas", "GET /api/v1/projects", "GET /api/v1/areas", "GET /api/v1/projects", "GET /api/v1/projects"}
	if !slices.Equal(minka.asked, want) {
		t.Errorf("asked %q\n want %q", minka.asked, want)
	}
}

// A host that has neither address is no Minka of the former spelling: the
// answer stays the page it sent, and the next request asks the areas again.
func TestAHostWithNeitherAddressIsNotTakenForAFormerMinka(t *testing.T) {
	var asked []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		writeNoAddress(w)
	}))
	defer server.Close()
	client := New(server.URL, "minka_pat_x", "")

	_, err := client.AreaTools(context.Background(), "a1")
	var apiErr *Error
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 404 || apiErr.Body != nil {
		t.Fatalf("answered %v", err)
	}
	_, _ = client.Areas(context.Background(), false)
	want := []string{"/api/v1/areas/a1/tools", "/api/v1/projects/a1/tools", "/api/v1/areas", "/api/v1/projects"}
	if !slices.Equal(asked, want) {
		t.Errorf("asked %q, want %q", asked, want)
	}
}

// Only an address of the areas has a former one.
func TestOnlyTheAreasHaveAFormerAddress(t *testing.T) {
	for path, want := range map[string]string{
		"/areas":                 "/projects",
		"/areas?status=archived": "/projects?status=archived",
		"/areas/a1/boards":       "/projects/a1/boards",
		"/areasetup":             "",
		"/boards/b1":             "",
		"/search?q=/areas/x":     "",
	} {
		former, ok := inFormerSpelling(path)
		if former != want || ok != (want != "") {
			t.Errorf("%s: %q, %v", path, former, ok)
		}
	}
}

// A search within an area names it under both spellings, with the same
// value, so that a Minka of either narrows it.
func TestASearchNamesTheAreaUnderBothSpellings(t *testing.T) {
	var query url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"hits":[],"next":null}`)
	}))
	defer server.Close()
	client := New(server.URL, "minka_pat_x", "")

	if _, err := client.searchPageOf(context.Background(), SearchQuery{Term: "tent", AreaID: "a1"}); err != nil {
		t.Fatal(err)
	}
	if query.Get("areaId") != "a1" || query.Get("projectId") != "a1" {
		t.Errorf("sent %v", query)
	}
	if _, err := client.searchPageOf(context.Background(), SearchQuery{Term: "tent"}); err != nil {
		t.Fatal(err)
	}
	if query.Has("areaId") || query.Has("projectId") {
		t.Errorf("a search everywhere names an area: %v", query)
	}
}

// An answer of the former spelling gains "areaId" and "area" in front of the
// fields it has, at any depth; what the server sent stays, and nothing is
// added under the former names.
func TestAnAnswerGainsTheAreaNamesItLacks(t *testing.T) {
	for name, c := range map[string]struct{ sent, want string }{
		"the former names alone": {
			`{"id":"c1","projectId":"a1","in":[{"project":{"id":"a1","name":"N"},"n":1.0}],"later":"<kept>"}`,
			`{"id":"c1","areaId":"a1","projectId":"a1","in":[{"area":{"id":"a1","name":"N"},"project":{"id":"a1","name":"N"},"n":1.0}],"later":"<kept>"}`,
		},
		"both names": {
			`{"areaId": "a1", "projectId": "a1"}`,
			`{"areaId": "a1", "projectId": "a1"}`,
		},
		"the new names alone": {
			`{"areaId": "a1", "area": "N"}`,
			`{"areaId": "a1", "area": "N"}`,
		},
		"a value keeps its spelling": {
			`{"kind": "project", "tools": ["projects"]}`,
			`{"kind": "project", "tools": ["projects"]}`,
		},
		"an area of its own beside a former name": {
			`{"area":"new","project":"old","projectId":"a1"}`,
			`{"area":"new","project":"old","areaId":"a1","projectId":"a1"}`,
		},
		"no JSON": {`<html>project</html>`, `<html>project</html>`},
	} {
		if got := string(withAreaNames([]byte(c.sent))); got != c.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, c.want)
		}
	}
}

// What the client hands on carries the area names on a Minka of the former
// spelling: in the raw answer, in the decoded value and in the body of a
// refusal.
func TestTheClientReadsTheAreaOfAFormerMinka(t *testing.T) {
	minka := newFormerMinka(t)
	minka.answer = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"id":"t1","projectId":"a1","type":"board","title":"Board","position":1}]`)
	}
	client := New(minka.URL, "minka_pat_x", "")

	tools, err := client.AreaTools(context.Background(), "a1")
	if err != nil {
		t.Fatal(err)
	}
	if len(tools.Value) != 1 || tools.Value[0].AreaID != "a1" {
		t.Errorf("decoded %+v", tools.Value)
	}
	if want := `[{"id":"t1","areaId":"a1","projectId":"a1","type":"board","title":"Board","position":1}]`; string(tools.Raw) != want {
		t.Errorf("raw %s", tools.Raw)
	}

	minka.answer = func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		_, _ = io.WriteString(w, `{"error":{"code":"changed","message":"Changed."},"current":{"projectId":"a1"}}`)
	}
	_, err = client.AreaTools(context.Background(), "a1")
	var apiErr *Error
	if !errors.As(err, &apiErr) || !strings.Contains(string(apiErr.Body), `"current":{"areaId":"a1","projectId":"a1"}`) {
		t.Errorf("the body of a refusal: %v", err)
	}
}

// A refusal that names an area is told by one code, whichever spelling the
// server answered it in.
func TestARefusalIsNamedInTheAreaSpelling(t *testing.T) {
	codes := map[string]string{
		"projectArchived":                 "areaArchived",
		"projectCategoryUnknown":          "areaCategoryUnknown",
		"projectDescriptionTooLong":       "areaDescriptionTooLong",
		"projectNameHasControlCharacters": "areaNameHasControlCharacters",
		"projectNameMissing":              "areaNameMissing",
		"projectNameTooLong":              "areaNameTooLong",
		"projectQuotaReached":             "areaQuotaReached",
		"projectWithoutClientAccess":      "areaWithoutClientAccess",
		"lastProjectMember":               "lastAreaMember",
		"personNotAProjectMember":         "personNotAnAreaMember",
		"principalNotAProjectMember":      "principalNotAnAreaMember",
		"unknownProjectStatus":            "unknownAreaStatus",
	}
	if len(areaCodes) != len(codes) {
		t.Errorf("the client knows %d codes, Minka renamed %d", len(areaCodes), len(codes))
	}
	for former, area := range codes {
		for _, sent := range []string{former, area} {
			refusal := errorFromResponse(422, []byte(`{"error":{"code":"`+sent+`","message":"No."}}`))
			if refusal.Code != area {
				t.Errorf("%s is read as %s, want %s", sent, refusal.Code, area)
			}
		}
	}
	if refusal := errorFromResponse(422, []byte(`{"error":{"code":"cardTitleTooLong","message":"No."}}`)); refusal.Code != "cardTitleTooLong" {
		t.Errorf("another code is read as %s", refusal.Code)
	}
}
