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
