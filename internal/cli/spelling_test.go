package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/flownative/minka-cli/internal/fakeapi"
	"github.com/spf13/cobra"
)

// The three kinds of Minka a command has to work against: one that calls an
// area a project and knows nothing else, one that speaks both spellings, and
// one that has dropped the former.
var spellings = map[string]fakeapi.Spelling{
	"a Minka that says project": fakeapi.SpeaksProject,
	"a Minka that says both":    fakeapi.SpeaksBoth,
	"a Minka that says area":    fakeapi.SpeaksArea,
}

func newTestEnvSpeaking(t *testing.T, spelling fakeapi.Spelling) *testEnv {
	t.Helper()
	e := newTestEnv(t)
	e.server.Spelling = spelling
	return e
}

// asked are the method and path of every request the fake received.
func (e *testEnv) asked() []string {
	var asked []string
	for _, r := range e.server.Requests() {
		asked = append(asked, r.Method+" "+strings.TrimPrefix(r.Path, "/api/v1"))
	}
	return asked
}

func TestAreasAreListedOnEveryMinka(t *testing.T) {
	for name, spelling := range spellings {
		e := newTestEnvSpeaking(t, spelling)
		env, r := e.runJSON("", "areas", "list")
		expectCode(t, r, ExitOK)
		var areas []map[string]any
		if err := json.Unmarshal(env.Data, &areas); err != nil || len(areas) != 1 || areas[0]["id"] != e.fixture.Area.ID {
			t.Errorf("%s: data %s", name, env.Data)
		}
		want := []string{"GET /areas"}
		if spelling == fakeapi.SpeaksProject {
			want = []string{"GET /areas", "GET /projects"}
		}
		if got := e.asked(); !slices.Equal(got, want) {
			t.Errorf("%s: asked %q, want %q", name, got, want)
		}

		text := e.run("", "areas", "list", "--styled")
		expectCode(t, text, ExitOK)
		if !strings.Contains(text.stdout, e.fixture.Area.Name) {
			t.Errorf("%s: text %q", name, text.stdout)
		}
	}
}

func TestTheBoardsOfAnAreaAreListedOnEveryMinka(t *testing.T) {
	for name, spelling := range spellings {
		e := newTestEnvSpeaking(t, spelling)
		env, r := e.runJSON("", "boards", "list", e.fixture.Area.ID)
		expectCode(t, r, ExitOK)
		var boards []map[string]any
		if err := json.Unmarshal(env.Data, &boards); err != nil || len(boards) == 0 || boards[0]["id"] != e.fixture.Board.ID {
			t.Errorf("%s: data %s", name, env.Data)
		}
	}
}

// What --json hands over names the area as "areaId" and "area" on every
// Minka. The former names are there as far as the server sent them, and the
// CLI adds none.
func TestTheDataNamesTheAreaOnEveryMinka(t *testing.T) {
	for name, spelling := range spellings {
		e := newTestEnvSpeaking(t, spelling)
		f := e.fixture

		board := decode(t, runOK(t, e, "boards", "show", f.Board.ID).Data)
		if board["areaId"] != f.Area.ID {
			t.Errorf("%s: a board carries areaId %v", name, board["areaId"])
		}
		_, former := board["projectId"]
		if sent := spelling != fakeapi.SpeaksArea; former != sent {
			t.Errorf("%s: projectId in the data is %v, sent was %v", name, former, sent)
		}

		quiet := e.run("", "boards", "show", f.Board.ID, "--quiet")
		expectCode(t, quiet, ExitOK)
		if decode(t, json.RawMessage(quiet.stdout))["areaId"] != f.Area.ID {
			t.Errorf("%s: --quiet carries no areaId: %s", name, quiet.stdout)
		}

		// Deeper than the answer itself, where the area is a name.
		var found struct {
			Hits []map[string]any `json:"hits"`
		}
		if err := json.Unmarshal(runOK(t, e, "search", "tent").Data, &found); err != nil || len(found.Hits) == 0 {
			t.Fatalf("%s: no hits (%v)", name, err)
		}
		for _, hit := range found.Hits {
			if hit["areaId"] != f.Area.ID || hit["area"] != f.Area.Name {
				t.Errorf("%s: a hit names its area as %v, %v", name, hit["areaId"], hit["area"])
			}
		}
	}
}

// A write that Minka refuses for an archived area is told by one code and one
// hint, whichever code the Minka answered.
func TestAWriteIntoAnArchivedAreaIsRefusedOnEveryMinka(t *testing.T) {
	for name, spelling := range spellings {
		e := newTestEnvSpeaking(t, spelling)
		e.fixture.Area.Archived = true
		env, r := e.runJSON("", "cards", "create", "--board", e.fixture.Board.ID, "--title", "Late")
		expectCode(t, r, ExitValidation)
		if env.Meta["apiCode"] != "areaArchived" || !strings.Contains(env.Hint, "minka areas list --archived") {
			t.Errorf("%s: apiCode %v, hint %q", name, env.Meta["apiCode"], env.Hint)
		}
	}
}

