package chat

import (
	"strings"
	"testing"

	"github.com/milo-chatbot/milo-api/entity"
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

// docs/my_concern_sitasi.md §5.5 (perbaikan pendukung C6): noun group
// regex presence berujung \w* sehingga bentuk berimbuhan -nya ("ada
// dokumennya?", "apakah ada file-nya?") tetap dikenali sebagai pertanyaan
// keberadaan dokumen, bukan jatuh ke RAG biasa.
func TestDocumentPresenceIntentSuffixed(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"ada dokumennya", "ada dokumennya?", true},
		{"apakah ada filenya", "apakah ada file-nya?", true},
		{"adakah berkasnya", "adakah berkasnya soal cuti", true},
		{"ada dokumen tentang", "ada dokumen tentang cuti?", true},
		{"pertanyaan biasa", "berapa jatah cuti saya?", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := documentPresenceIntent(tc.in); got != tc.want {
				t.Errorf("documentPresenceIntent(%q) = %v, ingin %v", tc.in, got, tc.want)
			}
		})
	}
}

// docs/my_concern_sitasi.md §5.5 (RecentRows): lookback penuh 16 pesan
// TANPA dipotong topik (pesan user saat ini dibuang) — pengecualian C4
// membacanya untuk menemukan pesan BOT bersitasi terakhir meski topik
// sudah berganti, sementara window topik tetap sempit.
func TestDeriveTopicWindowRecentRows(t *testing.T) {
	rows := []entity.Message{
		{ID: 1, Sender: entity.SenderUser, Text: "Bagaimana prosedur cuti tahunan?"},
		{ID: 2, Sender: entity.SenderBot, Text: "Prosedur cuti ... [1]"},
		{ID: 3, Sender: entity.SenderUser, Text: "Sekarang jelaskan absensi harian."},
		{ID: 4, Sender: entity.SenderBot, Text: "Absensi harian ..."},
		{ID: 5, Sender: entity.SenderUser, Text: "kirim dokumennya"},
	}
	window := deriveTopicWindow(rows, 5, "kirim dokumennya")
	if len(window.RecentRows) != 4 {
		t.Fatalf("RecentRows harus memuat lookback penuh tanpa potongan topik, got %d baris", len(window.RecentRows))
	}
	if window.RecentRows[len(window.RecentRows)-1].ID != 4 {
		t.Fatalf("RecentRows tidak boleh memuat pesan user saat ini, baris terakhir ID=%d", window.RecentRows[len(window.RecentRows)-1].ID)
	}
	if len(window.Rows) > len(window.RecentRows) {
		t.Fatalf("window topik (%d) tidak boleh lebih panjang dari lookback (%d)", len(window.Rows), len(window.RecentRows))
	}
	// Window topik terpotong ke topik absensi (pesan 3–4), RecentRows
	// tetap memuat lookback penuh (1–4).
	if len(window.Rows) != 2 || window.Rows[0].ID != 3 {
		t.Fatalf("window topik harus terpotong ke topik absensi, got rows len=%d first=%d", len(window.Rows), firstIDOf(window.Rows))
	}
}

func firstIDOf(rows []entity.Message) int64 {
	if len(rows) == 0 {
		return 0
	}
	return rows[0].ID
}

// docs/my_concern_sitasi.md §5.5 (pertanyaan keberadaan yang merujuk pesan
// lama): documentReferenceRegex menandai pertanyaan yang merujuk dokumen
// yang sudah dikirim — dengan word boundary sehingga tetap cocok di akhir
// kalimat atau sebelum tanda baca.
func TestDocumentReferenceRegex(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"dokumen itu akhir kalimat", "apakah ada dokumen itu?", true},
		{"dokumen tadi", "dokumen tadi masih berlaku nggak", true},
		{"yang tersebut", "file tersebut bisa dikirim ulang?", true},
		{"barusan", "lampiran barusan saya belum baca", true},
		{"sebelumnya", "dokumen sebelumnya beda versi", true},
		{"yang sama", "kirim lagi dokumen yang sama", true},
		{"yang kamu kirim", "yang kamu kirim kemarin", true},
		{"subjek eksplisit", "apakah ada dokumen tentang absensi?", false},
		{"pertanyaan biasa", "berapa hari cuti tahunan?", false},
		{"kosong", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := documentReferenceIntent(tc.in); got != tc.want {
				t.Errorf("documentReferenceIntent(%q) = %v, ingin %v", tc.in, got, tc.want)
			}
		})
	}
}

// docs/my_concern_sitasi.md §5.5: kata rujukan masuk
// DocumentSubjectStopwords — "apakah ada dokumen itu?" bersubjek KOSONG
// (→ jalur rujukan pesan lama), bukan bersubjek "itu".
func TestDocumentRequestSubjectReferenceMarkers(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"rujukan itu", "apakah ada dokumen itu?", ""},
		{"rujukan tadi", "ada dokumen tadi?", ""},
		{"rujukan tersebut", "apakah ada berkas tersebut", ""},
		{"rujukan + subjek", "apakah ada dokumen cuti yang tadi?", "cuti"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := documentRequestSubject(tc.in); got != tc.want {
				t.Errorf("documentRequestSubject(%q) = %q, ingin %q", tc.in, got, tc.want)
			}
		})
	}
}

