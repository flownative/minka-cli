package fakeapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestARefusalCarriesTheWordsOfMinka(t *testing.T) {
	s, f := newSpeakingArea(t)
	const (
		notAMember = "Only a member of the area who may see it can be named on it."
		voteNote   = "The note on the votes of a decision is one line of at most 100 characters."
	)
	event := "/events/" + f.WeeklyEvent.ID
	decisions := "/decisions-tools/" + f.Decisions.ID + "/decisions"
	for name, c := range map[string]struct {
		method, path string
		body         map[string]any
		got, message string
	}{
		"a stranger on an event":      {http.MethodPatch, event, map[string]any{"participantIds": []string{f.Stranger.ID}}, "422 personNotAnAreaMember", notAMember},
		"a participant that is no ID": {http.MethodPatch, event, map[string]any{"participantIds": []string{"nobody"}}, "422 personNotAnAreaMember", notAMember},
		"a vote note too long":        {http.MethodPost, decisions, map[string]any{"title": "T", "votes": strings.Repeat("x", 101)}, "422 decisionVotesTooLong", voteNote},
		"a vote note of two lines":    {http.MethodPost, decisions, map[string]any{"title": "T", "votes": "5\n1"}, "422 decisionVotesHasControlCharacters", voteNote},
	} {
		answer := callSeries(t, s, f.Token, c.method, c.path, c.body)
		refusal, _ := answer.body["error"].(map[string]any)
		if answer.got != c.got || refusal["message"] != c.message {
			t.Errorf("%s: %s %q, want %s %q", name, answer.got, refusal["message"], c.got, c.message)
		}
	}
}