// A search narrowed to an area is narrowed on every Minka. An area the
// person is not in is the proof: narrowed it is not found, unnarrowed it
// would be every hit of the person, without a word.
func TestASearchWithinAnAreaIsNarrowedOnEveryMinka(t *testing.T) {
	for name, spelling := range spellings {
		e := newTestEnvSpeaking(t, spelling)
		f := e.fixture

		_, r := e.runJSON("", "search", "tent", "--area", f.OtherArea.ID)
		expectCode(t, r, ExitNotFound)

		hits := decodeSearch(t, runOK(t, e, "search", "tent", "--area", f.Area.ID).Data)
		if len(hits.Hits) == 0 {
			t.Errorf("%s: no hits in the area", name)
		}
	}
}

func TestPeopleAddIsRefusedForAnAgentWithoutItsHumanOnEveryMinka(t *testing.T) {
	for name, spelling := range spellings {
		e := newTestEnvSpeaking(t, spelling)
		f := e.fixture
		agent := &fakeapi.Person{ID: "0192f3a4-5b6c-4d7e-8f90-a1b2c3d4e5f6", Name: "Claude (Stranger)", PrincipalID: f.Stranger.ID}
		e.server.People[agent.ID] = agent

		env, r := e.runJSON("", "people", "add", f.Area.ID, agent.ID)
		expectCode(t, r, ExitValidation)
		if env.Meta["apiCode"] != "principalNotAnAreaMember" || env.Hint != setupHints["principalNotAnAreaMember"] {
			t.Errorf("%s: apiCode %v, hint %q", name, env.Meta["apiCode"], env.Hint)
		}
		if slices.Contains(f.Area.MemberIDs, agent.ID) {
			t.Errorf("%s: the agent joined", name)
		}
	}
}

// A write to a Minka of the former spelling is asked twice and done once:
// the address it does not have ran nothing.
func TestAWriteIsDoneOnceOnAMinkaOfTheFormerSpelling(t *testing.T) {
	e := newTestEnvSpeaking(t, fakeapi.SpeaksProject)
	f := e.fixture
	before := len(e.server.Boards)

	env := runOK(t, e, "tools", "add", f.Area.ID, "--type", "board", "--title", "Second board")
	if got := len(e.server.Boards); got != before+1 {
		t.Fatalf("%d boards were added, want one", got-before)
	}
	if tool := decode(t, env.Data); tool["areaId"] != f.Area.ID || tool["title"] != "Second board" {
		t.Errorf("data %s", env.Data)
	}
	want := []string{"POST /areas/" + f.Area.ID + "/tools", "POST /projects/" + f.Area.ID + "/tools"}
	if got := e.asked(); !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
}

// Minka's own 404 is its answer and is not asked again at the former address.
func TestAnAreaMinkaDoesNotFindIsAskedOnce(t *testing.T) {
	for name, spelling := range map[string]fakeapi.Spelling{"both": fakeapi.SpeaksBoth, "area": fakeapi.SpeaksArea} {
		e := newTestEnvSpeaking(t, spelling)
		_, r := e.runJSON("", "boards", "list", e.fixture.OtherArea.ID)
		expectCode(t, r, ExitNotFound)
		if want := []string{"GET /areas/" + e.fixture.OtherArea.ID + "/boards"}; !slices.Equal(e.asked(), want) {
			t.Errorf("%s: asked %q, want %q", name, e.asked(), want)
		}
	}
}

// The group answers to the name it had before, and the catalog lists it
// under the one it has.
func TestProjectsIsTheFormerNameOfAreas(t *testing.T) {
	e := newTestEnv(t)
	former, r := e.runJSON("", "projects", "list")
	expectCode(t, r, ExitOK)
	now := runOK(t, e, "areas", "list")
	if string(former.Data) != string(now.Data) || len(former.Data) == 0 {
		t.Errorf("projects list: %s\nareas list: %s", former.Data, now.Data)
	}
	runOK(t, e, "projects", "edit", e.fixture.Area.ID, "--name", "Renamed")
	if e.fixture.Area.Name != "Renamed" {
		t.Error("projects edit did not rename the area")
	}

	var catalog struct {
		Commands []catalogCommand `json:"commands"`
	}
	if err := json.Unmarshal(runOK(t, e, "commands").Data, &catalog); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, command := range catalog.Commands {
		names = append(names, command.Command)
		if strings.Contains(command.Usage, "roject") && !strings.HasPrefix(command.Command, "minka import ") {
			t.Errorf("the usage of %s still says project: %s", command.Command, command.Usage)
		}
		for _, flag := range command.Flags {
			if flag.Name == formerAreaFlag && !strings.HasPrefix(command.Command, "minka import ") {
				t.Errorf("%s lists the former flag", command.Command)
			}
		}
	}
	if !slices.Contains(names, "minka areas list") || slices.Contains(names, "minka projects list") {
		t.Errorf("the catalog lists %q", names)
	}
}

