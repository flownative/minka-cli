package fakeapi

import (
	"net/http/httptest"
	"strings"
	"testing"
)

// Minka looks for control and direction characters in the text as it was
// sent, before it trims, misses or measures anything; what holds an emoji
// together passes.
func TestAReactionIsHeldAgainstTheRulesOfMinka(t *testing.T) {
	const control = "reactionHasControlCharacters"
	england := "\U0001f3f4\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f"
	for name, c := range map[string]struct{ sent, kept, refusal string }{
		"an emoji":                     {"👍", "👍", ""},
		"a word between spaces":        {" yes ", "yes", ""},
		"a family joined":              {"👩\u200d👧", "👩\u200d👧", ""},
		"the flag of England":          {england, england, ""},
		"a letter composed":            {"e\u0301", "\u00e9", ""},
		"twenty letters once composed": {strings.Repeat("e\u0301", 20), strings.Repeat("\u00e9", 20), ""},
		"a direction override":         {"a\u202eb", "", control},
		"a non-joiner":                 {"a\u200cb", "", control},
		"a language tag":               {"a\U000e0001", "", control},
		"a line break at the end":      {"yes\n", "", control},
		"nothing but a line break":     {"\n", "", control},
		"a control in a text too long": {strings.Repeat("x", 21) + "\x07", "", control},
		"an override in one too long":  {strings.Repeat("x", 21) + "\u202e", "", control},
		"bytes that are no text":       {"a\xff", "", control},
		"nothing but spaces":           {"  ", "", "reactionMissing"},
		"a text too long":              {strings.Repeat("x", 21), "", "reactionTooLong"},
	} {
		answer := httptest.NewRecorder()
		kept, ok := validReaction(answer, c.sent)
		if kept != c.kept || ok != (c.refusal == "") || !strings.Contains(answer.Body.String(), c.refusal) {
			t.Errorf("%s: kept %q, %s, want %q %s", name, kept, answer.Body, c.kept, c.refusal)
		}
	}
}
