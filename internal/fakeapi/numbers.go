package fakeapi

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// shortIdentifierDigits are the digits of a number in base 32, without I, L,
// O and U; a decimal spelling uses the first ten.
const shortIdentifierDigits = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

// maxChosenDigits keeps a chosen number below the base to the eleventh power,
// the highest the counter of a sequence may move to.
const maxChosenDigits = 11

const chosenNumberInvalid = "A chosen number is spelled as its sequence spells it: digits, or digits and the letters of base 32 without I, L, O and U."

// chosenNumber reads a number chosen for a new card or decision, a string or
// a whole number, and spells it as Minka stores it, leading zeros dropped.
// Empty is none chosen; what is no number of the sequence, in digits for a
// decimal one and in base 32 else, is refused with the code under the
// prefix, such as cardNumberInvalid. So is one of twelve digits without
// leading zeros: behind it the sequence would have no room left to count.
func chosenNumber(w http.ResponseWriter, value any, codePrefix string, decimal bool) (string, bool) {
	var spelling string
	switch typed := value.(type) {
	case nil:
		return "", true
	case string:
		spelling = typed
	case float64:
		if typed != float64(int64(typed)) {
			malformed(w, "A chosen number is a string or a whole number.")
			return "", false
		}
		spelling = strconv.FormatInt(int64(typed), 10)
	default:
		malformed(w, "A chosen number is a string or a whole number.")
		return "", false
	}
	spelling = strings.ToUpper(phpTrim(spelling))
	digits := shortIdentifierDigits
	if decimal {
		digits = digits[:10]
	}
	valid := spelling != "" && len(spelling) <= 12 && strings.TrimLeft(spelling, "0") != ""
	for _, digit := range spelling {
		valid = valid && strings.ContainsRune(digits, digit)
	}
	number := strings.TrimLeft(spelling, "0")
	if !valid || len(number) > maxChosenDigits {
		unprocessable(w, codePrefix+"NumberInvalid", chosenNumberInvalid)
		return "", false
	}
	return number, true
}

// chosenNumberTaken refuses a number that something of the sequence bears.
func chosenNumberTaken(w http.ResponseWriter, codePrefix string) {
	unprocessable(w, codePrefix+"NumberTaken", "Another one bears this number already; choose a free one, or leave the number out for the next.")
}

// suffixTaken says whether one of the short identifiers ends in the number.
func suffixTaken(shortIDs []string, spelling string) bool {
	return slices.ContainsFunc(shortIDs, func(shortID string) bool {
		_, number, found := strings.Cut(shortID, "-")
		return found && sameNumber(number, spelling)
	})
}

// cardShortIDsOf are the short identifiers of a board's cards, those in its
// archive included.
func (s *Server) cardShortIDsOf(board *Board) []string {
	var shortIDs []string
	for _, column := range board.Columns {
		for _, card := range column.Cards {
			shortIDs = append(shortIDs, card.ShortID)
		}
	}
	for _, archived := range s.Archive {
		if slices.Contains(board.Columns, archived.Column) {
			shortIDs = append(shortIDs, archived.Card.ShortID)
		}
	}
	return shortIDs
}

// sequenceCardShortIDsOf are the short identifiers of the cards on every board
// that shares the board's number sequence.
func (s *Server) sequenceCardShortIDsOf(board *Board) []string {
	if board.Prefix == "" {
		return s.cardShortIDsOf(board)
	}
	var shortIDs []string
	for _, other := range s.Boards {
		if other.Prefix == board.Prefix {
			shortIDs = append(shortIDs, s.cardShortIDsOf(other)...)
		}
	}
	return shortIDs
}

// decisionShortIDsOf are the short identifiers of a tool's decisions.
func decisionShortIDsOf(tool *DecisionsTool) []string {
	shortIDs := make([]string, len(tool.Decisions))
	for i, decision := range tool.Decisions {
		shortIDs[i] = decision.ShortID
	}
	return shortIDs
}

// numberChosenIn gives a decision of the tool the number chosen for it, in
// digits; one at or above the counter moves the counter behind it.
func numberChosenIn(tool *DecisionsTool, spelling string) string {
	number, _ := strconv.Atoi(spelling)
	if number >= tool.NextNumber {
		tool.NextNumber = number + 1
	}
	return fmt.Sprintf("%s-%d", tool.Prefix, number)
}
