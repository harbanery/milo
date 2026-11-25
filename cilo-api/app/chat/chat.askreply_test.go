package chat

import (
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
)

// DROID.md fix-list terbaru (follow-up flag ask): "saat user menjawab yes
// (iya, betul, benar dan lainnya) maka harus konfirmasi pertanyaan bot
// sebelumnya dan melanjutkan pertanyaan tersebut tanpa perlu menjawab lagi,
// namun jika user menjawab no (tidak, bukan, dan lainnya) maka bertanya
// lagi yang mendekati atau response refused answer dengan contact card".
// askReplyKind mengklasifikasikan jawaban pendek ya/tidak atas klarifikasi
// yang tertunda — normalisasi huruf kecil tanpa tanda baca/angka, filler
// diabaikan, maksimal 4 kata, dan tepat satu polaritas.
func TestAskReplyKind(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"iya", "iya", "yes"},
		{"ya", "ya", "yes"},
		{"betul dengan kapital dan tanda seru", "Betul!!", "yes"},
		{"benar sekali", "benar sekali", "yes"},
		{"frasa iya betul", "iya betul", "yes"},
		{"ya sudah, oh iya", "oh iya, ya sudah", "yes"},
		{"yap persis", "yap persis", "yes"},
		{"memang benar", "memang benar", "yes"},
		{"tidak", "tidak", "no"},
		{"bukan", "Bukan.", "no"},
		{"bukan itu kak", "bukan itu kak", "no"},
		{"salah", "salah", "no"},
		{"nggak, beda", "nggak, beda", "no"},
		{"frasa tidak bukan", "tidak, bukan", "no"},
		{"campuran iya tapi bukan", "iya tapi bukan", ""},
		{"kalimat panjang bukan jawaban", "sepertinya iya memang benar seperti itu semua", ""},
		{"pertanyaan pengetahuan", "berapa hari cuti tahunan", ""},
		{"sapaan", "selamat pagi", ""},
		{"kosong", "!!!", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := askReplyKind(tc.in); got != tc.want {
				t.Errorf("askReplyKind(%q) = %q, ingin %q", tc.in, got, tc.want)
			}
		})
	}
}

// askReplayContext membawa jawaban klarifikasi ke pipeline: embedding
// memakai pertanyaan asli + teks klarifikasi, dan blok prompt memberi
// instruksi polaritas (yes = konfirmasi lalu jawab, no = ask lain yang
// lebih mendekati / refused).
func TestAskReplayContext(t *testing.T) {
	base := askReplayContext{
		Question: "Bagaimana prosedur klaim kesehatan?",
		Ask:      "Maksudnya klaim rawat inap atau rawat jalan?",
		Reply:    "iya",
		Affirm:   true,
	}

	if got, want := base.embedText(), "Bagaimana prosedur klaim kesehatan? Maksudnya klaim rawat inap atau rawat jalan?"; got != want {
		t.Errorf("embedText = %q, ingin %q", got, want)
	}

	yesBlock := base.promptBlock()
	if !strings.Contains(yesBlock, "TERJAWAB") || !strings.Contains(yesBlock, "jangan tanya ulang") || !strings.Contains(yesBlock, base.Ask) {
		t.Errorf("blok prompt yes harus memuat konfirmasi & instruksi lanjut, got %q", yesBlock)
	}

	no := base
	no.Reply = "bukan"
	no.Affirm = false
	noBlock := no.promptBlock()
	if !strings.Contains(noBlock, "SALAH") || !strings.Contains(noBlock, "[[FLAG: ask]]") || !strings.Contains(noBlock, "[[FLAG: no]]") {
		t.Errorf("blok prompt no harus meminta ask lain atau refused, got %q", noBlock)
	}
}

// buildAskedAnswer menandai giliran klarifikasi (IsAsk) supaya SendMessage
// mencatat pending ask di Redis — properti lain (terjawab, tanpa sitasi,
// tanpa chips/kontak) tetap sama.
func TestBuildAskedAnswerMarksIsAsk(t *testing.T) {
	u := &chatUseCase{Log: logrus.New()}
	answer := u.buildAskedAnswer("Maksudnya rawat inap atau rawat jalan?", 0.62, 0.5, 120, 40, "test-session", "TEST")
	if !answer.IsAsk {
		t.Error("jawaban ask harus membawa IsAsk=true (pending ask di Redis)")
	}
	if !answer.Answered || answer.Source != "RAG" {
		t.Errorf("ask = answered %v source %s; ingin true/RAG", answer.Answered, answer.Source)
	}
	if len(answer.Citations) != 0 {
		t.Errorf("ask tidak membawa sitasi, got %d", len(answer.Citations))
	}
	if answer.Confidence != averageConfidence(0.62, 0.5) {
		t.Errorf("confidence = %v, ingin rata-rata embedding/answer", answer.Confidence)
	}
}

// Pending ask di Redis bersifat best-effort: tanpa klien Redis (mis. unit
// test), loadPendingAsk mengembalikan nil dan store/clear tidak panic.
func TestPendingAskWithoutRedis(t *testing.T) {
	u := &chatUseCase{Log: logrus.New()}
	if got := u.loadPendingAsk(42, "test-session", "TEST"); got != nil {
		t.Errorf("loadPendingAsk tanpa Redis = %+v, ingin nil", got)
	}
	u.storePendingAsk(42, "q", "a", "test-session", "TEST")
	u.clearPendingAsk(42, "test-session", "TEST")
	if key := pendingAskKey(42); key != "chatbot:ask:42" {
		t.Errorf("pendingAskKey = %q, ingin chatbot:ask:42", key)
	}
}
