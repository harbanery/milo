package chat

import (
	"strings"
	"testing"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// docs/my_concern_sitasi.md Patch 2 (T6): lastBotRow mengambil pesan BOT
// TEPAT SEBELUM permintaan dokumen — fokus anteseden frasa "dokumennya",
// bukan hasil pindai 16 pesan mundur.
func TestLastBotRow(t *testing.T) {
	rows := []entity.Message{
		{ID: 1, Sender: entity.SenderUser, Text: "berapa jatah cuti tahunan?"},
		{ID: 2, Sender: entity.SenderBot, Text: "Menurut **SOP Cuti Karyawan 2026**, 12 hari kerja."},
		{ID: 3, Sender: entity.SenderUser, Text: "boleh minta dokumennya"},
	}
	row, ok := lastBotRow(rows)
	if !ok || row.ID != 2 {
		t.Fatalf("harus pesan BOT terakhir (ID 2), got ID=%d ok=%v", row.ID, ok)
	}
	// Bot lama BUKAN kandidat bila ada bot yang lebih baru.
	rows = append(rows, entity.Message{ID: 4, Sender: entity.SenderBot, Text: "Ada lagi yang bisa dibantu?"})
	if row, ok = lastBotRow(rows); !ok || row.ID != 4 {
		t.Fatalf("harus pesan BOT terbaru (ID 4), got ID=%d ok=%v", row.ID, ok)
	}
	if _, ok := lastBotRow(nil); ok {
		t.Fatal("lookback kosong harus ok=false")
	}
	if _, ok := lastBotRow([]entity.Message{{ID: 1, Sender: entity.SenderUser, Text: "halo"}}); ok {
		t.Fatal("lookback tanpa pesan BOT harus ok=false")
	}
}

// docs/my_concern_sitasi.md Patch 2 §4.1 (T1/T2/T5): focusDocumentFromRow
// memutuskan fokus dari SATU baris BOT — (a) sitasi tersimpan menang
// (deterministik), (b) tanpa sitasi tersimpan (data lama) judul narasi
// menjadi fokus, (c) tidak ada keduanya → ok=false supaya pemanggil
// BERTANYA, bukan menebak.
func TestFocusDocumentFromRow(t *testing.T) {
	// T1: sitasi tersimpan — jawaban RAG biasa pasca-Patch 1 selalu
	// meninggalkan baris message_citations.
	stored := []CitationData{
		{SourceType: "document", SourceID: "101", DocumentTitle: "SOP Cuti Karyawan 2026", Location: "Hal. 3"},
		{SourceType: "document", SourceID: "102", DocumentTitle: "SOP Cuti Karyawan 2026", Location: "Hal. 7"},
	}
	focus, ok := focusDocumentFromRow(entity.Message{ID: 9, Text: "jawaban biasa"}, stored)
	if !ok || len(focus.Citations) != 2 || focus.MessageID != 9 {
		t.Fatalf("T1: fokus sitasi tersimpan harus deterministik (2 sitasi, ID 9), got ok=%v citations=%d id=%d", ok, len(focus.Citations), focus.MessageID)
	}
	if focus.Title != "SOP Cuti Karyawan 2026" {
		t.Errorf("T1: judul fokus = %q, ingin judul sitasi pertama", focus.Title)
	}
	// T2: data lama — tanpa sitasi tersimpan, judul narasi jadi fokus.
	focus, ok = focusDocumentFromRow(entity.Message{ID: 10, Text: "Menurut **Panduan Absensi**, jam masuk 8."}, nil)
	if !ok || focus.Title != "Panduan Absensi" || len(focus.Citations) != 0 {
		t.Fatalf("T2: fokus narasi harus judul tanpa sitasi, got ok=%v title=%q citations=%d", ok, focus.Title, len(focus.Citations))
	}
	// T5: tanpa sitasi dan tanpa narasi → ok=false (bertanya, bukan tebak).
	if _, ok = focusDocumentFromRow(entity.Message{ID: 11, Text: "Cuti besar 45 hari."}, nil); ok {
		t.Fatal("T5: baris tanpa sitasi/narasi harus ok=false")
	}
}

// docs/my_concern_sitasi.md Patch 2 (T5/T6 — kasus 1874 "Hari Kemerdekaan
// HUT 81"): komposisi lastBotRow + focusDocumentFromRow hanya melihat BOT
// TERAKHIR. Bot lama yang bersitasi/narasi TIDAK boleh menggantikan fokus
// bila bot terakhir kosong — inilah substitusi diam-diam pindai 16 pesan
// yang lama terjadi.
func TestFocusSelectionNeverSubstitutesOldBotRow(t *testing.T) {
	rows := []entity.Message{
		{ID: 1, Sender: entity.SenderUser, Text: "kapan hari kemerdekaan?"},
		// Bot LAMA bersitasi topik LAMA — pindai lama memilih baris ini.
		{ID: 2, Sender: entity.SenderBot, Text: "Menurut **Maklumat Hari Kemerdekaan HUT 81**, 17 Agustus."},
		{ID: 3, Sender: entity.SenderUser, Text: "berapa jatah cuti tahunan?"},
		// Bot TERAKHIR: jawaban biasa tanpa sitasi tersimpan (data lama)
		// dan tanpa narasi judul.
		{ID: 4, Sender: entity.SenderBot, Text: "Jatah cuti tahunan 12 hari kerja."},
		{ID: 5, Sender: entity.SenderUser, Text: "boleh minta dokumennya"},
	}
	row, ok := lastBotRow(rows[:len(rows)-1])
	if !ok || row.ID != 4 {
		t.Fatalf("harus bot terakhir (ID 4), got ID=%d ok=%v", row.ID, ok)
	}
	// T5: bot lama bersitasi TIDAK boleh dimainkan — fokus kosong →
	// klarifikasi "Dokumen apa yang ingin Bpk/Ibu lihat?".
	if _, ok := focusDocumentFromRow(row, nil); ok {
		t.Fatal("T5: bot terakhir tanpa sitasi/narasi tidak boleh digantikan dokumen bot lama (ok harus false)")
	}
	// T6: bot terakhir MENARASIKAN dokumennya → fokus dokumen itu, bukan
	// dokumen bot yang lebih lama.
	rows[3] = entity.Message{ID: 4, Sender: entity.SenderBot, Text: "Menurut **SOP Cuti Karyawan 2026**, Pasal 7, 12 hari kerja."}
	row, _ = lastBotRow(rows[:len(rows)-1])
	focus, ok := focusDocumentFromRow(row, nil)
	if !ok || focus.Title != "SOP Cuti Karyawan 2026" {
		t.Fatalf("T6: fokus harus dokumen yang dinarasikan bot terakhir, got ok=%v title=%q", ok, focus.Title)
	}
}

// docs/my_concern_sitasi.md Patch 3: documentTitleTerms menyiapkan kata
// kunci judul narasi untuk SearchDocumentChunks — bentuk sama seperti
// keywordTerms (>=4 karakter, stopwords dibuang, dedupe, maks 6).
func TestDocumentTitleTerms(t *testing.T) {
	got := documentTitleTerms("SOP Cuti Karyawan 2026")
	want := []string{"cuti", "karyawan", "2026"}
	if len(got) != len(want) {
		t.Fatalf("documentTitleTerms = %v, ingin %v", got, want)
	}
	for index, term := range want {
		if got[index] != term {
			t.Errorf("term[%d] = %q, ingin %q", index, got[index], term)
		}
	}
	if terms := documentTitleTerms("tersebut adalah"); len(terms) != 0 {
		t.Errorf("judul semua-stopword harus tanpa term, got %v", terms)
	}
	if terms := documentTitleTerms(""); len(terms) != 0 {
		t.Errorf("judul kosong harus tanpa term, got %v", terms)
	}
}

// docs/my_concern_sitasi.md Patch 3 + Patch 6 (sabuk pengaman):
// bestTitleMatch memilih judul kandidat termirip dengan ambang
// titleMatchGate — judul yang cuma berbagi satu kata umum tidak boleh
// menang, dan tidak ada yang lolos ambang → "" (jangan kirim dokumen
// salah, kembalikan klarifikasi).
func TestBestTitleMatch(t *testing.T) {
	cases := []struct {
		name       string
		title      string
		candidates []string
		want       string
	}{
		{"persis", "SOP Cuti Karyawan 2026", []string{"SOP Cuti Karyawan 2026"}, "SOP Cuti Karyawan 2026"},
		{"revisi minor", "SOP Cuti Karyawan 2026", []string{"SOP Cuti Karyawan 2026 (Revisi)"}, "SOP Cuti Karyawan 2026 (Revisi)"},
		{"kandidat lain bawah ambang", "Panduan Absensi", []string{"SOP Cuti Karyawan 2026"}, ""},
		{"satu kata umum tidak cukup", "Panduan Absensi", []string{"Panduan Cuti"}, ""},
		{"pemenang dipilih dari banyak", "Panduan Absensi", []string{"SOP Cuti Karyawan 2026", "Panduan Absensi Karyawan"}, "Panduan Absensi Karyawan"},
		{"judul kosong", "", []string{"SOP Cuti"}, ""},
		{"tanpa kandidat", "Panduan Absensi", nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := bestTitleMatch(tc.title, tc.candidates); got != tc.want {
				t.Errorf("bestTitleMatch(%q, %v) = %q, ingin %q", tc.title, tc.candidates, got, tc.want)
			}
		})
	}
}

