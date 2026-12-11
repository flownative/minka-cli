package fakeapi

import (
	"net/http"
	"testing"
)

// A card takes a free number spelled as the sequence spells it; a number
// another card bears, or one that is no number, is refused and writes nothing.
func TestACardTakesAFreeNumber(t *testing.T) {
	s, f := newSpeakingArea(t)
	f.Board.Prefix = "MNK"
	path := "/api/v1/boards/" + f.Board.ID + "/cards"

	got, card := answerTo(t, s, f.Token, http.MethodPost, path, `{"title":"Chosen","number":"18z"}`)
	if got != "201" || card["shortId"] != "MNK-18Z" {
		t.Fatalf("a free number: %s, %v", got, card["shortId"])
	}
	for _, c := range []struct{ name, body, want string }{
		{"taken, under leading zeros", `{"title":"Twice","number":"018Z"}`, "422 cardNumberTaken"},
		{"a letter base 32 leaves out", `{"title":"Odd","number":"1U"}`, "422 cardNumberInvalid"},
		{"zero", `{"title":"Zero","number":"0"}`, "422 cardNumberInvalid"},
		{"neither text nor whole number", `{"title":"List","number":[1]}`, "400 malformedBody"},
	} {
		if got, _ := answerTo(t, s, f.Token, http.MethodPost, path, c.body); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// A decision takes a chosen number alone and in a batch, one per sentence or
// null for the next; one at or above the counter moves the counter behind it.
func TestADecisionTakesAFreeNumber(t *testing.T) {
	s, f := newSpeakingArea(t)
	tool := "/api/v1/decisions-tools/" + f.Decisions.ID

	got, alone := answerTo(t, s, f.Token, http.MethodPost, tool+"/decisions", `{"title":"Alone","number":40}`)
	if got != "201" || alone["shortId"] != "DEC-40" {
		t.Fatalf("a chosen number: %s, %v", got, alone["shortId"])
	}
	if got, zeros := answerTo(t, s, f.Token, http.MethodPost, tool+"/decisions", `{"title":"Zeros","number":"014"}`); got != "201" || zeros["shortId"] != "DEC-14" {
		t.Errorf("leading zeros: %s, %v, want DEC-14", got, zeros["shortId"])
	}
	if got, _ := answerTo(t, s, f.Token, http.MethodPost, tool+"/decisions", `{"title":"Again","number":"40"}`); got != "422 decisionNumberTaken" {
		t.Errorf("a number taken: %s", got)
	}
	for _, c := range []struct{ name, body, want string }{
		{"one number short", `{"titles":["A","B"],"numbers":["50"]}`, "422 decisionNumbersMismatch"},
		{"one taken", `{"titles":["A","B"],"numbers":["50","40"]}`, "422 decisionNumberTaken"},
		{"one twice", `{"titles":["A","B"],"numbers":["50","50"]}`, "422 decisionNumberTaken"},
		{"one unreadable", `{"titles":["A","B"],"numbers":["50","I"]}`, "422 decisionNumberInvalid"},
		{"letters in a decimal sequence", `{"titles":["A","B"],"numbers":["50","1A"]}`, "422 decisionNumberInvalid"},
		{"no list", `{"titles":["A","B"],"numbers":"50"}`, "400 malformedBody"},
	} {
		if got, _ := answerTo(t, s, f.Token, http.MethodPost, tool+"/decisions/batch", c.body); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	got, written := answerTo(t, s, f.Token, http.MethodPost, tool+"/decisions/batch", `{"titles":["A","B"],"numbers":["30",null]}`)
	decisions, _ := written["decisions"].([]any)
	if got != "201" || len(decisions) != 2 {
		t.Fatalf("a batch: %s, %v", got, written)
	}
	if first, second := decisions[0].(map[string]any)["shortId"], decisions[1].(map[string]any)["shortId"]; first != "DEC-30" || second != "DEC-41" {
		t.Errorf("a batch numbered %v and %v, want DEC-30 below the counter and DEC-41 behind 40", first, second)
	}
}

// A number of twelve digits leaves the sequence no room to count on and is
// refused, leading zeros aside, in base 32 and in decimal alike.
func TestAChosenNumberLeavesTheSequenceRoom(t *testing.T) {
	s, f := newSpeakingArea(t)
	f.Board.Prefix = "MNK"
	cards := "/api/v1/boards/" + f.Board.ID + "/cards"
	decisions := "/api/v1/decisions-tools/" + f.Decisions.ID + "/decisions"
	for _, c := range []struct{ name, path, body, want string }{
		{"eleven digits in base 32", cards, `{"title":"Room","number":"ZZZZZZZZZZZ"}`, "201"},
		{"twelve digits in base 32", cards, `{"title":"Full","number":"100000000000"}`, "422 cardNumberInvalid"},
		{"eleven digits under a leading zero", cards, `{"title":"Zero","number":"0YYYYYYYYYYY"}`, "201"},
		{"eleven digits in decimal", decisions, `{"title":"Room","number":"99999999999"}`, "201"},
		{"twelve digits in decimal", decisions, `{"title":"Full","number":100000000000}`, "422 decisionNumberInvalid"},
	} {
		if got, _ := answerTo(t, s, f.Token, http.MethodPost, c.path, c.body); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}

// A board of a decimal sequence takes digits only, and a number a card bears
// on another board of the same sequence is taken, though nobody sees that one.
func TestACardTakesANumberOfItsSequence(t *testing.T) {
	s, f := newSpeakingArea(t)
	f.Board.Prefix, f.Board.DecimalNumbers = "MNK", true
	f.OtherBoard.Prefix, f.OtherBoard.DecimalNumbers = "MNK", true
	f.OtherCard.ShortID = "MNK-7"
	path := "/api/v1/boards/" + f.Board.ID + "/cards"

	for _, c := range []struct{ name, body, want string }{
		{"letters in a decimal sequence", `{"title":"Odd","number":"1A"}`, "422 cardNumberInvalid"},
		{"taken on another board of the sequence", `{"title":"Twice","number":"07"}`, "422 cardNumberTaken"},
		{"free in the sequence", `{"title":"Free","number":"12"}`, "201"},
	} {
		if got, _ := answerTo(t, s, f.Token, http.MethodPost, path, c.body); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	f.OtherBoard.Prefix = "SEC"
	if got, _ := answerTo(t, s, f.Token, http.MethodPost, path, `{"title":"Apart","number":"7"}`); got != "201" {
		t.Errorf("a number of a board of another sequence: %s, want 201", got)
	}
}
