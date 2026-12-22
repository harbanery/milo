package chat

import "testing"

// DROID.md fix-list terbaru ("kalau sapaan atau hal yang berkaitan seperti
// selamat pagi, siang, sore, malam, sampai jumpa tolong dijawab"): a
// greeting/farewell is answered on ANY turn — no prior-citations gate —
// while longer, question-like messages keep the retrieval flow.
func TestIsGreeting(t *testing.T) {
	greetings := []string{
		"selamat pagi", "Selamat Pagi", "selamat pagi!", "selamat siang ya",
		"selamat sore", "selamat malam", "pagi", "Pagi!", "malam", "siang",
		"sampai jumpa", "Sampai jumpa ya", "sampai bertemu lagi",
		"assalamualaikum", "selamat beristirahat",
		// DROID.md fix-list terbaru (behaviour FAQ, contoh "misalkan halo"):
		// sapaan telanjang dibalas di giliran mana pun.
		"halo", "Halo!", "hai", "hello", "halo pagi",
	}
	for _, message := range greetings {
		if !isGreeting(message) {
			t.Errorf("isGreeting(%q) = false; want true (sapaan harus dijawab)", message)
		}
	}

	notGreetings := []string{
		// Real questions that merely contain a greeting/time word keep the
		// retrieval flow.
		"selamat pagi, saya mau tanya cuti tahunan",
		"jam berapa malam ini kantor tutup",
		"selamat pagi bagaimana prosedur klaim kesehatan",
		// A greeting that opens a REAL question is not a bare greeting
		// (behaviour FAQ: pertanyaan tetap jalan ke retrieval, bukan balasan
		// basa-basi).
		"halo saya mau tanya cuti",
		"halo apakah gajian tanggal berapa",
		// Courtesy follow-ups are NOT greetings (docs/my_concern_greetings.md
		// Opsi B: "terima kasih"/"oke" kini dijawab jalur isPureSmallTalk
		// TANPA syarat sitasi — bukan lagi gate sitasi
		// isConversationalFollowUp — tetap bukan sapaan isGreeting).
		"terima kasih", "oke",
		// Random short words that are neither greeting nor courtesy.
		"cuti", "gaji",
	}
	for _, message := range notGreetings {
		if isGreeting(message) {
			t.Errorf("isGreeting(%q) = true; want false (pertanyaan/kata biasa bukan sapaan)", message)
		}
	}
}
