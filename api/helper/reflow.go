package helper

import (
	"strings"
	"unicode/utf8"
)

// ReflowText rebuilds flowing prose from PDF/DOCX extraction that emits one
// word (one text run) per line (DROID.md fix-list: dokumen AKTIF tapi
// jawaban/sitasi tidak ditemukan). Line-per-word text wrecks the embedding
// semantics — probes scored ~10% cosine even when the question matched the
// document title — and the fragmented chunk is equally unreadable for LLM-1,
// so the model correctly refuses to answer.
//
// Detection first: extraction is only reflowed when most non-empty lines are
// very short (<= 12 runes). Already-flowing text (multi-word lines) is
// returned untouched. Reflowing joins consecutive lines with spaces and
// starts a new paragraph only at real boundaries: a line ending a sentence
// (. ? ! :), a "[page N]" marker (kept as its own paragraph), or an unusually
// long line that is likely flowing prose already.
func ReflowText(text string) string {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if !needsReflow(lines) {
		return text
	}

	var out strings.Builder
	var sentence []string

	flush := func() {
		if len(sentence) == 0 {
			return
		}
		if out.Len() > 0 {
			out.WriteString("\n\n")
		}
		out.WriteString(strings.Join(sentence, " "))
		sentence = nil
	}

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		switch {
		case line == "":
			continue // blank lines are extraction artifacts in line-per-word mode
		case strings.HasPrefix(line, "[page ") && strings.HasSuffix(line, "]"):
			flush()
			if out.Len() > 0 {
				out.WriteString("\n\n")
			}
			out.WriteString(line)
		default:
			sentence = append(sentence, line)
			if strings.HasSuffix(line, ".") || strings.HasSuffix(line, "?") ||
				strings.HasSuffix(line, "!") || strings.HasSuffix(line, ":") ||
				utf8.RuneCountInString(line) >= 80 {
				flush()
			}
		}
	}
	flush()
	return strings.TrimSpace(out.String())
}

// needsReflow reports the line-per-word pathology: at least 8 non-empty
// lines and more than half of them at most 12 runes long.
func needsReflow(lines []string) bool {
	nonEmpty := 0
	short := 0
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		nonEmpty++
		if utf8.RuneCountInString(line) <= 12 {
			short++
		}
	}
	return nonEmpty >= 8 && short*2 > nonEmpty
}
