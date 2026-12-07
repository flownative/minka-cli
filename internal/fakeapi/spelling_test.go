package fakeapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// newSpeakingArea starts a fake that has dropped the former spelling, so that
// a test of a handler reads the answer as the handler wrote it.
func newSpeakingArea(t testing.TB) (*Server, *Fixture) {
	s, f := New(t)
	s.Spelling = SpeaksArea
	return s, f
}

func spelledAnswer(t *testing.T, s *Server, token, method, path, body string) (int, string, string) {
	t.Helper()
	req, err := http.NewRequest(method, s.URL+"/api/v1"+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header.Get("Content-Type"), string(raw)
}

func spelledCode(body string) string {
	var answer struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.Unmarshal([]byte(body), &answer)
	return answer.Error.Code
}

// The three kinds of Minka differ in the addresses they know: one that
// speaks both serves the former ones in place, the two others answer the
// spelling they do not know with a page of the web.
func TestEachSpellingKnowsItsAddresses(t *testing.T) {
	for name, c := range map[string]struct {
		spelling      Spelling
		areas, former int
	}{
		"both":    {SpeaksBoth, 200, 200},
		"project": {SpeaksProject, 404, 200},
		"area":    {SpeaksArea, 200, 404},
	} {
		s, f := New(t)
		s.Spelling = c.spelling
		for spelled, want := range map[string]int{"areas": c.areas, "projects": c.former} {
			for _, path := range []string{"/" + spelled, "/" + spelled + "/" + f.Area.ID + "/boards"} {
				status, contentType, body := spelledAnswer(t, s, f.Token, "GET", path, "")
				if status != want {
					t.Errorf("%s, GET %s: %d, want %d", name, path, status, want)
				}
				if want == 404 && (strings.HasPrefix(contentType, "application/json") || json.Valid([]byte(body))) {
					t.Errorf("%s, GET %s: an address nobody knows answered in JSON: %s", name, path, body)
				}
			}
		}
		// An address that only starts like the former one is none of it.
		if status, _, _ := spelledAnswer(t, s, f.Token, "GET", "/projectsX", ""); status != 404 {
			t.Errorf("%s: /projectsX answered %d", name, status)
		}
	}
}

// An answer names the area as the Minka spells it: under both names, the new
// one first, at any depth; under the former one alone; under the new one alone.
func TestEachSpellingNamesTheAreaInItsFields(t *testing.T) {
	for name, c := range map[string]struct {
		spelling     Spelling
		area, former bool
	}{
		"both":    {SpeaksBoth, true, true},
		"project": {SpeaksProject, false, true},
		"area":    {SpeaksArea, true, false},
	} {
		s, f := New(t)
		s.Spelling = c.spelling

		_, _, boards := spelledAnswer(t, s, f.Token, "GET", "/boards/"+f.Board.ID, "")
		if got := strings.Contains(boards, `"areaId":"`+f.Area.ID+`"`); got != c.area {
			t.Errorf("%s: areaId in a board is %v: %s", name, got, boards)
		}
		if got := strings.Contains(boards, `"projectId":"`+f.Area.ID+`"`); got != c.former {
			t.Errorf("%s: projectId in a board is %v: %s", name, got, boards)
		}
		if c.area && c.former && !strings.Contains(boards, `"areaId":"`+f.Area.ID+`","projectId":"`+f.Area.ID+`"`) {
			t.Errorf("%s: the former name does not follow the new one: %s", name, boards)
		}

		// Deeper than the answer itself, and with a name as its value.
		_, _, hits := spelledAnswer(t, s, f.Token, "GET", "/search?q=tent", "")
		if got := strings.Contains(hits, `"area":"`); got != c.area {
			t.Errorf("%s: area in a hit is %v: %s", name, got, hits)
		}
		if got := strings.Contains(hits, `"project":"`); got != c.former {
			t.Errorf("%s: project in a hit is %v: %s", name, got, hits)
		}
	}
}

// A refusal carries one code. A Minka that speaks both answers the former one
// at every address, the new ones included.
func TestEachSpellingRefusesWithItsCode(t *testing.T) {
	for name, c := range map[string]struct {
		spelling Spelling
		path     string
		archived string
		status   string
	}{
		"both, at the new address":    {SpeaksBoth, "/areas", "projectArchived", "unknownProjectStatus"},
		"both, at the former address": {SpeaksBoth, "/projects", "projectArchived", "unknownProjectStatus"},
		"project":                     {SpeaksProject, "/projects", "projectArchived", "unknownProjectStatus"},
		"area":                        {SpeaksArea, "/areas", "areaArchived", "unknownAreaStatus"},
	} {
		s, f := New(t)
		s.Spelling = c.spelling
		f.Area.Archived = true

		// At an address that names no area at all.
		status, _, body := spelledAnswer(t, s, f.Token, "POST", "/boards/"+f.Board.ID+"/cards", `{"title":"Late"}`)
		if status != 422 || spelledCode(body) != c.archived {
			t.Errorf("%s: a card into an archived area: %d %s", name, status, body)
		}
		status, _, body = spelledAnswer(t, s, f.Token, "GET", c.path+"?status=later", "")
		if status != 400 || spelledCode(body) != c.status {
			t.Errorf("%s: an unknown status: %d %s", name, status, body)
		}
		// A code that names no area is the same everywhere.
		if _, _, body = spelledAnswer(t, s, f.Token, "GET", "/cards/"+newID(), ""); body != NotFoundBody {
			t.Errorf("%s: the 404 is not Minka's, byte for byte: %s", name, body)
		}
	}
}

// The former table and the fields it repeats are Minka's, name for name.
func TestTheFormerCodesAreMinkas(t *testing.T) {
	if len(formerCodes) != 12 {
		t.Fatalf("%d former codes, Minka has 12", len(formerCodes))
	}
	for area, former := range formerCodes {
		body := `{"error":{"code":"` + area + `","message":"An area."}}`
		both, err := inFormerNames([]byte(body), true)
		if err != nil || spelledCode(string(both)) != former || !strings.Contains(string(both), `"message":"An area."`) {
			t.Errorf("%s became %s, %v", area, both, err)
		}
	}
	// A code inside the data of an answer is no refusal.
	const data = `{"data":{"error":{"code":"areaArchived"}},"areaId":"a"}`
	if out, _ := inFormerNames([]byte(data), true); !strings.Contains(string(out), `"code":"areaArchived"`) {
		t.Errorf("a code deeper than the answer was renamed: %s", out)
	}
}

// The former name of a field is not written twice where the answer has it
// already, and a value keeps its spelling.
func TestTheFormerNamesLeaveValuesAndWhatIsThereAlone(t *testing.T) {
	const body = `{"areaId":"a","projectId":"kept","kind":"area","in":[{"area":{"id":"a","name":"N"}}]}`
	both, err := inFormerNames([]byte(body), true)
	if want := `{"areaId":"a","projectId":"kept","kind":"area","in":[{"area":{"id":"a","name":"N"},"project":{"id":"a","name":"N"}}]}`; err != nil || string(both) != want {
		t.Errorf("both:\n got %s\nwant %s (%v)", both, want, err)
	}
}

// A search narrowed to an area is narrowed by the name the Minka reads: the
// former one alone, either with the new one first, or the new one alone. A
// name it does not read narrows nothing, without a word.
func TestEachSpellingReadsItsQueryName(t *testing.T) {
	for name, c := range map[string]struct {
		spelling Spelling
		query    string
		narrowed bool
	}{
		"both, new name":       {SpeaksBoth, "areaId", true},
		"both, former name":    {SpeaksBoth, "projectId", true},
		"project, former name": {SpeaksProject, "projectId", true},
		"project, new name":    {SpeaksProject, "areaId", false},
		"area, new name":       {SpeaksArea, "areaId", true},
		"area, former name":    {SpeaksArea, "projectId", false},
	} {
		s, f := New(t)
		s.Spelling = c.spelling
		// An area the person is not in is 404 where the name is read, and
		// every hit of the person where it is not.
		status, _, body := spelledAnswer(t, s, f.Token, "GET", "/search?q=tent&"+c.query+"="+f.OtherArea.ID, "")
		if narrowed := status == 404; narrowed != c.narrowed {
			t.Errorf("%s: answered %d %s", name, status, body)
		}
	}

	// Where both names are sent, the new one wins.
	s, f := New(t)
	status, _, _ := spelledAnswer(t, s, f.Token, "GET", "/search?q=tent&areaId="+f.Area.ID+"&projectId="+f.OtherArea.ID, "")
	if status != 200 {
		t.Errorf("the former name outweighed the new one: %d", status)
	}
}

// The bytes of a file are no JSON and pass as they are.
func TestAFileIsNotHeldBack(t *testing.T) {
	s, f := New(t)
	if len(s.Uploads) == 0 {
		t.Skip("the fixture holds no upload")
	}
	status, contentType, _ := spelledAnswer(t, s, f.Token, "GET", "/uploads/"+s.Uploads[0].ID+"/original", "")
	if status != 200 || strings.HasPrefix(contentType, "application/json") {
		t.Errorf("the bytes answered %d as %s", status, contentType)
	}
}
