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

// TruncateWords cuts a string to at most max runes WITHOUT chopping a word
// mid-way (DROID.md fix-list: "snippet ... juga tolong diperbaiki"): the cut
// backs off to the last whitespace, and a cut string is marked with an
// ellipsis so the reader knows it continues. Strings that already fit come
// back untouched (no ellipsis).
func TruncateWords(input string, max int) string {
	runes := []rune(input)
	if len(runes) <= max {
		return input
	}
	cut := runes[:max]
	for i := len(cut) - 1; i > max/2; i-- {
		if isSpaceRune(cut[i]) {
			cut = cut[:i]
			break
		}
	}
	trimmed := strings.TrimRightFunc(string(cut), isSpaceRune)
	if trimmed == "" { // one huge word: fall back to a hard cut
		trimmed = strings.TrimRight(string(cut), " \t\r\n")
	}
	return trimmed + "…"
}

func isSpaceRune(r rune) bool {
	return r == ' ' || r == '\t' || r == '\r' || r == '\n'
}

// JoinChunkContents concatenates the raw contents of chunks that belong to
// ONE quoted paragraph, dropping the duplicated tail/head the chunker seeds
// (ChunkOverlapChars runes of overlap). Without this, a citation snippet of
// two consecutive chunks repeats the same ~150 runes (DROID.md fix-list:
// snippet diperbaiki).
func JoinChunkContents(contents []string, overlap int) string {
	joined := ""
	for _, raw := range contents {
		text := strings.TrimSpace(raw)
		if text == "" {
			continue
		}
		if joined == "" {
			joined = text
			continue
		}
		joined = strings.TrimSpace(joined + dropOverlap(joined, text, overlap))
	}
	return joined
}

// dropOverlap returns next prefixed by a single space with the longest
// suffix(prev)/prefix(next) duplication of at most `overlap` runes removed;
// next verbatim (space-prefixed) when there is no such duplication.
func dropOverlap(prev string, next string, overlap int) string {
	prevRunes := []rune(prev)
	nextRunes := []rune(next)
	limit := overlap
	if limit > len(prevRunes) {
		limit = len(prevRunes)
	}
	if limit > len(nextRunes) {
		limit = len(nextRunes)
	}
	for k := limit; k > 0; k-- {
		if string(prevRunes[len(prevRunes)-k:]) == string(nextRunes[:k]) {
			// The remainder often opens with the separator space the chunker
			// inserted — re-add exactly one space, never two.
			return " " + strings.TrimLeft(string(nextRunes[k:]), " \t\r\n")
		}
	}
	return " " + next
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
