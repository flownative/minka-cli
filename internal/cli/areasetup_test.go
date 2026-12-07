package cli

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestAreasCreateSendsWhatIsGiven(t *testing.T) {
	e := newTestEnv(t)
	e.server.AreaCategories = []string{"Customers"}

	env := runOK(t, e, "areas", "create", "--name", "Summer party")
	if body := e.lastWriteBody(); len(body) != 1 || body["name"] != "Summer party" {
		t.Fatalf("sent %v", body)
	}
	data := decode(t, env.Data)
	if data["name"] != "Summer party" || data["category"] != nil || env.Summary != "Started area Summer party" {
		t.Fatalf("data %v, summary %q", data, env.Summary)
	}
	if !strings.HasPrefix(crumbFor(t, env.Breadcrumbs, "tools"), "minka tools add "+data["id"].(string)) {
		t.Fatalf("breadcrumbs %+v", env.Breadcrumbs)
	}

	env, r := e.runJSON("For the website.\n", "areas", "create", "--name", "Website", "--description", "-", "--category", "customers")
	expectCode(t, r, ExitOK)
	if body := e.lastWriteBody(); len(body) != 3 || body["description"] != "For the website.\n" || body["category"] != "customers" {
		t.Fatalf("sent %v", body)
	}
	if data := decode(t, env.Data); data["category"] != "Customers" || data["description"] != "For the website." {
		t.Fatalf("data %v", data)
	}
}

func TestAreasListShowsTheCategoryWhereOneIsFiled(t *testing.T) {
	e := newTestEnv(t)

	r := e.run("", "areas", "list", "--styled")
	expectCode(t, r, ExitOK)
	if strings.Contains(r.stdout, "CATEGORY") {
		t.Fatalf("a column of no category:\n%s", r.stdout)
	}
	e.fixture.Area.Category = "Customers"
	r = e.run("", "areas", "list", "--styled")
	expectCode(t, r, ExitOK)
	if !strings.Contains(r.stdout, "CATEGORY") || !strings.Contains(r.stdout, "Customers") {
		t.Fatalf("the category is not shown:\n%s", r.stdout)
	}
}

func TestAreasCreateNeedsAName(t *testing.T) {
	e := newTestEnv(t)

	env, r := e.runJSON("", "areas", "create", "--description", "Nameless")
	expectCode(t, r, ExitUsage)
	if !strings.Contains(env.Error, "--name") || len(e.server.WritingRequests()) != 0 {
		t.Fatalf("error %q, %d writes", env.Error, len(e.server.WritingRequests()))
	}
	env, r = e.runJSON("", "areas", "create", "--name", " ")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "areaNameMissing" {
		t.Fatalf("apiCode %v", env.Meta["apiCode"])
	}
}

func TestAreasCreateNamesTheRefusals(t *testing.T) {
	e := newTestEnv(t)
	e.server.Tokens["minka_pat_client"] = e.fixture.Client.ID

	env, r := e.runJSON("", "areas", "create", "--name", "X", "--category", "Nowhere")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "areaCategoryUnknown" || env.Hint != "The list of categories is kept on the web. Those your areas are filed under: minka areas list" {
		t.Fatalf("apiCode %v, hint %q", env.Meta["apiCode"], env.Hint)
	}

	e.vars["MINKA_TOKEN"] = "minka_pat_client"
	env, r = e.runJSON("", "areas", "create", "--name", "Own")
	expectCode(t, r, ExitForbidden)
	if env.Meta["apiCode"] != "organizationTeamOnly" || env.Hint != setupHints["organizationTeamOnly"] {
		t.Fatalf("apiCode %v, hint %q", env.Meta["apiCode"], env.Hint)
	}
}

