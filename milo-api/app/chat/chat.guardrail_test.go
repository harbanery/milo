package chat

import (
	"strings"
	"testing"
)

// DROID.md fix-list terbaru (!IMPORTANT guardrail diperketat: "untuk
// guardrail, tolong bisa diperketat seperti kata random seperti kata-kata
// kasar, aneh, terlarang, dan tidak sopan"): a short abuse-heavy message
// is refused deterministically before LLM-1. isImpoliteMessage must catch
// the direct, leet, split, and suffixed forms while leaving legitimate HR
// questions on the RAG flow.
func TestIsImpoliteMessage(t *testing.T) {
	impolite := []string{
		"anjing", "Anjing!", "lo babi", "bgst banget", "dasar tolol",
		"bodoh", "goblok sih", "anjg", "asu", "kntl", "fuck you",
		"an jing",   // split dodge
		"anjingnya", // suffixed/condensed run of a >=5-char token
		"bangsatnya",
	}
	for _, message := range impolite {
		if !isImpoliteMessage(message) {
			t.Errorf("isImpoliteMessage(%q) = false, want true", message)
		}
	}

	polite := []string{
		"berapa jatah cuti tahunan saya?",
		"bagaimana dengan cuti melahirkan",
		"terima kasih banyak Milo",
		"selamat pagi, saya mau tanya cuti",
		"cara mengajukan izin sakit 3 hari itu bagaimana ya?",
		"sebangsa bangsa", // "bangsa" is not an impolite token
	}
	for _, message := range polite {
		if isImpoliteMessage(message) {
			t.Errorf("isImpoliteMessage(%q) = true, want false", message)
		}
	}
}

// DROID.md fix-list terbaru ("untuk kata untuk mengecek seperti 'test'
// bisa balas dengan pembukaan seperti 'ada yang bisa saya bantu' (kurang
// lebih seperti sapaan)"): bare connectivity-check words and random
// keyboard mash match the conversational (greeting) path, while messages
// carrying a real question never do.
func TestIsCheckProbe(t *testing.T) {
	probes := []string{
		"test", "tes", "Tes tes 123", "testing", "cek", "ping",
		"coba", "coba coba", "asdfghjkl", "qwerty", "kjshdkjhs",
	}
	for _, message := range probes {
		if !isCheckProbe(message) {
			t.Errorf("isCheckProbe(%q) = false, want true", message)
		}
	}

	questions := []string{
		"test cuti", "apakah ini test?", "cek status cuti saya",
		"tes pengajuan izin", "coba jelaskan aturan cuti",
		"hmm", "brb", // short fillers are neither probes nor mash
	}
	for _, message := range questions {
		if isCheckProbe(message) {
			t.Errorf("isCheckProbe(%q) = true, want false", message)
		}
	}
}

// isGibberishWord is the "kata aneh/random" half of the guardrail: known
// keyboard runs and >=4-letter vowel-less words, while short fillers and
// real words stay out.
func TestIsGibberishWord(t *testing.T) {
	gibberish := []string{"asdfgh", "kjshdkjh", "qwerty", "zxcvbn", "bcdfg"}
	for _, word := range gibberish {
		if !isGibberishWord(word) {
			t.Errorf("isGibberishWord(%q) = false, want true", word)
		}
	}

	words := []string{"hmm", "brb", "cuti", "test", "halo", "kpn"}
	for _, word := range words {
		if isGibberishWord(word) {
			t.Errorf("isGibberishWord(%q) = true, want false", word)
		}
	}
}

// The tightened guardrail sentence rides the RAG system instruction: the
// model must refuse profanity/forbidden/random content politely, never
// echo the words, and close with [[FLAG: no]] + [[CONF: 0,00]].
func TestSystemInstructionGuardrailTightened(t *testing.T) {
	for _, want := range []string{
		"Guardrail diperketat",
		"kata-kata KASAR",
		"JANGAN menjawab isi pesannya",
		"[[FLAG: no]] dan [[CONF: 0,00]]",
	} {
		if !strings.Contains(systemInstruction, want) {
			t.Errorf("systemInstruction missing %q", want)
		}
	}
}

// The conversational instruction teaches the opener reply for
// connectivity checks ("test"/"tes"/"cek" and random mash) and the calm
// non-echoing response for impolite messages.
func TestConversationalInstructionCheckProbeOpener(t *testing.T) {
	for _, want := range []string{
		"\"test\"/\"tes\"/\"cek\"",
		"Halo! Ada yang bisa saya bantu",
		"kata kasar atau tidak sopan",
		"tanpa membalas ataupun mengulangi",
	} {
		if !strings.Contains(conversationalSystemInstruction, want) {
			t.Errorf("conversationalSystemInstruction missing %q", want)
		}
	}
}

// The deterministic refusal never repeats the abusive words and carries
// the same confidence contract as the [[FLAG: no]] refusal (all zero).
func TestImpoliteRefusalTextNeverEchoesAbuse(t *testing.T) {
	for _, word := range []string{"anjing", "babi", "tolol", "fuck"} {
		if strings.Contains(strings.ToLower(impoliteRefusalText), word) {
			t.Errorf("impoliteRefusalText echoes the abusive word %q", word)
		}
	}
	if !strings.Contains(impoliteRefusalText, "sopan") {
		t.Errorf("impoliteRefusalText should ask for polite language, got %q", impoliteRefusalText)
	}
}
