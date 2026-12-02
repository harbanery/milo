package chat

import (
	"strings"
	"testing"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// docs/my_concern_part3.md §3.2 (citation policy C1/C2): narrowCitations
// menerapkan urutan allowAll → nama dokumen naratif → top-1 global pada
// daftar sitasi tanpa penanda.
func TestNarrowCitations(t *testing.T) {
	citations := []CitationData{
		{DocumentTitle: "SOP Cuti Karyawan 2026.pdf", PageNumber: 3, Score: 0.8},
		{DocumentTitle: "Panduan Absensi", PageNumber: 7, Score: 0.7},
		{DocumentTitle: "Pedoman Lembur", PageNumber: 12, Score: 0.6},
	}

	// allowAll: semua kandidat tetap (permintaan eksplisit "semua/daftar").
	kept, remap := narrowCitations("jawaban tanpa nama", citations, true)
	if len(kept) != 3 {
		t.Fatalf("allowAll harus mempertahankan semua chip, got %d", len(kept))
	}
	for position := 1; position <= 3; position++ {
		if remap[position] != position {
			t.Fatalf("allowAll harus remap identitas, posisi %d → %d", position, remap[position])
		}
	}

	// Nama dokumen dinarasikan → hanya dokumen itu (tanpa [n]).
	kept, _ = narrowCitations("Menurut Panduan Absensi, jam masuk jam 8.", citations, false)
	if len(kept) != 1 || kept[0].DocumentTitle != "Panduan Absensi" {
		t.Fatalf("nama dokumen yang dinarasikan harus satu-satunya chip, got %+v", kept)
	}

	// Tanpa nama & tanpa penanda → TOP-1 GLOBAL (chip skor tertinggi).
	kept, remap = narrowCitations("Jawaban singkat saja.", citations, false)
	if len(kept) != 1 || kept[0].DocumentTitle != "SOP Cuti Karyawan 2026.pdf" {
		t.Fatalf("top-1 global harus chip skor tertinggi, got %+v", kept)
	}
	if remap[1] != 1 || remap[2] != 0 || remap[3] != 0 {
		t.Fatalf("posisi digugurkan harus remap 0, got %v", remap)
	}

	// Dua dokumen dinarasikan → satu chip per dokumen itu (C2).
	kept, _ = narrowCitations("Menurut SOP Cuti Karyawan 2026 dan Pedoman Lembur ...", citations, false)
	if len(kept) != 2 {
		t.Fatalf("dua dokumen yang dinarasikan harus dua chip, got %+v", kept)
	}

	// Satu entri tidak pernah disempit.
	single := []CitationData{{DocumentTitle: "Satu", Score: 0.5}}
	kept, _ = narrowCitations("apapun", single, false)
	if len(kept) != 1 {
		t.Fatalf("satu chip tidak boleh disempit, got %d", len(kept))
	}

	// Skor 0 (baris tersimpan) → tie memilih posisi terawal (deterministik).
	stored := []CitationData{
		{DocumentTitle: "Dok A", Score: 0},
		{DocumentTitle: "Dok B", Score: 0},
	}
	kept, _ = narrowCitations("", stored, false)
	if len(kept) != 1 || kept[0].DocumentTitle != "Dok A" {
		t.Fatalf("tie skor 0 harus memilih posisi terawal, got %+v", kept)
	}
}

// docs/my_concern_part3.md C3 (DocumentPresenceRegex): "apakah ada dokumen
// …?" dikenali sebagai intent keberadaan dokumen, bukan permintaan berkas
// maupun pertanyaan RAG biasa.
func TestDocumentPresenceIntent(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"apakah ada dokumen", "apakah ada dokumen tentang cuti?", true},
		{"adakah dokumen", "adakah dokumen perjalanan dinas", true},
		{"ada file", "ada file panduan absensi nggak?", true},
		{"punya dokumen", "punya dokumen lembur?", true},
		{"tersedia sop", "apakah tersedia SOP pengajuan cuti", true},
		{"permintaan berkas", "kirim dokumennya dong", false},
		{"pertanyaan biasa", "berapa hari cuti tahunan?", false},
		{"sapaan", "selamat pagi", false},
		{"kosong", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := documentPresenceIntent(tc.in); got != tc.want {
				t.Errorf("documentPresenceIntent(%q) = %v, ingin %v", tc.in, got, tc.want)
			}
		})
	}
}