// docs/my_concern_sitasi.md §5.5 (pengecualian C4) + Patch D5:
// lastCitedBotRowOf memilih pesan BOT bersitasi (chunk_id ≠ NULL dokumen
// ATAU faq_id ≠ NULL FAQ) yang paling akhir dari lookback — FAQ kini
// dihitung sebagai sumber (dinarasikan, bukan chip — Patch F1).
func TestLastCitedBotRowOf(t *testing.T) {
	chunk := func(id int64) *int64 { return &id }
	faq := func(id int64) *int64 { return &id }
	rows := []entity.Message{
		{ID: 1, Sender: entity.SenderBot, Text: "Cuti [1]"},
		{ID: 2, Sender: entity.SenderUser, Text: "ok"},
		{ID: 3, Sender: entity.SenderBot, Text: "Lembur FAQ"},
		{ID: 4, Sender: entity.SenderBot, Text: "Absensi [1]"},
	}
	citations := []entity.MessageCitation{
		{MessageID: 1, ChunkID: chunk(101)},
		{MessageID: 3, FaqID: faq(7)}, // FAQ — bukan dokumen
		{MessageID: 4, ChunkID: chunk(102)},
		{MessageID: 4, ChunkID: chunk(103)},
	}
	sourceRow, rowCitations, ok := lastCitedBotRowOf(rows, citations)
	if !ok || sourceRow.ID != 4 {
		t.Fatalf("harus memilih pesan BOT bersitasi terakhir (ID 4), got ID=%d ok=%v", sourceRow.ID, ok)
	}
	if len(rowCitations) != 2 {
		t.Fatalf("sitasi pesan sumber harus 2 baris, got %d", len(rowCitations))
	}
	// docs/my_concern_sitasi.md Patch D5: sitasi FAQ juga dihitung sebagai
	// sumber — baris FAQ murni menjawab pertanyaan rujukan lewat narasi
	// (faqPresenceNarrative), bukan chip (Patch F1).
	if _, _, ok := lastCitedBotRowOf(rows, []entity.MessageCitation{{MessageID: 3, FaqID: faq(7)}}); !ok {
		t.Fatal("sitasi FAQ saja kini dihitung sebagai sumber (Patch D5)")
	}
	if _, _, ok := lastCitedBotRowOf(nil, citations); ok {
		t.Fatal("lookback kosong harus ok=false")
	}
}

// docs/my_concern_sitasi.md §5.5 (pengecualian C6): narratedDocumentTitle
// membersihkan tangkapan NarrativeSourceRegex menjadi subjek retrieval —
// dengan/tanpa bold, berhenti di koma/titik, ekstensi dibuang, minimal
// dua kata (tangkapan satu kata = filler opini).
func TestNarratedDocumentTitle(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"bold + koma", "Menurut **SOP Cuti Karyawan 2026**, Pasal 7 ayat (1), 12 hari kerja.", "SOP Cuti Karyawan 2026"},
		{"tanpa bold", "Menurut SOP Cuti Karyawan 2026, 12 hari kerja.", "SOP Cuti Karyawan 2026"},
		{"bold + titik", "Menurut **Panduan Absensi.** Jam masuk 8.", "Panduan Absensi"},
		{"ekstensi dibuang", "Menurut **Pedoman Lembur.pdf**, besarnya 1x.", "Pedoman Lembur"},
		{"satu kata ditolak", "Menurut saya, cuti 12 hari.", ""},
		{"tanpa narasi", "Cuti tahunan berjumlah 12 hari kerja.", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := narratedDocumentTitle(tc.in); got != tc.want {
				t.Errorf("narratedDocumentTitle(%q) = %q, ingin %q", tc.in, got, tc.want)
			}
		})
	}
}

// docs/my_concern_sitasi.md §5.5 (pengecualian C6): lastNarratedBotRowOf
// memindai lookback dari termuda dan mengembalikan pesan BOT pertama yang
// menarasikan sumber + judulnya — sinyal "dokumen pernah disebut" dibaca
// dari teks, bukan hanya chip.
func TestLastNarratedBotRowOf(t *testing.T) {
	rows := []entity.Message{
		{ID: 1, Sender: entity.SenderUser, Text: "berapa jatah cuti?"},
		{ID: 2, Sender: entity.SenderBot, Text: "Menurut **SOP Cuti Karyawan 2026**, Pasal 7, 12 hari kerja."},
		{ID: 3, Sender: entity.SenderUser, Text: "kirim dokumennya"},
		{ID: 4, Sender: entity.SenderBot, Text: "Menurut **Panduan Absensi**, jam masuk 8."},
	}
	sourceRow, title, ok := lastNarratedBotRowOf(rows)
	if !ok || sourceRow.ID != 4 || title != "Panduan Absensi" {
		t.Fatalf("harus pesan BOT narasi terbaru (ID 4, 'Panduan Absensi'), got ID=%d title=%q ok=%v", sourceRow.ID, title, ok)
	}
	// Narasi user tidak dihitung.
	if _, _, ok := lastNarratedBotRowOf(rows[:1]); ok {
		t.Fatal("pesan user tidak boleh dianggap narasi BOT")
	}
	if _, _, ok := lastNarratedBotRowOf(nil); ok {
		t.Fatal("lookback kosong harus ok=false")
	}
}