// A Minka without the addresses answers with a page of its web, and then no
// area, person or tool is at fault.
func TestSettingUpAnAreaOnAMinkaWithoutTheAddressesSaysSo(t *testing.T) {
	e := newTestEnv(t)
	older := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=UTF-8")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte("<!DOCTYPE html><html><body>Not found</body></html>"))
	}))
	t.Cleanup(older.Close)
	e.vars["MINKA_HOST"] = older.URL
	f := e.fixture

	for _, args := range [][]string{
		{"areas", "create", "--name", "X"},
		{"people", "add", f.Area.ID, f.Theo.ID},
		{"people", "remove", f.Area.ID, f.Anke.ID},
		{"tools", "list", f.Area.ID},
		{"tools", "add", f.Area.ID, "--type", "board", "--title", "X"},
		{"tools", "rename", f.Area.ID, f.Board.ID, "--title", "X"},
		{"tools", "move", f.Area.ID, f.Board.ID},
		{"tools", "trash", f.Area.ID, f.Board.ID},
	} {
		cannot := settingUp
		if args[0] == "tools" && args[1] == "list" {
			cannot = listingTools
		}
		env, r := e.runJSON("", args...)
		expectCode(t, r, ExitNotFound)
		if env.Hint != olderMinkaHint(cannot) || env.Error != older.URL+" cannot "+cannot+" yet" {
			t.Fatalf("%v: error %q, hint %q", args, env.Error, env.Hint)
		}
	}
}

func TestPeopleAddSaysWhetherSomebodyIsNew(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture

	env := runOK(t, e, "people", "add", f.Area.ID, strings.ToUpper(f.Theo.ID))
	if body := e.lastWriteBody(); len(body) != 1 || body["personId"] != f.Theo.ID {
		t.Fatalf("sent %v", body)
	}
	if env.Summary != "Added Theo to the area" || decode(t, env.Data)["id"] != f.Theo.ID {
		t.Fatalf("summary %q, data %s", env.Summary, env.Data)
	}
	env = runOK(t, e, "people", "add", f.Area.ID, f.Theo.ID)
	if env.Summary != "Theo was in the area already" {
		t.Fatalf("summary %q", env.Summary)
	}
}

func TestPeopleAddNamesTheRefusals(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	e.server.Tokens["minka_pat_client"] = f.Client.ID

	env, r := e.runJSON("", "people", "add", f.Area.ID, f.RetiredAgent.ID)
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "agentRetired" || env.Hint != setupHints["agentRetired"] {
		t.Fatalf("apiCode %v, hint %q", env.Meta["apiCode"], env.Hint)
	}

	e.vars["MINKA_TOKEN"] = "minka_pat_client"
	env, r = e.runJSON("", "people", "add", f.Area.ID, f.Theo.ID)
	expectCode(t, r, ExitNotFound)
	if env.Hint != peopleAddNotFoundHint || slices.Contains(f.Area.MemberIDs, f.Theo.ID) {
		t.Fatalf("hint %q, members %v", env.Hint, f.Area.MemberIDs)
	}
}

func TestPeopleRemoveTakesTheAgentsAlong(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture

	env := runOK(t, e, "people", "remove", f.Area.ID, "me")
	if slices.Contains(f.Area.MemberIDs, f.Bruno.ID) || slices.Contains(f.Area.MemberIDs, f.Agent.ID) {
		t.Fatalf("members %v", f.Area.MemberIDs)
	}
	if env.Summary != "Left the area" || decode(t, env.Data)["areaId"] != f.Area.ID {
		t.Fatalf("summary %q", env.Summary)
	}
}

func TestPeopleRemoveFindsThePersonAmongThePeopleOfTheArea(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture

	env := runOK(t, e, "people", "remove", f.Area.ID, strings.ToUpper(f.Anke.Email))
	if slices.Contains(f.Area.MemberIDs, f.Anke.ID) || slices.Contains(f.Area.MemberIDs, f.RetiredAgent.ID) {
		t.Fatalf("members %v", f.Area.MemberIDs)
	}
	if data := decode(t, env.Data); env.Summary != "Took Anke out of the area" || data["areaId"] != f.Area.ID || data["personId"] != f.Anke.ID {
		t.Fatalf("summary %q, data %v", env.Summary, data)
	}
}