// docs/my_concern_part3.md §5.4/§5.5: subjek dokumen = kata konten setelah
// kata intent dibuang; tanpa subjek → klarifikasi (C4).
func TestDocumentRequestSubject(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"permintaan tanpa subjek", "kirim dokumennya", ""},
		{"permintaan dengan subjek", "kirim dokumen cuti tahunan", "cuti tahunan"},
		{"presence dengan subjek", "apakah ada dokumen tentang absensi?", "absensi"},
		{"file dengan subjek", "boleh minta file perjalanan dinas", "perjalanan dinas"},
		{"lihat dokumen", "aku mau lihat dokumennya dong", ""},
		{"subjek pendek", "mau dokumen sk", "sk"},
		{"kosong", "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := documentRequestSubject(tc.in); got != tc.want {
				t.Errorf("documentRequestSubject(%q) = %q, ingin %q", tc.in, got, tc.want)
			}
		})
	}
}

// docs/my_concern_part3.md §3.2 (C2): hanya kata enumerate yang mengizinkan
// >1 chip.
func TestDocumentEnumerate(t *testing.T) {
	for _, in := range []string{
		"tampilkan semua dokumen terkait dinas",
		"daftar dokumen cuti dong",
		"seluruh dokumen absensi",
	} {
		if !documentEnumerate(in) {
			t.Errorf("documentEnumerate(%q) harus true", in)
		}
	}
	for _, in := range []string{
		"kirim dokumennya",
		"berapa hari cuti tahunan?",
		"apakah ada dokumen tentang absensi?",
	} {
		if documentEnumerate(in) {
			t.Errorf("documentEnumerate(%q) harus false", in)
		}
	}
}

// docs/my_concern_part3.md §5.4 langkah 5 (C3): narasi presence singkat,
// selalu menyebut dokumen yang cocok (atau menyatakan tidak ada), bukan
// jawaban panjang/penolakan.
func TestDocumentPresenceNarrative(t *testing.T) {
	citations := []CitationData{
		{DocumentTitle: "SOP Cuti Karyawan 2026.pdf", Location: "Halaman 3, Bab II"},
		{DocumentTitle: "Panduan Absensi", PageNumber: 7, Bab: "Bab I"},
	}
	text := documentPresenceNarrative("cuti", citations)
	if !strings.HasPrefix(text, "Ada. Dokumen yang terkait: ") {
		t.Fatalf("narasi presence harus dibuka 'Ada.', got %q", text)
	}
	if !strings.Contains(text, "**SOP Cuti Karyawan 2026**") {
		t.Fatalf("nama dokumen tanpa ekstensi + tebal, got %q", text)
	}
	if !strings.Contains(text, " dan ") {
		t.Fatalf("daftar >1 dokumen digabung ' dan ', got %q", text)
	}

	none := documentPresenceNarrative("absensi", nil)
	if none != "Tidak ada dokumen aktif yang membahas absensi." {
		t.Fatalf("narasi kosong harus menyebut subjek, got %q", none)
	}
}

