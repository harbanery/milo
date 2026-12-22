package helper

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// snippetStopwords are the Indonesian question/answer filler words that
// carry no retrieval signal — they never count toward the sentence score
// (docs/my_concern.md §3.3: "skor = jumlah term query yang muncul +
// panjang bersama dengan jawaban").
var snippetStopwords = map[string]bool{
	"yang": true, "untuk": true, "dari": true, "dengan": true, "pada": true,
	"dalam": true, "adalah": true, "bahwa": true, "atau": true, "dan": true,
	"serta": true, "oleh": true, "akan": true, "telah": true, "tidak": true,
	"bisa": true, "dapat": true, "harus": true, "apa": true, "apakah": true,
	"bagaimana": true, "berapa": true, "kapan": true, "siapa": true,
	"mengapa": true, "tolong": true, "saya": true, "kami": true, "kita": true,
	"bapak": true, "ibu": true, "kakak": true, "ada": true, "itu": true,
	"ini": true, "jika": true, "kalau": true, "maka": true, "olehnya": true,
	"seseorang": true, "tersebut": true, "yaitu": true, "yakni": true,
}

// SplitSentences cuts text into sentence units that START and END at
// sentence boundaries (docs/my_concern.md §3.3 P2: a snippet must never
// open on a mid-sentence fragment like "…kerja, maka pegawai berhak…").
// Sentence closers are '.', ';', ':', '?', '!' followed by whitespace or
// the paragraph's end; paragraph breaks close the sentence too, so a
// heading line ("Pasal 8") is its own unit. A FIRST unit that opens with
// a lowercase letter (the chunker's overlap remnant of an older ingest)
// is dropped when more units follow — it is a continuation fragment, not
// a sentence.
func SplitSentences(text string) []string {
	sentences := []string{}
	for _, para := range strings.Split(text, "\n") {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		runes := []rune(para)
		start := 0
		for i, r := range runes {
			if !isSentenceCloser(r) {
				continue
			}
			if i+1 < len(runes) && !isSpaceRune(runes[i+1]) {
				continue // "1.000", "No.17": punctuation glued to the next word
			}
			if s := strings.TrimSpace(string(runes[start : i+1])); s != "" {
				sentences = append(sentences, s)
			}
			start = i + 1
		}
		if s := strings.TrimSpace(string(runes[start:])); s != "" {
			sentences = append(sentences, s)
		}
	}
	if len(sentences) > 1 {
		first := []rune(sentences[0])
		if len(first) > 0 && unicode.IsLower(first[0]) {
			sentences = sentences[1:]
		}
	}
	return sentences
}

// isSentenceCloser reports whether the rune can end a sentence.
func isSentenceCloser(r rune) bool {
	return r == '.' || r == ';' || r == ':' || r == '?' || r == '!'
}

// SnippetWindow picks the excerpt that actually SUPPORTS the answer, not
// the 300 first runes of the chunk (docs/my_concern.md §3.3 P1/P12): the
// sentence with the best term overlap against the user's question and the
// bot's answer is chosen, then neighbouring sentences join while the rune
// budget allows. Empty query/answer scores every sentence alike, so the
// earliest sentence wins — the window then behaves like the old
// front-cut, only sentence-aligned. The result is word-safe truncated to
// maxRunes (never mid-glyph, never mid-word).
func SnippetWindow(text string, query string, answer string, maxRunes int) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if maxRunes <= 0 {
		maxRunes = CitationSnippetMaxRunes
	}
	sentences := SplitSentences(text)
	if len(sentences) == 0 {
		return TruncateWords(text, maxRunes)
	}
	queryTerms := snippetTerms(query)
	answerTerms := snippetTerms(answer)

	best, bestScore := 0, -1
	for i, sentence := range sentences {
		score := sentenceScore(sentence, queryTerms, answerTerms)
		if score > bestScore {
			bestScore, best = score, i
		}
	}

	lo, hi := best, best+1
	total := utf8.RuneCountInString(sentences[best])
	for {
		grew := false
		if hi < len(sentences) {
			if n := utf8.RuneCountInString(sentences[hi]) + 1; total+n <= maxRunes {
				total, hi, grew = total+n, hi+1, true
			}
		}
		if lo > 0 {
			if n := utf8.RuneCountInString(sentences[lo-1]) + 1; total+n <= maxRunes {
				total, lo, grew = total+n, lo-1, true
			}
		}
		if !grew {
			break
		}
	}
	window := strings.Join(sentences[lo:hi], " ")
	return TruncateWords(window, maxRunes)
}

// snippetTerms collects the meaningful terms of a text: lowercase words of
// 4+ letters (outside the stopword set) plus numeric tokens of 2+ digits
// — the "12" of "12 hari kerja" and the "2026" of a regulation year are
// the entities the answer↔snippet agreement is judged on
// (docs/my_concern.md §3.3).
func snippetTerms(text string) map[string]bool {
	terms := map[string]bool{}
	if strings.TrimSpace(text) == "" {
		return terms
	}
	var word []rune
	flushWord := func() {
		if len(word) == 0 {
			return
		}
		token := strings.ToLower(string(word))
		word = nil
		allDigits := true
		for _, r := range token {
			if !unicode.IsDigit(r) {
				allDigits = false
				break
			}
		}
		if allDigits {
			if len(token) >= 2 {
				terms[token] = true
			}
			return
		}
		if len(token) >= 4 && !snippetStopwords[token] {
			terms[token] = true
		}
	}
	for _, r := range text {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			word = append(word, r)
		default:
			flushWord()
		}
	}
	flushWord()
	return terms
}

// sentenceScore weights the answer's terms double against the question's:
// the snippet exists to support the delivered answer, the question only
// disambiguates between candidate sentences.
func sentenceScore(sentence string, queryTerms map[string]bool, answerTerms map[string]bool) int {
	score := 0
	for _, term := range termList(sentence) {
		if answerTerms[term] {
			score += 2
		}
		if queryTerms[term] {
			score++
		}
	}
	return score
}

// termList tokenizes a sentence with the same rules as snippetTerms.
func termList(sentence string) []string {
	words := strings.FieldsFunc(sentence, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	for i, word := range words {
		words[i] = strings.ToLower(word)
	}
	return words
}
