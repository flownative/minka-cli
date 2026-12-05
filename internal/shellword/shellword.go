// Package shellword writes a value into a command line a shell will read.
package shellword

import "strings"

// Quote is an argument as a shell reads it back unchanged: a plain word as it
// is, anything else in single quotes.
func Quote(arg string) string {
	plain := arg != "" && strings.IndexFunc(arg, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("@%+=:,./_-", r))
	}) < 0
	if plain {
		return arg
	}
	return "'" + strings.ReplaceAll(arg, "'", `'\''`) + "'"
}
