package fakeapi

import (
	"net/http"
	"strings"
	"testing"
)

// The order is the order of Minka's checks: the team, so that a client is told
// what an outsider is told before anything about the body, then the body,
// then whether the area is archived.
func TestAnAreaEditRefusesInTheOrderOfMinka(t *testing.T) {
	s, f := newSpeakingArea(t)
	s.Tokens["minka_pat_client"] = f.Client.ID
	path := "/areas/" + f.Area.ID
	tooLong := map[string]any{"description": strings.Repeat("x", 2001)}

	for _, c := range []struct {
		name, token string
		body        any
		archived    bool
		want        string
	}{
		{"nothing named", f.Token, map[string]any{}, false, "422 nothingToChange"},
		{"null names nothing", f.Token, `{"name":null,"description":null}`, false, "422 nothingToChange"},
		{"a name that is no text", f.Token, `{"name":7}`, false, "400 malformedBody"},
		{"an empty name", f.Token, map[string]any{"name": " "}, false, "422 areaNameMissing"},
		{"a name of two lines", f.Token, map[string]any{"name": "A\nB"}, false, "422 areaNameHasControlCharacters"},
		{"a name too long", f.Token, map[string]any{"name": strings.Repeat("ä", 201)}, false, "422 areaNameTooLong"},
		{"a description too long", f.Token, tooLong, false, "422 areaDescriptionTooLong"},
		{"a body that is no JSON", f.Token, `{`, false, "400 malformedBody"},
		{"a description too long, from outside", f.StrangerToken, tooLong, false, "404"},
		{"a description too long, from a client", "minka_pat_client", tooLong, false, "404"},
		{"a body that is no JSON, from outside", f.StrangerToken, `{`, false, "404"},
		{"a body that is no JSON, from a client", "minka_pat_client", `{`, false, "404"},
		{"an empty name for an archived area", f.Token, map[string]any{"name": " "}, true, "422 areaNameMissing"},
		{"a member of an archived area", f.Token, map[string]any{"name": "X"}, true, "422 areaArchived"},
		{"a client of an archived area", "minka_pat_client", map[string]any{"name": "X"}, true, "404"},
		{"somebody outside an archived area", f.StrangerToken, map[string]any{"name": "X"}, true, "404"},
		{"a client", "minka_pat_client", map[string]any{"name": "X"}, false, "404"},
		{"somebody outside", f.StrangerToken, map[string]any{"name": "X"}, false, "404"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f.Area.Archived = c.archived
			answer := callSeries(t, s, c.token, http.MethodPatch, path, c.body)
			if answer.got != c.want {
				t.Fatalf("got %s, want %s: %s", answer.got, c.want, answer.raw)
			}
			if answer.got == "404" && answer.raw != NotFoundBody {
				t.Fatalf("a 404 that tells itself apart: %s", answer.raw)
			}
			if f.Area.Name != "Test-Projekt" || f.Area.Description != "For trying things" {
				t.Fatalf("written: %q, %q", f.Area.Name, f.Area.Description)
			}
		})
	}
}

func TestAnAreaEditWritesWhatItNamesTrimmed(t *testing.T) {
	s, f := newSpeakingArea(t)
	path := "/areas/" + f.Area.ID

	answer := callSeries(t, s, f.Token, http.MethodPatch, path, map[string]any{"name": "  Summer party ", "description": nil})
	if answer.got != "200" || answer.body["name"] != "Summer party" || answer.body["description"] != "For trying things" {
		t.Fatalf("%s %s", answer.got, answer.raw)
	}
	answer = callSeries(t, s, f.Token, http.MethodPatch, path, map[string]any{"description": "  "})
	if answer.got != "200" || answer.body["description"] != "" || answer.body["name"] != "Summer party" || answer.body["status"] != "active" {
		t.Fatalf("%s %s", answer.got, answer.raw)
	}
}