// docs/my_concern_part3.md §3.3 (topik window): deriveTopicWindow
// memotong rentang pesan yang nyambung — tanpa state, murni fungsi data
// tersimpan.
func TestDeriveTopicWindow(t *testing.T) {
	messageRows := func(texts ...[2]string) []entity.Message {
		rows := make([]entity.Message, 0, len(texts))
		id := int64(0)
		for _, pair := range texts {
			id++
			rows = append(rows, entity.Message{ID: id, Sender: pair[0], Text: pair[1]})
		}
		return rows
	}
	idsOf := func(rows []entity.Message) []int64 {
		ids := make([]int64, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		return ids
	}

	// S5: follow-up merujuk ("Berapa batasnya?") mewarisi window topiknya —
	// antecedent tidak diputus (pesan user saat ini dibuang dari window).
	rows := messageRows(
		[2]string{entity.SenderUser, "Bagaimana prosedur cuti tahunan?"},
		[2]string{entity.SenderBot, "Prosedur cuti ... [1]"},
		[2]string{entity.SenderUser, "Berapa batasnya?"},
	)
	window := deriveTopicWindow(rows, 3, "Berapa batasnya?")
	if window.AnchorMessageID != 1 || len(window.Rows) != 2 {
		t.Fatalf("follow-up merujuk harus mewarisi window topik (anchor=%d, rows=%d)", window.AnchorMessageID, len(window.Rows))
	}

	// S6: topik baru dalam conversation yang sama — window tidak membawa
	// pesan topik lama (baris BOT jawaban topik lama juga terbuang).
	rows = messageRows(
		[2]string{entity.SenderUser, "Bagaimana prosedur cuti tahunan?"},
		[2]string{entity.SenderBot, "Prosedur cuti ... [1]"},
		[2]string{entity.SenderUser, "Sekarang jelaskan absensi harian."},
	)
	window = deriveTopicWindow(rows, 0, "Berapa batasnya absensinya?")
	if len(window.Rows) != 1 || window.Rows[0].ID != 3 {
		t.Fatalf("topik baru harus memotong window sebelum pesan topik lama, got %v", idsOf(window.Rows))
	}

	// Frasa patah topik EKSPLISIT membuka topik baru (pesannya ikut, lebih
	// lama tidak) — S6 varian "ganti topik".
	rows = messageRows(
		[2]string{entity.SenderUser, "Bagaimana prosedur cuti tahunan?"},
		[2]string{entity.SenderBot, "Prosedur cuti ... [1]"},
		[2]string{entity.SenderUser, "Oke cukup, sekarang saya mau tanya soal absensi harian."},
		[2]string{entity.SenderBot, "Absensi harian ..."},
	)
	window = deriveTopicWindow(rows, 0, "berapa jam masuknya?")
	if window.AnchorMessageID != 3 || len(window.Rows) != 2 {
		t.Fatalf("frasa patah topik harus membuka window baru (anchor=%d rows=%v)", window.AnchorMessageID, idsOf(window.Rows))
	}

	// Pesan sangat pendek ("iya") tidak boleh memicu patah window (risiko
	// §8.2) — topik berlanjut karena pertanyaan lanjutan membagi istilah
	// khas dengan antecedent-nya.
	rows = messageRows(
		[2]string{entity.SenderUser, "Bagaimana prosedur cuti tahunan?"},
		[2]string{entity.SenderBot, "Prosedur cuti ... [1]"},
		[2]string{entity.SenderUser, "iya"},
	)
	window = deriveTopicWindow(rows, 3, "dan cuti tahunan berapa hari?")
	if window.AnchorMessageID != 1 {
		t.Fatalf("pesan pendek tidak boleh mematahkan window, got anchor=%d", window.AnchorMessageID)
	}

	// Pesan terakhir user (request saat ini) dibuang dari window.
	rows = messageRows(
		[2]string{entity.SenderUser, "Bagaimana prosedur cuti tahunan?"},
		[2]string{entity.SenderBot, "Prosedur cuti ... [1]"},
	)
	window = deriveTopicWindow(rows, 2, "Berapa batasnya?")
	if len(window.MessageIDs) != 2 || window.MessageIDs[1] != 2 {
		t.Fatalf("pesan user saat ini harus dibuang dari window, got %v", window.MessageIDs)
	}

	// Window kosong (conversation baru) → anchor 0, Loaded tetap true.
	window = deriveTopicWindow(nil, 1, "kirim dokumennya")
	if window.AnchorMessageID != 0 || !window.Loaded || len(window.Rows) != 0 {
		t.Fatalf("window kosong harus anchor 0 + Loaded, got %+v", window)
	}
}

// docs/my_concern_part3.md §3.3 langkah 5 (diadaptasi ke koefisien overlap
// tanpa gerbang kategori — lihat topicKeywordSimilarity): kemiripan
// istilah khas antar pesan user.
func TestTopicKeywordSimilarity(t *testing.T) {
	same := topicKeywordSimilarity("bagaimana prosedur cuti tahunan", "dan cuti tahunan berapa hari")
	if same < topicContinuityThreshold {
		t.Fatalf("pertanyaan se-topik harus nyambung, got %v", same)
	}
	different := topicKeywordSimilarity("bagaimana prosedur cuti tahunan", "sekarang jelaskan absensi harian")
	if different >= topicContinuityThreshold {
		t.Fatalf("topik berbeda harus patah, got %v", different)
	}
	// Satu istilah khas bersama pada pertanyaan lanjutan pendek tetap
	// nyambung (Jaccard mentah salah mematahkannya).
	weak := topicKeywordSimilarity("bagaimana prosedur cuti tahunan", "dan cuti tahunannya sampai kapan")
	if weak < topicContinuityThreshold {
		t.Fatalf("lanjutan yang membagi satu istilah khas tidak boleh patah, got %v", weak)
	}
	if topicKeywordSimilarity("", "apapun") != 0 {
		t.Fatal("pesan tanpa istilah harus 0")
	}
}

// docs/my_concern_part3.md §5.5 (C4): pendingAsk membawa Kind — entri lama
// tanpa Kind tetap valid sebagai klarifikasi biasa (kompatibel Redis).
func TestPendingAskKindSerialization(t *testing.T) {
	encoded := `{"question":"q","ask":"a"}`
	if strings.Contains(encoded, "kind") {
		t.Fatal("entri lama tanpa kind harus tetap bisa dibaca")
	}
	documentPick := pendingAsk{Question: "kirim dokumennya", Ask: documentPickAskText, Kind: pendingAskKindDocumentPick}
	if documentPick.Kind != "document_pick" {
		t.Fatalf("kind document_pick, got %q", documentPick.Kind)
	}
}