func TestPeopleRemoveNamesTheRefusals(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	f.Area.MemberIDs = []string{f.Bruno.ID, f.Agent.ID}

	env, r := e.runJSON("", "people", "remove", strings.ToUpper(f.Area.ID), "me")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "lastAreaMember" || env.Hint != "An area keeps at least one human on its team. Add somebody else first: minka people add "+f.Area.ID+" <personId>" {
		t.Fatalf("apiCode %v, hint %q", env.Meta["apiCode"], env.Hint)
	}
	env, r = e.runJSON("", "people", "remove", f.Area.ID, f.Theo.ID)
	expectCode(t, r, ExitNotFound)
	if env.Hint != peopleRemoveNotFoundHint {
		t.Fatalf("hint %q", env.Hint)
	}
	writes := len(e.server.WritingRequests())
	_, r = e.runJSON("", "people", "remove", f.Area.ID, "Anke")
	expectCode(t, r, ExitUsage)
	if len(e.server.WritingRequests()) != writes {
		t.Fatal("a name that is no ID was sent")
	}
}

func TestToolsListShowsEveryTypeInOrder(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture

	env := runOK(t, e, "tools", "list", f.Area.ID)
	tools := listOfObjects(t, env.Data)
	if len(tools) < 5 || tools[0]["id"] != f.Board.ID || tools[0]["type"] != "board" || tools[0]["position"] != 1.0 {
		t.Fatalf("tools %v", tools)
	}
	r := e.run("", "tools", "list", f.Area.ID, "--styled")
	expectCode(t, r, ExitOK)
	for _, want := range []string{"POSITION", "TYPE", "1  ", "board", f.Board.ID, f.Board.Title} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("%q is not in:\n%s", want, r.stdout)
		}
	}
	env, r = e.runJSON("", "tools", "list", f.OtherArea.ID)
	expectCode(t, r, ExitNotFound)
	if env.Hint != toolsListNotFoundHint {
		t.Fatalf("hint %q", env.Hint)
	}
}

func TestToolsAddSendsTheTypeAsTyped(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	count := len(listOfObjects(t, runOK(t, e, "tools", "list", f.Area.ID).Data))

	env := runOK(t, e, "tools", "add", f.Area.ID, "--type", "chat", "--title", "Talk")
	if body := e.lastWriteBody(); len(body) != 2 || body["type"] != "chat" || body["title"] != "Talk" {
		t.Fatalf("sent %v", body)
	}
	if data := decode(t, env.Data); data["type"] != "chat" || data["position"] != float64(count+1) {
		t.Fatalf("data %v", data)
	}

	for _, toolType := range []string{"Chat", "forwards"} {
		env, r := e.runJSON("", "tools", "add", f.Area.ID, "--type", toolType, "--title", "Talk")
		expectCode(t, r, ExitValidation)
		if body := e.lastWriteBody(); body["type"] != toolType || env.Meta["apiCode"] != "toolTypeUnknown" || !strings.Contains(env.Error, `"board"`) {
			t.Fatalf("%s: sent %v, apiCode %v, hint %q", toolType, body, env.Meta["apiCode"], env.Hint)
		}
	}

	writes := len(e.server.WritingRequests())
	for _, args := range [][]string{{"--type", "chat"}, {"--title", "Talk"}} {
		_, r := e.runJSON("", append([]string{"tools", "add", f.Area.ID}, args...)...)
		expectCode(t, r, ExitUsage)
	}
	if len(e.server.WritingRequests()) != writes {
		t.Fatal("a tool without a type or a title was sent")
	}
}