// docs/my_concern_sitasi.md Patch D1: pertanyaan rujukan/kata tanya tidak
// lagi menghasilkan "subjek sampah" — pembersihan leksikal kini benar-benar
// bisa kosong sehingga keputusan tanya-vs-jawab bergantung pada ada/
// tidaknya sumber di riwayat (Patch D2), bukan kualitas string.
func TestDocumentRequestSubjectEmpty(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"maaf mana", "Mohon maaf, dokumennya mana ya?", ""},
		{"dokumen apa tadi", "dokumen apa yang tadi kamu sebut?", ""},
		{"yang tadi dokumen apa", "yang tadi itu dokumen apa?", ""},
		{"sumber dari dokumen apa", "sumbernya dari dokumen apa?", ""},
		{"menurut dokumen berapa", "menurut dokumen sebelumnya, berapa harinya?", ""},
		{"minta dokumennya", "boleh minta dokumennya?", ""},
		{"kirim file tadi", "kirimkan file tadi", ""},
		{"subjek cuti tahunan", "apakah ada dokumen tentang cuti tahunan?", "cuti tahunan"},
		{"subjek sop absensi", "tolong tampilkan file SOP absensi", "sop absensi"},
		{"subjek reimburse", "ada dokumen tentang reimburse parkir?", "reimburse parkir"},
		{"satu kata isi sah", "dokumen cuti?", "cuti"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := documentRequestSubject(tc.in); got != tc.want {
				t.Errorf("documentRequestSubject(%q) = %q, ingin %q", tc.in, got, tc.want)
			}
		})
	}
}

