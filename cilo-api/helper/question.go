package helper

import (
	"strings"
	"unicode"
)

// Question normalization for the L1 answer-cache identity
// (docs/my_concern_answer.md Langkah 1): the Redis answer cache used to key
// on the HISTORY-ENRICHED embedding query, so two users asking the exact
// same question never shared an entry. The key now hashes the NORMALIZED
// QUESTION instead — lowercase, edge punctuation stripped, whitespace
// collapsed — so "Cara mengajukan cuti?" and "cara mengajukan cuti" land on
// one entry. The enriched query still feeds the embedding itself; only the
// cache identity changed.

// NormalizeQuestion canonicalizes a user question for cache identity:
// lowercase, surrounding punctuation/symbols trimmed, inner whitespace
// runs collapsed to single spaces. Letters, digits, and inner punctuation
// stay (they can change the meaning); only the noise that keyboards add
// differently each time is removed. Returns "" when nothing but noise
// remains.
func NormalizeQuestion(text string) string {
	lowered := strings.ToLower(strings.TrimSpace(text))
	if lowered == "" {
		return ""
	}
	trimmed := strings.TrimFunc(lowered, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	return strings.Join(strings.Fields(trimmed), " ")
}

// referenceTokens are words that make a message DEPEND on its conversation
// context (docs/my_concern_answer.md Langkah 3 — IsSelfContained): a
// question like "kalau yang itu bagaimana?" or "lanjutkan penjelasannya"
// only means something against the previous turns, so its answer must not
// be served from (or written to) a question-keyed cache shared across
// conversations — such turns keep the context-scoped (embedding-query)
// cache key instead.
var referenceTokens = map[string]struct{}{
	"tersebut": {}, "itu": {}, "ini": {}, "tadi": {}, "tdi": {},
	"begitu": {}, "begini": {}, "terakhir": {}, "sebelumnya": {},
	"lanjut": {}, "lanjutkan": {}, "lanjutan": {}, "sambung": {},
	"sambungkan": {}, "ulang": {}, "ulangi": {},
}

// referencePhrases are multi-word context pointers the token list cannot
// catch ("hal ini" as a unit, "kalau begitu" as a unit).
var referencePhrases = []string{
	"hal ini", "kalau begitu", "jika begitu", "yang tadi", "hal tersebut",
	"masih tentang", "soalnya", "maksud saya", "maksudku",
}

// IsSelfContained reports whether the question stands on its own — it
// names its own subject instead of pointing at earlier turns
// (docs/my_concern_answer.md Langkah 3): fewer than 4 words (after
// stripping reference-only fillers) is too short to carry a subject, and
// any reference token/phrase ("itu", "tersebut", "lanjutkan", "kalau
// begitu") marks a context-dependent turn. Aggressive on purpose: a
// false "not self-contained" only falls back to the context-scoped cache
// key (still correct), while a false "self-contained" would replay an
// answer whose meaning depended on a different conversation.
func IsSelfContained(question string) bool {
	var builder strings.Builder
	for _, r := range strings.ToLower(question) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == ' ' {
			builder.WriteRune(r)
		}
	}
	normalized := strings.Join(strings.Fields(builder.String()), " ")
	if normalized == "" {
		return false
	}
	for _, phrase := range referencePhrases {
		if strings.Contains(normalized, phrase) {
			return false
		}
	}
	words := strings.Split(normalized, " ")
	substantive := 0
	for _, word := range words {
		if _, isReference := referenceTokens[word]; isReference {
			return false
		}
		substantive++
	}
	return substantive >= 4
}
