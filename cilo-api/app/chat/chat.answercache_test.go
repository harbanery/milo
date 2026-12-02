package chat

import (
	"strings"
	"testing"

	"github.com/cilo-chatbot/cilo-api/helper"
)

// docs/my_concern_answer.md Langkah 1: kunci cache L1 = hash PERTANYAAN
// ternormalisasi untuk pertanyaan yang berdiri sendiri (lintas
// percakapan berbagi entri), hash query embedding untuk pertanyaan yang
// bergantung konteks — yang kini ber-scope conversation + anchor window
// (docs/my_concern_part3.md §5.7 — C5).
func TestAnswerCacheKey(t *testing.T) {
	selfKey := answerCacheKey("Cara mengajukan cuti tahunan?", "riwayat: ... cara mengajukan cuti tahunan?", "7", 1, 10)
	if !strings.Contains(selfKey, ":q:") {
		t.Fatalf("pertanyaan mandiri harus memakai kunci :q:, got %s", selfKey)
	}
	if !strings.HasSuffix(selfKey, helper.Sha256Hex(helper.NormalizeQuestion("Cara mengajukan cuti tahunan?"))) {
		t.Fatalf("kunci :q: harus hash pertanyaan ternormalisasi, got %s", selfKey)
	}
	// Variasi kapital/tanda/spasi dari pertanyaan yang sama → kunci sama
	// (conversation/anchor tidak masuk kunci mandiri — dipakai bersama).
	sameKey := answerCacheKey("cara mengajukan  cuti tahunan", "riwayat lain: beda", "7", 99, 999)
	if selfKey != sameKey {
		t.Fatalf("variasi kecil pertanyaan harus berbagi kunci, got %s vs %s", selfKey, sameKey)
	}
	// Versi pengetahuan berbeda → kunci berbeda (invalidasi namespace).
	if answerCacheKey("Cara mengajukan cuti tahunan?", "q", "8", 1, 10) == selfKey {
		t.Fatal("kb_version harus masuk kunci")
	}

	// Pertanyaan rujukan → kunci query embedding (konteks-scoped), memuat
	// conversation + anchor window.
	followKey := answerCacheKey("kalau yang itu bagaimana?", "embed khusus konteks ini", "7", 5, 50)
	if strings.Contains(followKey, ":q:") {
		t.Fatalf("pertanyaan bergantung konteks harus tetap memakai kunci embedQuery, got %s", followKey)
	}
	if !strings.Contains(followKey, ":c5:a50:") {
		t.Fatalf("kunci rujukan harus memuat scope conversation+anchor, got %s", followKey)
	}
	if !strings.HasSuffix(followKey, helper.Sha256Hex(strings.ToLower("embed khusus konteks ini"))) {
		t.Fatalf("kunci rujukan harus hash embedQuery, got %s", followKey)
	}
	// docs/my_concern_part3.md §3.3/§5.7 (C5 — S5): dua conversation dengan
	// embedQuery yang identik TIDAK berbagi entri — anchor window-nya
	// berbeda, sitasi conversation lain tidak bocor.
	otherConversation := answerCacheKey("kalau yang itu bagaimana?", "embed khusus konteks ini", "7", 6, 51)
	if otherConversation == followKey {
		t.Fatalf("conversation berbeda harus berkunci beda, got %s", followKey)
	}
	otherAnchor := answerCacheKey("kalau yang itu bagaimana?", "embed khusus konteks ini", "7", 5, 77)
	if otherAnchor == followKey {
		t.Fatalf("anchor window berbeda harus berkunci beda, got %s", followKey)
	}

	// Pertanyaan yang hanya noise ("??") tidak boleh memakai kunci :q:
	// kosong — jatuh ke kunci embedQuery.
	noiseKey := answerCacheKey("???", "embed noise", "7", 1, 10)
	if strings.Contains(noiseKey, ":q:") {
		t.Fatalf("pertanyaan tanpa substansi tidak boleh berkunci :q:, got %s", noiseKey)
	}
}

// docs/my_concern_answer.md Langkah 5: TTL cache naik ke 30 menit — versi
// pengetahuan sudah menjadi bagian kunci sehingga umur panjang aman.
func TestAnswerCacheTTLThirtyMinutes(t *testing.T) {
	if answerCacheTTL != 30*60*1000*1000*1000 {
		t.Fatalf("answerCacheTTL harus 30 menit, got %v", answerCacheTTL)
	}
}
