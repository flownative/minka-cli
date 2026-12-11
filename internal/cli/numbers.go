package cli

import "fmt"

// The answers of a Minka that refuses the number chosen for a new card or
// decision.
const (
	apiCodeCardNumberTaken         = "cardNumberTaken"
	apiCodeCardNumberInvalid       = "cardNumberInvalid"
	apiCodeDecisionNumberTaken     = "decisionNumberTaken"
	apiCodeDecisionNumberInvalid   = "decisionNumberInvalid"
	apiCodeDecisionNumbersMismatch = "decisionNumbersMismatch"
)

// numberSpellingHelp says how a chosen number is written.
const numberSpellingHelp = "A number is spelled as the sequence spells it: in digits, or in base 32 with digits and the letters but I, L, O and U, at most 12 of them, such as 196 or 18Z. A decimal sequence takes no letters, and a number so high the sequence has no room left after it is refused too."

// chosenNumberHint names the way on where Minka refused a chosen number.
func chosenNumberHint(apiCode string) (string, bool) {
	switch apiCode {
	case apiCodeCardNumberTaken:
		return "Nothing was created: a card on the board's number sequence bears this number, in a column or in the archive. Choose a free one, or leave --number out for the next.", true
	case apiCodeDecisionNumberTaken:
		return "Nothing was written: another decision of the tool bears this number, or it was given twice. Choose a free one, or leave the number out for the next: - in its place among several. The numbers in use: minka decisions list <toolId>", true
	case apiCodeCardNumberInvalid, apiCodeDecisionNumberInvalid:
		return "Nothing was written: Minka reads no number of the sequence in it. " + numberSpellingHelp, true
	case apiCodeDecisionNumbersMismatch:
		return "Nothing was written: several decisions take one --number per sentence, in their order, - for one left to the next, or no --number at all.", true
	}
	return "", false
}

// fromEntryNumberHint names the way on where Minka refused the number of an
// entry of --from, counted from 1: --from writes entry by entry, so the
// entries before it are written.
func fromEntryNumberHint(apiCode string, entry int) (string, bool) {
	written := "Nothing was written"
	switch {
	case entry == 2:
		written = "Entry 1 was written (data.created)"
	case entry > 2:
		written = fmt.Sprintf("Entries 1 to %d were written (data.created)", entry-1)
	}
	rerun := fmt.Sprintf("then rerun --from with the list from entry %d on.", entry)
	switch apiCode {
	case apiCodeDecisionNumberTaken:
		return fmt.Sprintf("%s; entry %d and those after it were not. Another decision of the tool bears its number: give it a free one or none, %s The numbers in use: minka decisions list <toolId>", written, entry, rerun), true
	case apiCodeDecisionNumberInvalid:
		return fmt.Sprintf("%s; entry %d and those after it were not. Minka reads no number of the sequence in its number: spell it anew, %s %s", written, entry, rerun, numberSpellingHelp), true
	}
	return "", false
}