// docs/my_concern_sitasi.md Patch D3: documentReferenceRegex mengenali
// permintaan dokumen GENERIK (kata kerja minta/kirim + kata benda berkas,
// atau kata benda berkas + kata tanya) — bukan hanya kata tunjuk lama.
func TestDocumentReferenceRegexGenericRequests(t *testing.T) {
	positive := []string{
		"boleh minta dokumennya?",
		"tunjukkan dokumen sumbernya",
		"kirimkan dokumennya dong",
		"dokumen apa yang tadi kamu sebut?",
		"sumbernya dari dokumen mana?",
		"file mana yang tadi kamu kirim?",
		"buka lampirannya ya",
	}
	for _, message := range positive {
		if !documentReferenceIntent(message) {
			t.Errorf("permintaan dokumen generik harus terdeteksi rujukan: %q", message)
		}
	}
	negative := []string{
		"apakah ada dokumen tentang absensi?",
		"berapa hari cuti tahunan?",
		"",
	}
	for _, message := range negative {
		if documentReferenceIntent(message) {
			t.Errorf("bukan rujukan dokumen: %q", message)
		}
	}
}

// docs/my_concern_sitasi.md Patch D4: lastBotRows mengembalikan maksimal
// `limit` balasan BOT terakhir dalam urutan KRONOLOGIS — kandidat jawaban
// pertanyaan rujukan; baris USER tidak pernah ikut.
func TestLastBotRows(t *testing.T) {
	rows := []entity.Message{
		{ID: 1, Sender: entity.SenderBot, Text: "bot1"},
		{ID: 2, Sender: entity.SenderUser, Text: "user"},
		{ID: 3, Sender: entity.SenderBot, Text: "bot2"},
		{ID: 4, Sender: entity.SenderUser, Text: "user"},
		{ID: 5, Sender: entity.SenderBot, Text: "bot3"},
		{ID: 6, Sender: entity.SenderBot, Text: "bot4"},
		{ID: 7, Sender: entity.SenderUser, Text: "user"},
	}
	got := lastBotRows(rows, 3)
	if len(got) != 3 || got[0].ID != 3 || got[1].ID != 5 || got[2].ID != 6 {
		t.Fatalf("harus 3 BOT terakhir berurutan kronologis (3, 5, 6), got %v", messageIDs(got))
	}
	// Lebih sedikit BOT dari limit → semuanya, tetap kronologis.
	got = lastBotRows(rows[:5], 3)
	if len(got) != 3 || got[0].ID != 1 || got[1].ID != 3 || got[2].ID != 5 {
		t.Fatalf("semua BOT harus dikembalikan kronologis (1, 3, 5), got %v", messageIDs(got))
	}
	if got = lastBotRows(rows, 0); got != nil {
		t.Fatalf("limit 0 harus nil, got %v", messageIDs(got))
	}
	if got = lastBotRows(nil, 3); len(got) != 0 {
		t.Fatalf("lookback kosong harus kosong, got %v", messageIDs(got))
	}
}

