package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// A new card takes the number chosen for it; a taken one exits 9 and says
// how to go on, an empty one is refused before anything is sent.
func TestACardIsCreatedUnderAChosenNumber(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	f.Board.Prefix = "MNK"

	env := runOK(t, e, "cards", "create", "--board", f.Board.ID, "--title", "Moved over", "--number", "18z")
	if body := lastWrite(t, e); body["number"] != "18z" {
		t.Fatalf("body %v", body)
	}
	if card := decode(t, env.Data); card["shortId"] != "MNK-18Z" {
		t.Fatalf("card %v", card)
	}

	env, r := e.runJSON("", "cards", "create", "--board", f.Board.ID, "--title", "Twice", "--number", "18Z")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "cardNumberTaken" || !strings.Contains(env.Hint, "leave --number out for the next") {
		t.Fatalf("taken: %+v", env)
	}
	env, r = e.runJSON("", "cards", "create", "--board", f.Board.ID, "--title", "Odd", "--number", "1U")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "cardNumberInvalid" || !strings.Contains(env.Hint, "but I, L, O and U") {
		t.Fatalf("invalid: %+v", env)
	}

	before := len(e.server.Requests())
	_, r = e.runJSON("", "cards", "create", "--board", f.Board.ID, "--title", "Empty", "--number", " ")
	expectCode(t, r, ExitUsage)
	if sent := len(e.server.Requests()) - before; sent != 0 {
		t.Errorf("%d requests went out for an empty number", sent)
	}
}

// One decision sends its number alone; several send one per sentence, null
// for one left to the next.
func TestDecisionsAreWrittenDownUnderChosenNumbers(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture

	env := runOK(t, e, "decisions", "create", "--tool", f.Decisions.ID, "--title", "Alone", "--number", "40")
	if body := lastWrite(t, e); body["number"] != "40" {
		t.Fatalf("body %v", body)
	}
	if decision := decode(t, env.Data); decision["shortId"] != "DEC-40" {
		t.Fatalf("decision %v", decision)
	}

	env = runOK(t, e, "decisions", "create", "--tool", f.Decisions.ID, "--title", "A", "--title", "B", "--title", "C",
		"--number", "30", "--number", "-", "--number", "50", "--decided-by", "Council")
	numbers, _ := json.Marshal(lastWrite(t, e)["numbers"])
	if string(numbers) != `["30",null,"50"]` {
		t.Fatalf("numbers %s", numbers)
	}
	var shortIDs []string
	for _, decision := range listOfObjects(t, env.Data) {
		shortIDs = append(shortIDs, decision["shortId"].(string))
	}
	if strings.Join(shortIDs, " ") != "DEC-30 DEC-41 DEC-50" {
		t.Fatalf("numbered %v", shortIDs)
	}

	for _, sentences := range []string{"A", "B"} {
		env, r := e.runJSON("", "decisions", "create", "--tool", f.Decisions.ID, "--title", sentences, "--number", "40")
		expectCode(t, r, ExitValidation)
		if env.Meta["apiCode"] != "decisionNumberTaken" || !strings.Contains(env.Hint, "minka decisions list") {
			t.Fatalf("taken: %+v", env)
		}
	}
	env, r := e.runJSON("", "decisions", "create", "--tool", f.Decisions.ID, "--title", "A", "--title", "B", "--number", "60", "--number", "O")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "decisionNumberInvalid" || !strings.Contains(env.Hint, "Nothing was written") {
		t.Fatalf("invalid: %+v", env)
	}
}

// A count of --number other than the sentences', or an empty one, is refused
// before anything is sent.
func TestChosenDecisionNumbersAreCheckedBeforeTheyGoOut(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	for name, args := range map[string][]string{
		"two numbers for one sentence":  {"--title", "A", "--number", "1", "--number", "2"},
		"one number for two sentences":  {"--title", "A", "--title", "B", "--number", "1"},
		"an empty number":               {"--title", "A", "--number", ""},
		"a number beside --from":        {"--from", "-", "--number", "1"},
		"an empty one among several":    {"--title", "A", "--title", "B", "--number", "1", "--number", " "},
		"three numbers for two of them": {"--title", "A", "--title", "B", "--number", "-", "--number", "-", "--number", "-"},
	} {
		before := len(e.server.Requests())
		_, r := e.runJSON(`[{"title":"A"}]`, append([]string{"decisions", "create", "--tool", f.Decisions.ID}, args...)...)
		if r.code != ExitUsage {
			t.Errorf("%s: exit %d, want %d", name, r.code, ExitUsage)
		}
		if sent := len(e.server.Requests()) - before; sent != 0 {
			t.Errorf("%s: %d requests went out", name, sent)
		}
	}
}

// An entry of --from takes its own number and labels, its label IDs in the
// form Minka keeps them.
func TestDecisionsFromAListTakeTheirNumberAndLabels(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	label := e.server.AddLabel(f.Area.ID, "", "Budget", "red")

	list := `[{"title":"E-101","number":"101"},{"title":"E-107","number":107,"labelIds":["` + strings.ToUpper(label.ID) + `"]},{"title":"Next","number":null}]`
	env, r := e.runJSON(list, "decisions", "create", "--tool", f.Decisions.ID, "--from", "-")
	expectCode(t, r, ExitOK)
	written := listOfObjects(t, env.Data)
	if len(written) != 3 || written[0]["shortId"] != "DEC-101" || written[1]["shortId"] != "DEC-107" || written[2]["shortId"] != "DEC-108" {
		t.Fatalf("written %v", written)
	}
	if labels, _ := written[1]["labels"].([]any); len(labels) != 1 {
		t.Fatalf("labels %v", written[1]["labels"])
	}
}

// --from writes entry by entry: a taken number in entry 3 of 5 leaves the
// two before it written and says to rerun from entry 3.
func TestARefusedNumberInAListKeepsTheEntriesBeforeIt(t *testing.T) {
	e := newTestEnv(t)
	f := e.fixture
	runOK(t, e, "decisions", "create", "--tool", f.Decisions.ID, "--title", "Taken", "--number", "40")

	list := `[{"title":"One"},{"title":"Two"},{"title":"Three","number":"40"},{"title":"Four"},{"title":"Five"}]`
	env, r := e.runJSON(list, "decisions", "create", "--tool", f.Decisions.ID, "--from", "-")
	expectCode(t, r, ExitValidation)
	if env.Meta["apiCode"] != "decisionNumberTaken" || strings.Contains(env.Hint, "Nothing was written") ||
		!strings.Contains(env.Hint, "Entries 1 to 2 were written") || !strings.Contains(env.Hint, "from entry 3 on") {
		t.Fatalf("hint %q", env.Hint)
	}
	var data struct {
		Created    []map[string]any `json:"created"`
		NotCreated []string         `json:"notCreated"`
	}
	if err := json.Unmarshal(env.Data, &data); err != nil || len(data.Created) != 2 || strings.Join(data.NotCreated, " ") != "Three Four Five" {
		t.Fatalf("data %s", env.Data)
	}
}