func TestToolsRenameNeedsATitle(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture

	env := runOK(t, e, "tools", "rename", f.Area.ID, strings.ToUpper(f.Board.ID), "--title", "Release")
	if f.Board.Title != "Release" || decode(t, env.Data)["title"] != "Release" {
		t.Fatalf("title %q, data %s", f.Board.Title, env.Data)
	}
	writes := len(e.server.WritingRequests())
	_, r := e.runJSON("", "tools", "rename", f.Area.ID, f.Board.ID)
	expectCode(t, r, ExitUsage)
	if len(e.server.WritingRequests()) != writes {
		t.Fatal("a rename without a title was sent")
	}
	env, r = e.runJSON("", "tools", "rename", f.Area.ID, f.OtherBoard.ID, "--title", "X")
	expectCode(t, r, ExitNotFound)
	if env.Hint != toolNotFoundHint {
		t.Fatalf("hint %q", env.Hint)
	}
}

func TestToolsMoveSendsOneNeighbourOrNone(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture

	env := runOK(t, e, "tools", "move", f.Area.ID, f.Files.ID)
	if body := e.lastWriteBody(); len(body) != 0 {
		t.Fatalf("sent %v", body)
	}
	if data := decode(t, env.Data); data["position"] != 1.0 || data["id"] != f.Files.ID {
		t.Fatalf("data %v", data)
	}
	env = runOK(t, e, "tools", "move", f.Area.ID, f.Files.ID, "--after", f.Board.ID)
	if body := e.lastWriteBody(); len(body) != 1 || body["previousToolId"] != f.Board.ID || decode(t, env.Data)["position"] != 2.0 {
		t.Fatalf("sent %v, data %s", body, env.Data)
	}
	runOK(t, e, "tools", "move", f.Area.ID, f.Files.ID, "--before", f.Board.ID)
	if body := e.lastWriteBody(); len(body) != 1 || body["nextToolId"] != f.Board.ID {
		t.Fatalf("sent %v", body)
	}

	env, r := e.runJSON("", "tools", "move", f.Area.ID, f.Files.ID, "--after", f.OtherBoard.ID)
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "toolPlaceUnknown" || env.Hint != "The neighbour has to be another tool the area lists. Its tools: minka tools list "+f.Area.ID {
		t.Fatalf("apiCode %v, hint %q", env.Meta["apiCode"], env.Hint)
	}

	writes := len(e.server.WritingRequests())
	for _, args := range [][]string{
		{"--after", f.Board.ID, "--before", f.Chat.ID},
		{"--after", strings.ToUpper(f.Files.ID)},
		{"--before", "Board"},
	} {
		_, r := e.runJSON("", append([]string{"tools", "move", f.Area.ID, f.Files.ID}, args...)...)
		expectCode(t, r, ExitUsage)
	}
	if len(e.server.WritingRequests()) != writes {
		t.Fatal("a move the CLI refuses was sent")
	}
}

func TestToolsTrashPointsToTheTrash(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture

	env := runOK(t, e, "tools", "trash", f.Area.ID, f.Board.ID)
	if crumbFor(t, env.Breadcrumbs, "trash") != "minka trash list "+f.Area.ID {
		t.Fatalf("breadcrumbs %+v", env.Breadcrumbs)
	}
	if data := decode(t, env.Data); env.Summary != "Moved tool "+f.Board.ID+" to the trash" || data["areaId"] != f.Area.ID || data["toolId"] != f.Board.ID {
		t.Fatalf("summary %q, data %v", env.Summary, data)
	}
	trash := listOfObjects(t, runOK(t, e, "trash", "list", f.Area.ID).Data)
	if !slices.ContainsFunc(trash, func(entry map[string]any) bool {
		return entry["kind"] == "tool" && entry["id"] == f.Board.ID && entry["toolType"] == "board"
	}) {
		t.Fatalf("trash %v", trash)
	}
	_, r := e.runJSON("", "tools", "trash", f.Area.ID, f.Board.ID)
	expectCode(t, r, ExitNotFound)
}
