package chat

import (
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
