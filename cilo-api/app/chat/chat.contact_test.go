package chat

import (
	"strings"
	"testing"
)

// DROID.md fix-list (contact card): a user message that asks to REACH
// someone ("apabila ada response dari user untuk menghubungi ke siapa")
// makes the reply carry the related category's contact card —
// contactIntent detects the contact-channel wording of the question.
func TestContactIntent(t *testing.T) {
	positive := []string{
		"Saya mau menghubungi siapa untuk urusan cuti?",
		"bagaimana cara menghubungi bagian SDM?",
		"siapa yang bisa dihubungi kalau slip gaji salah?",
		"nomor telepon HRD apa ya?",
		"kasih kontak pic gaji dong",
		"email helpdesk kepegawaian apa?",
		"no telp bagian kepegawaian",
		"boleh minta whatsapp SDM?",
		"Bagaimana cara kontak bagian umum?", // case-insensitive
	}
	for _, message := range positive {
		if !contactIntent(message) {
			t.Errorf("harus terdeteksi intent kontak: %q", message)
		}
	}

	negative := []string{
		"Berapa jatah cuti tahunan saya?",
		"Apa itu CTOD?",
		"Bagaimana prosedur pengajuan klaim kesehatan?",
		"Jelaskan teknik Pomodoro",
		"",
	}
	for _, message := range negative {
		if contactIntent(message) {
			t.Errorf("bukan intent kontak: %q", message)
		}
	}
}

// DROID.md fix-list: the contact card rides its own closing bubble and the
// constant contact-hint paragraph is frozen at the end of the stored answer
// so the history replay can detect and re-attach the card; a nil card is a
// no-op (no orphan hint paragraph).
func TestAppendContactSupport(t *testing.T) {
	card := &ContactCardData{CategoryName: "Kepegawaian & HR", ContactName: "Budi", Phone: "0812-3456-7890"}

	bubbles, answer := appendContactSupport([]Bubble{{Type: BubbleText, Text: "Jawaban."}}, "Jawaban.", card)

	if len(bubbles) != 2 || bubbles[1].Type != BubbleContact || bubbles[1].Contact != card {
		t.Fatalf("bubble contact harus ditambahkan terakhir, got %+v", bubbles)
	}
	if !strings.HasSuffix(answer, fallbackContactHint) || !strings.HasPrefix(answer, "Jawaban.") {
		t.Fatalf("hint kontak harus membuntuti teks jawaban tersimpan, got %q", answer)
	}

	// Nil card: no bubble, no hint.
	bubbles, answer = appendContactSupport([]Bubble{{Type: BubbleText, Text: "Jawaban."}}, "Jawaban.", nil)
	if len(bubbles) != 1 || answer != "Jawaban." {
		t.Fatalf("kartu nil harus no-op, got %+v / %q", bubbles, answer)
	}
}

// DROID.md fix-list: the replay splits the stored answer on the trailing
// contact-hint paragraph — present (contact-seeking reply) vs absent
// (ordinary reply).
func TestTrailingContactHint(t *testing.T) {
	stored := "Paragraf satu.\n\nParagraf dua.\n\n" + fallbackContactHint

	body, hasContact := trailingContactHint(stored)
	if !hasContact || body != "Paragraf satu.\n\nParagraf dua." {
		t.Fatalf("hint kontak buntutan harus terpotong, got %q / %v", body, hasContact)
	}

	body, hasContact = trailingContactHint("Jawaban biasa tanpa kontak.")
	if hasContact || body != "Jawaban biasa tanpa kontak." {
		t.Fatalf("jawaban tanpa kontak harus utuh, got %q / %v", body, hasContact)
	}
}