// messageIDs is the test-side shortcut listing row IDs for failure
// messages.
func messageIDs(rows []entity.Message) []int64 {
	ids := make([]int64, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	return ids
}

// docs/my_concern_sitasi.md Patch D5 (skenario D4) + Patch F1: sumber
// riwayat FAQ murni dijawab NARASI — judul FAQ (pertanyaannya) plus
// potongan jawaban (snippet beku, baris lama diisi ulang saat baca),
// tanpa chip sitasi sama sekali.
func TestFaqPresenceNarrative(t *testing.T) {
	faqID := int64(301)
	rows := []entity.MessageCitation{
		{MessageID: 7, FaqID: &faqID, DocumentTitle: "Bagaimana prosedur klaim kesehatan?", Snippet: "Serahkan kuitansi ke HR dalam 30 hari."},
	}
	narrative := faqPresenceNarrative(rows, map[int64]string{})
	if !strings.HasPrefix(narrative, "Jawaban sebelumnya bersumber dari FAQ") {
		t.Fatalf("narasi harus membuka dengan kalimat sumber FAQ, got %q", narrative)
	}
	if !strings.Contains(narrative, "**Bagaimana prosedur klaim kesehatan?**") {
		t.Errorf("narasi harus memuat judul FAQ ter-bold, got %q", narrative)
	}
	if !strings.Contains(narrative, "Serahkan kuitansi") {
		t.Errorf("narasi harus memuat snippet FAQ, got %q", narrative)
	}

	// Baris lama tanpa snippet — diisi ulang dari jawaban FAQ AKTIF saat baca.
	legacy := []entity.MessageCitation{{MessageID: 8, FaqID: &faqID, DocumentTitle: "Cara mengajukan cuti tahunan?"}}
	narrative = faqPresenceNarrative(legacy, map[int64]string{301: "Ajukan lewat portal SDM paling lambat H-3."})
	if !strings.Contains(narrative, "Ajukan lewat portal SDM") {
		t.Fatalf("snippet kosong harus diisi jawaban FAQ saat baca, got %q", narrative)
	}

	// Judul kosong semua → fallback informatif tanpa mengarang judul.
	if got := faqPresenceNarrative([]entity.MessageCitation{{MessageID: 9, FaqID: &faqID}}, nil); !strings.Contains(got, "FAQ") {
		t.Fatalf("fallback narasi harus tetap menyebut FAQ, got %q", got)
	}

	// Dua FAQ → daftar Indonesia ("A dan B").
	two := []entity.MessageCitation{
		{MessageID: 7, FaqID: &faqID, DocumentTitle: "Bagaimana prosedur klaim kesehatan?", Snippet: "Serahkan kuitansi ke HR."},
		{MessageID: 10, FaqID: &faqID, DocumentTitle: "Cara mengajukan cuti tahunan?", Snippet: "Ajukan lewat portal SDM."},
	}
	if got := faqPresenceNarrative(two, nil); !strings.Contains(got, " dan ") {
		t.Fatalf("dua FAQ harus digabung daftar Indonesia, got %q", got)
	}
}

// docs/my_concern_sitasi.md Patch F1: displayCitations adalah pintu
// penyajian — baris FAQ (persistensi) tidak pernah menjadi chip; chip
// dokumen lolos apa adanya.
func TestDisplayCitations(t *testing.T) {
	mixed := []CitationData{
		{SourceType: "document", SourceID: "101", DocumentTitle: "SOP Cuti"},
		{SourceType: "faq", SourceID: "301", Title: "Cara klaim kesehatan?"},
		{SourceType: "document", SourceID: "102", DocumentTitle: "Panduan Absensi"},
	}
	got := displayCitations(mixed)
	if len(got) != 2 || got[0].SourceID != "101" || got[1].SourceID != "102" {
		t.Fatalf("chip FAQ harus tersaring, got %+v", got)
	}
	if got := displayCitations([]CitationData{{SourceType: "faq", SourceID: "301"}}); len(got) != 0 {
		t.Fatalf("daftar FAQ murni harus kosong, got %+v", got)
	}
	if got := displayCitations(nil); len(got) != 0 {
		t.Fatalf("input kosong harus tetap kosong, got %+v", got)
	}
}
