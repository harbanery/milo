package helper

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// EscapeLike escapes LIKE/ILIKE wildcard characters in user input.
func EscapeLike(input string) string {
	input = strings.ReplaceAll(input, `\`, `\\`)
	input = strings.ReplaceAll(input, `%`, `\%`)
	input = strings.ReplaceAll(input, `_`, `\_`)
	return input
}

// Truncate cuts a string to at most max runes.
func Truncate(input string, max int) string {
	runes := []rune(input)
	if len(runes) <= max {
		return input
	}
	return string(runes[:max])
}

// Sha256Hex returns the lowercase hex SHA-256 digest of a string.
func Sha256Hex(input string) string {
	digest := sha256.Sum256([]byte(input))
	return hex.EncodeToString(digest[:])
}

// FirstName returns the title-cased first word of a full name, so the
// welcome greeting can address the user naturally (DROID.md):
// "ARIF RACHMAN" -> "Arif", "budi santoso" -> "Budi".
func FirstName(fullname string) string {
	fields := strings.Fields(strings.TrimSpace(fullname))
	if len(fields) == 0 {
		return ""
	}
	first := []rune(fields[0])
	if len(first) == 0 {
		return ""
	}
	first[0] = []rune(strings.ToUpper(string(first[0])))[0]
	for i := 1; i < len(first); i++ {
		first[i] = []rune(strings.ToLower(string(first[i])))[0]
	}
	return string(first)
}