// --project is still read where --area is taken, and the help keeps it to
// itself. Given both, they have to name the same area.
func TestTheFormerFlagStillNamesTheArea(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture

	_, r := e.runJSON("", "search", "tent", "--project", f.OtherArea.ID)
	expectCode(t, r, ExitNotFound)
	requests := e.server.Requests()
	if last := requests[len(requests)-1]; !strings.Contains(last.Query, "areaId="+f.OtherArea.ID) {
		t.Errorf("--project sent %q", last.Query)
	}

	hits := decodeSearch(t, runOK(t, e, "search", "tent", "--project", f.Area.ID).Data)
	if len(hits.Hits) == 0 {
		t.Error("--project found nothing in the area")
	}
	runOK(t, e, "search", "tent", "--project", f.Area.ID, "--area", f.Area.ID)

	before := len(e.server.Requests())
	env, r := e.runJSON("", "search", "tent", "--project", f.OtherArea.ID, "--area", f.Area.ID)
	expectCode(t, r, ExitUsage)
	if env.Code != CodeUsage || !strings.Contains(env.Error, "--area and --project name different areas") {
		t.Errorf("code %q, error %q", env.Code, env.Error)
	}
	if len(e.server.Requests()) != before {
		t.Error("a request went out although the flags disagree")
	}

	help := e.run("", "search", "--help")
	if !strings.Contains(help.stdout, "--area") || strings.Contains(help.stdout, "--project") {
		t.Errorf("help:\n%s", help.stdout)
	}

	// The same holds wherever a command takes --area.
	runOK(t, e, "labels", "list", "--project", f.Area.ID)
	_, r = e.runJSON("", "labels", "list", "--project", f.Area.ID, "--area", f.OtherArea.ID)
	expectCode(t, r, ExitUsage)
}

// Every command that takes --area takes its former name as well.
func TestEveryAreaFlagHasItsFormerName(t *testing.T) {
	root := newApp(t.Context(), strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}, func(string) string { return "" }).newRootCmd()
	found := 0
	var walk func(*cobra.Command)
	walk = func(parent *cobra.Command) {
		for _, cmd := range parent.Commands() {
			walk(cmd)
			if cmd.Flags().Lookup("area") == nil {
				continue
			}
			found++
			former := cmd.Flags().Lookup(formerAreaFlag)
			if former == nil || !former.Hidden {
				t.Errorf("%s takes --area and not the hidden --%s", cmd.CommandPath(), formerAreaFlag)
			}
		}
	}
	walk(root)
	if found < 4 {
		t.Errorf("only %d commands take --area", found)
	}
}

// A file goes to a Minka of the former spelling in one request: the spelling
// is settled by a read before it, and no byte of the file meets an address
// the host does not have.
func TestAFileIsUploadedOnceToAMinkaOfTheFormerSpelling(t *testing.T) {
	e := newTestEnvSpeaking(t, fakeapi.SpeaksProject)
	f := e.fixture
	file := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(file, []byte("a few words"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := len(e.server.Uploads)

	runOK(t, e, "uploads", "create", file, "--area", f.Area.ID)
	if got := len(e.server.Uploads); got != before+1 {
		t.Fatalf("%d files were stored, want one", got-before)
	}
	want := []string{"GET /areas", "GET /projects", "POST /projects/" + f.Area.ID + "/uploads"}
	if got := e.asked(); !slices.Equal(got, want) {
		t.Errorf("asked %q, want %q", got, want)
	}
	writes := e.server.WritingRequests()
	if len(writes) != 1 || string(writes[0].Body) != "a few words" {
		t.Errorf("the file went out as %d requests", len(writes))
	}
}

// A project of Claude Code is no area of Minka: where a skill or the mod is
// installed for, the help says project.
func TestTheHelpOfAnInstallSaysProject(t *testing.T) {
	e := newTestEnv(t)
	for _, command := range [][]string{{"skill", "install"}, {"hooks", "install"}} {
		help := e.run("", append(command, "--help")...)
		expectCode(t, help, ExitOK)
		if !strings.Contains(help.stdout, "project") || strings.Contains(help.stdout, "area") {
			t.Errorf("minka %s --help:\n%s", strings.Join(command, " "), help.stdout)
		}
	}
}
