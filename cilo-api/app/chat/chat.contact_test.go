package chat

import (
	"strings"
	"testing"
)

// DROID.md fix-list terbaru ("apabila user ingin meminta kontak, fallback
// error, refusal, atau sesuatu yang ada contact card, tolong dikirimkan
// contact card-nya dan tergantung dari kategori di conversation tersebut
// (jika tidak ada kategori maka contact card yang default)"): kategori
// kartu kontak = kategori giliran (tercatat sebagai kategori percakapan
// oleh giliran ini) → kategori yang sudah ada di percakapan → default.
func TestTurnContactCategory(t *testing.T) {
	discussed := int64(7)
	conversation := int64(12)

	if got := turnContactCategory(&discussed, &conversation); got == nil || *got != 7 {
		t.Errorf("kategori giliran menang, got %v", got)
	}
	if got := turnContactCategory(nil, &conversation); got == nil || *got != 12 {
		t.Errorf("tanpa kategori giliran, kategori percakapan dipakai, got %v", got)
	}
	if got := turnContactCategory(nil, nil); got != nil {
		t.Errorf("keduanya kosong → default (nil), got %v", got)
	}
}

// DROID.md fix-list terbaru ("apabila tidak ada flag kritik, tolong tidak
// tampilkan contact card, tapi untuk fallback, penolakan dan user ingin
// menghubungi kontak tetap muncul contact card"): kartu pada jawaban
// terjawab hanya milik giliran [[FLAG: kritik]] — pujian, nada netral,
// flag tak dikenal, dan giliran tanpa flag tidak membawa kartu (jalur
// fallback/penolakan/intent-kontak memasang kartunya sendiri, bukan lewat
// flag ini).
func TestWantsContactCard(t *testing.T) {
	if !wantsContactCard("kritik") {
		t.Error("flag kritik harus menampilkan contact card")
	}
	for _, flag := range []string{"", "pujian", "ok", "yes", "no", "ask", "sitasi"} {
		if wantsContactCard(flag) {
			t.Errorf("flag %q tidak boleh menampilkan contact card", flag)
		}
	}
}

// DROID.md fix-list terbaru ("user ingin menghubungi kontak tetap muncul
// contact card"): a user message that asks to REACH someone ("apabila ada
// response dari user untuk menghubungi ke siapa") makes the reply carry
// the related category's contact card — contactIntent detects the
// contact-channel wording of the question.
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
