package chat

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// DROID.md fix-list terbaru ("untuk sitasi, kena case saat meminta file,
// yang kirim adalah 'tidak bisa akses file' atau hanya nama file saja,
// harusnya bot mengirimkan sitasi"): fileRequestIntent mengklasifikasikan
// pesan yang meminta berkasnya itu sendiri — kata pengiriman/lampiran
// HARUS berpasangan dengan kata benda berkasnya, jadi pertanyaan biasa,
// sapaan, dan permintaan kontak tidak salah deteksi.
func TestFileRequestIntent(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"kirim file", "kirim file-nya dong", true},
		{"kirim filenya tanpa strip", "kirimin filenya ya", true},
		{"lampirkan pdf", "lampirkan PDF-nya ya", true},
		{"kirim dokumen aslinya", "boleh kirim dokumen aslinya?", true},
		{"share berkas", "share berkasnya kak", true},
		{"softcopy", "aku mau softcopy", true},
		{"soft copy spasi", "mau soft copy nya", true},
		{"tunjukkan dokumen", "tunjukkan dokumennya", true},
		{"minta file", "aku minta filenya saja", true},
		{"tampilkan dokumen", "tolong tampilkan dokumen lembur", true},
		{"mau lihat dokumen", "aku mau lihat dokumennya dong", true},
		{"pertanyaan pengetahuan", "berapa hari cuti tahunan?", false},
		{"kirim tanpa benda berkas", "cara kirim laporan ke HR?", false},
		{"sapaan", "selamat pagi", false},
		{"kontak saja", "kirim ke email saya ya", false},
		{"kosong", "", false},
		// docs/my_concern_part3.md §5.1 (false positive lama): kata
		// `minta|mau` dulu match SEMUA makna sehingga "saya mau tanya
		// dokumen …" salah klasifikasi permintaan berkas — kini hanya frasa
		// spesifik (minta/mau + kata benda berkas atau kata kerja
		// pengambilan) yang match.
		{"mau tanya dokumen", "saya mau tanya dokumen cuti tahunan", false},
		{"minta tanya dokumen", "minta tanya soal dokumen absensi ya", false},
		{"mau tanya tentang dokumen", "aku mau tanya tentang dokumen lembur", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := fileRequestIntent(tc.in); got != tc.want {
				t.Errorf("fileRequestIntent(%q) = %v, ingin %v", tc.in, got, tc.want)
			}
		})
	}
}

// Aturan permintaan file harus ikut terkirim ke LLM-1: flagInstruction
// (ditempelkan ke systemInstruction dan imageSystemInstruction) melarang
// penolakan "tidak bisa akses file" serta jawaban nama-file-saja, dan
// mengarahkan jawaban narasi sumber + [[FLAG: sitasi]].
func TestFlagInstructionFileRequestRule(t *testing.T) {
	for name, instruction := range map[string]string{
		"teks":   systemInstruction,
		"gambar": imageSystemInstruction,
	} {
		if !strings.Contains(instruction, "kirim file-nya") {
			t.Errorf("%s: instruksi harus memuat contoh permintaan file \"kirim file-nya\"", name)
		}
		if !strings.Contains(instruction, "tidak bisa mengakses atau mengirim file") {
			t.Errorf("%s: instruksi harus melarang penolakan alasan tidak bisa mengakses/mengirim file", name)
		}
		if !strings.Contains(instruction, "JANGAN berhenti pada nama filenya saja") {
			t.Errorf("%s: instruksi harus melarang jawaban nama file saja", name)
		}
		if !strings.Contains(instruction, "TERMASUK permintaan sitasi") {
			t.Errorf("%s: instruksi harus menggolongkan permintaan berkas sebagai permintaan sitasi", name)
		}
		// DROID.md fix-list terbaru (!IMPORTANT: "penjelasan sitasi
		// (terutama halaman, pasal, bab, ayat beserta huruf) ... dengan
		// sitasi (terutama location) saat dokumen dikirimkan masih belum
		// sama"): narasi sumber diinstruksikan menyebut halaman + bab +
		// pasal (ayat/huruf) dengan urutan label sumbernya, supaya
		// sebutan lokasi di bubble sama dengan location chip sitasinya.
		if !strings.Contains(instruction, "lengkap dengan halaman, bab, dan pasal/ayat beserta hurufnya bila ada") {
			t.Errorf("%s: instruksi harus mengarahkan narasi sumber lengkap halaman/bab/pasal", name)
		}
		if !strings.Contains(instruction, "supaya sebutan lokasinya selalu SAMA dengan lokasi sitasi") {
			t.Errorf("%s: instruksi harus menegaskan kesamaan narasi lokasi dengan sitasinya", name)
		}
	}
}

// Narasi sitasi untuk giliran permintaan file: "Menurut <dokumen>,
// <lokasi>" — nama dokumen tanpa ekstensinya, lokasi bab/pasal (ayat dan
// huruf sudah digabung chunker), jatuh ke halaman bila keduanya kosong.
func TestFileCitationNarrative(t *testing.T) {
	citations := []CitationData{
		{DocumentTitle: "SOP Cuti Karyawan 2026 - v2 - 2026-01-15.pdf", Bab: "Bab II", Pasal: "Pasal 7 ayat (1) huruf a"},
		{DocumentTitle: "Panduan Lembur", PageNumber: 3},
		{DocumentTitle: "  "},
	}

	text := fileCitationNarrative(citations)

	if strings.Contains(text, ".pdf") {
		t.Errorf("nama dokumen naratif tanpa ekstensi, got %q", text)
	}
	if !strings.Contains(text, "Menurut **SOP Cuti Karyawan 2026 - v2 - 2026-01-15**, Bab II, Pasal 7 ayat (1) huruf a.") {
		t.Errorf("sitasi ber-lokasi salah format, got %q", text)
	}
	if !strings.Contains(text, "Menurut **Panduan Lembur**, halaman 3.") {
		t.Errorf("sitasi tanpa bab/pasal harus jatuh ke halaman, got %q", text)
	}
	if strings.Count(text, "Menurut") != 2 {
		t.Errorf("judul kosong harus dilewati, dua sitasi tersisa, got %q", text)
	}
}

// Konversi penolakan menjadi jawaban sitasi (DROID.md fix-list terbaru
// permintaan file): selama retrieval menemukan dokumen di atas threshold,
// giliran yang ditolak LLM-1 tetap menjawab dengan sitasi — terjawab,
// source RAG, tanpa kartu kontak, tanpa chips; di bawah threshold,
// keyword-rescued, ber-basis FAQ AKTIF, atau tanpa chunk, konversi gagal
// dan penolakan berlaku normal.
func TestBuildFileRequestAnswer(t *testing.T) {
	u := &chatUseCase{Log: logrus.New()}
	chunks := []VectorResult{
		{
			ID:            nextTestID(),
			DocumentID:    nextTestID(),
			DocumentTitle: "SOP Cuti Karyawan 2026",
			PageNumber:    5,
			Bab:           "Bab II",
			Pasal:         "Pasal 7 ayat (1)",
			Content:       "Cuti tahunan paling sedikit 12 hari kerja.",
			Score:         0.72,
		},
	}

	answer, ok := u.buildFileRequestAnswer(chunks, nil, false, 0.72, 50, 120, 40, "test-session", "TEST")
	if !ok {
		t.Fatal("giliran permintaan file di atas threshold harus dikonversi")
	}
	if !answer.Answered || answer.Source != entity.SourceRAG {
		t.Errorf("jawaban sitasi = answered %v source %s; ingin true/RAG", answer.Answered, answer.Source)
	}
	if len(answer.Citations) != 1 || answer.Citations[0].DocumentTitle != "SOP Cuti Karyawan 2026" {
		t.Errorf("jawaban sitasi harus membawa sitasi dokumennya, got %+v", answer.Citations)
	}
	// DROID.md fix-list terbaru (!IMPORTANT: location gabungan): teks
	// narasi memakai key location — halaman memimpin sebagai prefiks
	// "Hal. N", lalu bab dan pasal: "Hal. 5 Bab II Pasal 7 ayat (1)".
	if !strings.Contains(answer.Answer, "Menurut **SOP Cuti Karyawan 2026**, Hal. 5 Bab II Pasal 7 ayat (1).") {
		t.Errorf("teks jawaban harus narasi sumber, got %q", answer.Answer)
	}
	if answer.Citations[0].Location != "Hal. 5 Bab II Pasal 7 ayat (1)" {
		t.Errorf("location sitasi gabungan salah, got %q", answer.Citations[0].Location)
	}
	if answer.ContactCard != nil {
		t.Error("jawaban sitasi tidak membawa kartu kontak")
	}
	if answer.Confidence != 0.72 || answer.ConfidenceEmbedding != 0.72 || answer.ConfidenceAnswer != 0.72 {
		t.Errorf("confidence giliran sitasi = %v/%v/%v, ingin 0.72 (jawaban deterministik dari retrieval)",
			answer.Confidence, answer.ConfidenceEmbedding, answer.ConfidenceAnswer)
	}

	if _, ok := u.buildFileRequestAnswer(chunks, nil, false, 0.2, 50, 0, 0, "test-session", "TEST"); ok {
		t.Error("di bawah threshold tidak boleh dikonversi (penolakan tetap jujur)")
	}
	if _, ok := u.buildFileRequestAnswer(chunks, nil, true, 0.72, 50, 0, 0, "test-session", "TEST"); ok {
		t.Error("keyword-rescued tidak boleh dikonversi")
	}
	// DROID.md fix-list terbaru ("ini termasuk flag sitasi"): giliran
	// ber-basis FAQ AKTIF pun tetap dikonversi — pengguna meminta
	// dokumennya itu sendiri, chip sitasinya wajib terkirim.
	faqBacked := []FaqVectorResult{{entity.Faq{Status: entity.FaqActive}, 0.8}}
	if faqAnswer, ok := u.buildFileRequestAnswer(chunks, faqBacked, false, 0.72, 50, 0, 0, "test-session", "TEST"); !ok || len(faqAnswer.Citations) != 1 {
		t.Errorf("giliran ber-basis FAQ AKTIF tetap dikonversi dengan sitasi dokumen; ok=%v sitasi=%d", ok, len(faqAnswer.Citations))
	}
	if _, ok := u.buildFileRequestAnswer(nil, nil, false, 0.72, 50, 0, 0, "test-session", "TEST"); ok {
		t.Error("tanpa chunk tidak ada yang bisa disitasi")
	}
}

// fileRequestCitations (fix-list terbaru "ini termasuk flag sitasi"):
// sitasi dokumen yang ditekan aturan FAQ AKTIF dibangun ulang untuk
// permintaan berkas — pengguna meminta dokumennya itu sendiri; no-op bila
// sitasi sudah ada, rescued, di bawah threshold, tanpa chunk, atau memang
// tidak ada FAQ AKTIF yang menekannya.
func TestFileRequestCitations(t *testing.T) {
	chunks := []VectorResult{
		{
			ID:            nextTestID(),
			DocumentID:    nextTestID(),
			DocumentTitle: "SOP Cuti Karyawan 2026",
			PageNumber:    5,
			Bab:           "Bab II",
			Pasal:         "Pasal 7 ayat (1)",
			Content:       "Cuti tahunan paling sedikit 12 hari kerja.",
			Score:         0.72,
		},
	}
	faqBacked := []FaqVectorResult{{entity.Faq{Status: entity.FaqActive}, 0.8}}

	rebuilt := fileRequestCitations(nil, chunks, faqBacked, false, 0.72, 50, nil)
	if len(rebuilt) != 1 || rebuilt[0].DocumentTitle != "SOP Cuti Karyawan 2026" {
		t.Fatalf("sitasi tertekan FAQ harus dibangun ulang untuk permintaan file, got %+v", rebuilt)
	}

	if got := fileRequestCitations(rebuilt, chunks, faqBacked, false, 0.72, 50, nil); len(got) != 1 {
		t.Errorf("situsi sudah ada → tidak diubah, got %d", len(got))
	}
	if got := fileRequestCitations(nil, chunks, faqBacked, true, 0.72, 50, nil); len(got) != 0 {
		t.Errorf("rescued → tetap kosong, got %d", len(got))
	}
	if got := fileRequestCitations(nil, chunks, faqBacked, false, 0.2, 50, nil); len(got) != 0 {
		t.Errorf("di bawah threshold → tetap kosong, got %d", len(got))
	}
	if got := fileRequestCitations(nil, chunks, nil, false, 0.72, 50, nil); len(got) != 0 {
		t.Errorf("tanpa FAQ AKTIF tidak ada penekanan yang perlu dikoreksi, got %d", len(got))
	}
	if got := fileRequestCitations(nil, nil, faqBacked, false, 0.72, 50, nil); len(got) != 0 {
		t.Errorf("tanpa chunk tidak ada yang bisa dibangun, got %d", len(got))
	}
}

// citationLocationLine (DROID.md fix-list terbaru !IMPORTANT: "takeout
// halaman (page_number), bab, pasal, ayat beserta huruf & menggabungkan
// jadi satu (namanya location)"): bab, setiap label pasal (ayat+huruf
// sudah di dalamnya), dan halaman digabung menjadi SATU nilai — duplikat
// dan bagian kosong dihilangkan, beberapa halaman dibaca "halaman 2 dan
// 4".
func TestCitationLocationLine(t *testing.T) {
	cases := []struct {
		name   string
		babs   []string
		pasals []string
		pages  []int
		want   string
	}{
		{
			name:   "halaman bab pasal",
			babs:   []string{"Bab II"},
			pasals: []string{"Pasal 7 ayat (1) huruf a"},
			pages:  []int{5},
			want:   "Hal. 5 Bab II Pasal 7 ayat (1) huruf a",
		},
		{
			name:   "pasal ganda satu dokumen (contoh DROID.md)",
			pasals: []string{"Pasal 1 ayat (3) huruf a dan b", "Pasal 2 ayat (2) huruf a dan ayat (3) huruf a"},
			pages:  []int{2},
			want:   "Hal. 2 Pasal 1 ayat (3) huruf a dan b, Pasal 2 ayat (2) huruf a dan ayat (3) huruf a",
		},
		{
			name:   "duplikat dan halaman nol runtuh",
			babs:   []string{"Bab II", "Bab II", ""},
			pasals: []string{"Pasal 2", "Pasal 2", ""},
			pages:  []int{2, 2, 4, 0},
			want:   "Hal. 2 dan 4 Bab II Pasal 2",
		},
		{
			name:  "tiga halaman",
			pages: []int{2, 4, 7},
			want:  "Hal. 2, 4, dan 7",
		},
		{
			name:   "tanpa halaman hanya pasal",
			pasals: []string{"Pasal 1", "Pasal 2"},
			want:   "Pasal 1, Pasal 2",
		},
		{
			name: "kosong",
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := citationLocationLine(tc.babs, tc.pasals, tc.pages); got != tc.want {
				t.Errorf("citationLocationLine = %q, ingin %q", got, tc.want)
			}
		})
	}
}

// mergeCitationsByDocument (DROID.md fix-list terbaru !IMPORTANT: "jadi
// dokumen yang sama digabung saja atau tidak bisa lebih dari 1 karena
// halaman, bab, pasal, ayat, huruf sudah digabung jadi satu"): baris sitasi
// satu dokumen menjadi SATU chip dengan location gabungan semua posisinya;
// dokumen lain tetap terpisah; remap memetakan posisi lama ke posisi chip
// gabungannya.
func TestMergeCitationsByDocument(t *testing.T) {
	citations := []CitationData{
		{DocumentTitle: "Perdir 018", PageNumber: 3, Bab: "Bab II", Pasal: "Pasal 1 ayat (3) huruf a dan b", Score: 0.7},
		{DocumentTitle: "Perdir 018", PageNumber: 6, Bab: "Bab II", Pasal: "Pasal 2 ayat (2) huruf a", Score: 0.8},
		{DocumentTitle: "Panduan CTOD", PageNumber: 1, Score: 0.6},
	}

	merged, remap := mergeCitationsByDocument(citations)

	if len(merged) != 2 {
		t.Fatalf("dokumen yang sama harus menjadi satu chip, got %d chips", len(merged))
	}
	if merged[0].DocumentTitle != "Perdir 018" {
		t.Errorf("chip pertama = %q, ingin Perdir 018", merged[0].DocumentTitle)
	}
	wantLocation := "Hal. 3 dan 6 Bab II Pasal 1 ayat (3) huruf a dan b, Pasal 2 ayat (2) huruf a"
	if merged[0].Location != wantLocation {
		t.Errorf("location gabungan = %q, ingin %q", merged[0].Location, wantLocation)
	}
	if merged[0].Pasal != "Pasal 1 ayat (3) huruf a dan b, Pasal 2 ayat (2) huruf a" {
		t.Errorf("pasal tersimpan harus daftar gabungan, got %q", merged[0].Pasal)
	}
	if merged[0].PageNumber != 3 {
		t.Errorf("halaman chip gabungan = halaman pertama, got %d", merged[0].PageNumber)
	}
	if merged[0].Score != 0.8 {
		t.Errorf("skor chip gabungan = skor terbaik, got %v", merged[0].Score)
	}
	if merged[1].DocumentTitle != "Panduan CTOD" || merged[1].Location != "Hal. 1" {
		t.Errorf("dokumen lain tetap terpisah dengan location-nya sendiri, got %+v", merged[1])
	}
	if remap[1] != 1 || remap[2] != 1 || remap[3] != 2 {
		t.Errorf("remap posisi salah, got %v", remap)
	}
}

// Regresi (ditemukan validasi live): dokumen TANPA label bab/pasal
// (surat edaran/maklumat) yang disitasi di dua halaman tetap harus
// digabung — kondisi lama menghitung jumlah pasal sehingga baris kedua
// terhapus dan location hanya menyebut halaman pertama.
func TestMergeCitationsByDocumentWithoutHeadings(t *testing.T) {
	citations := []CitationData{
		{DocumentTitle: "Perdir 018", PageNumber: 3, Score: 0.8},
		{DocumentTitle: "Perdir 018", PageNumber: 7, Score: 0.87},
	}

	merged, remap := mergeCitationsByDocument(citations)

	if len(merged) != 1 {
		t.Fatalf("dokumen tanpa bab/pasal tetap digabung menjadi satu chip, got %d", len(merged))
	}
	if merged[0].Location != "Hal. 3 dan 7" {
		t.Errorf("location = %q, ingin 'Hal. 3 dan 7'", merged[0].Location)
	}
	if merged[0].Score != 0.87 {
		t.Errorf("skor chip gabungan = skor terbaik, got %v", merged[0].Score)
	}
	if remap[1] != 1 || remap[2] != 1 {
		t.Errorf("remap posisi salah, got %v", remap)
	}

	// Narasi file request memakai location gabungan itu.
	if text := fileCitationNarrative(merged); text != "Menurut **Perdir 018**, Hal. 3 dan 7." {
		t.Errorf("narasi harus memuat location gabungan, got %q", text)
	}
}

// mergeFileRequestCitations: marker [n] teks jawaban direnumber mengikuti
// chip yang digabung — "[1, 2]" yang menyitir satu dokumen dua kali
// menjadi "[1]" — dan teks di luar sitasi tidak berubah.
func TestMergeFileRequestCitations(t *testing.T) {
	citations := []CitationData{
		{DocumentTitle: "Perdir 018", PageNumber: 3, Bab: "Bab II", Pasal: "Pasal 1 ayat (3) huruf a"},
		{DocumentTitle: "Perdir 018", PageNumber: 6, Bab: "Bab II", Pasal: "Pasal 2 ayat (2) huruf a"},
	}
	text := "Ketentuannya ada di Perdir 018 [1, 2] dan berlaku sejak 2026."

	mergedText, merged := mergeFileRequestCitations(text, citations)

	if len(merged) != 1 {
		t.Fatalf("satu dokumen = satu chip, got %d", len(merged))
	}
	if !strings.Contains(mergedText, "Perdir 018 [1]") {
		t.Errorf("marker harus direnumber menjadi [1], got %q", mergedText)
	}
	if !strings.Contains(mergedText, "sejak 2026.") {
		t.Errorf("teks non-sitasi tidak boleh berubah, got %q", mergedText)
	}
}

// DROID.md fix-list terbaru (!IMPORTANT: "penjelasan sitasi (terutama
// halaman, pasal, bab, ayat beserta huruf) yang ada di bubble/chat baru
// dan sebelumnya dengan sitasi (terutama location) saat dokumen
// dikirimkan masih belum sama"): jalur pengiriman dokumen membekukan baris
// PRE-MERGE ke message_citations — chip gabungan hanya menyimpan satu
// halaman (kolom page_number satu int), jadi membekukan chip gabungan
// membuat permintaan file BERIKUTNYA menampilkan location yang terdegradasi
// ("Hal. 3 dan 6 ..." → "Hal. 3 ..."). Baris pre-merge menjaga semua
// posisi: replay + penggabungan ulang menghasilkan location dan narasi
// yang PERSIS sama dengan pengiriman pertama.
func TestFileRequestFreezeReplayReproducesLocation(t *testing.T) {
	u := &chatUseCase{Log: logrus.New()}
	unmerged := []CitationData{
		{
			SourceType: "document", SourceID: "601", DocumentTitle: "Perdir 018",
			PageNumber: 3, Bab: "Bab II", Pasal: "Pasal 1 ayat (3) huruf a dan b",
			Snippet: "Baris pertama…", Score: 0.7,
			Location: "Hal. 3 Bab II Pasal 1 ayat (3) huruf a dan b",
		},
		{
			SourceType: "document", SourceID: "602", DocumentTitle: "Perdir 018",
			PageNumber: 6, Bab: "Bab II", Pasal: "Pasal 2 ayat (2) huruf a",
			Snippet: "Baris kedua…", Score: 0.8,
			Location: "Hal. 6 Bab II Pasal 2 ayat (2) huruf a",
		},
	}

	// Pengiriman pertama: chip gabungan + narasi yang dilihat pengguna.
	delivered, _ := mergeCitationsByDocument(unmerged)
	if len(delivered) != 1 {
		t.Fatalf("pengiriman = %d chip, ingin 1 chip gabungan", len(delivered))
	}
	wantLocation := "Hal. 3 dan 6 Bab II Pasal 1 ayat (3) huruf a dan b, Pasal 2 ayat (2) huruf a"
	if delivered[0].Location != wantLocation {
		t.Fatalf("location pengiriman = %q, ingin %q", delivered[0].Location, wantLocation)
	}
	wantNarrative := fileCitationNarrative(delivered)

	// Freeze PRE-MERGE (bukan chip gabungan) + replay + gabung ulang.
	rows := u.toCitations(701, cachedAnswer{Citations: delivered, FreezeCitations: unmerged}, "test-session", "TEST")
	if len(rows) != 2 {
		t.Fatalf("freeze harus mempertahankan baris pre-merge, got %d baris", len(rows))
	}
	if rows[0].Position != 1 || rows[1].Position != 2 {
		t.Errorf("posisi baris freeze = %d, %d; ingin 1, 2", rows[0].Position, rows[1].Position)
	}
	replayed := make([]CitationData, 0, len(rows))
	for _, row := range rows {
		replayed = append(replayed, citationToData(row))
	}
	mergedAgain, _ := mergeCitationsByDocument(replayed)
	if len(mergedAgain) != 1 {
		t.Fatalf("replay = %d chip, ingin 1 chip gabungan", len(mergedAgain))
	}
	if mergedAgain[0].Location != wantLocation {
		t.Errorf("location replay = %q, ingin PERSIS %q", mergedAgain[0].Location, wantLocation)
	}
	if got := fileCitationNarrative(mergedAgain); got != wantNarrative {
		t.Errorf("narasi replay = %q, ingin PERSIS %q", got, wantNarrative)
	}
}

// buildFileRequestAnswer: chip yang dikirim hasil penggabungan, tetapi
// FreezeCitations memuat daftar pre-merge (fix-list !IMPORTANT penjelasan
// sitasi sesuai antar bubble).
func TestBuildFileRequestAnswerFreezesPreMerge(t *testing.T) {
	u := &chatUseCase{Log: logrus.New()}
	chunks := []VectorResult{
		{
			ID: nextTestID(), DocumentID: nextTestID(), DocumentTitle: "Perdir 018",
			PageNumber: 3, Bab: "Bab II", Pasal: "Pasal 1 ayat (3) huruf a",
			Content: "Ketentuan pertama.", Score: 0.72,
		},
		{
			ID: nextTestID(), DocumentID: nextTestID(), DocumentTitle: "Perdir 018",
			PageNumber: 6, Bab: "Bab II", Pasal: "Pasal 2 ayat (2) huruf a",
			Content: "Ketentuan kedua.", Score: 0.75,
		},
	}

	answer, ok := u.buildFileRequestAnswer(chunks, nil, false, 0.75, 50, 0, 0, "test-session", "TEST")
	if !ok {
		t.Fatal("giliran di atas threshold harus dikonversi")
	}
	if len(answer.Citations) != 1 {
		t.Fatalf("chip terkirim = %d, ingin 1 chip gabungan", len(answer.Citations))
	}
	if len(answer.FreezeCitations) != 2 {
		t.Fatalf("FreezeCitations = %d baris, ingin 2 baris pre-merge", len(answer.FreezeCitations))
	}
	if answer.FreezeCitations[0].PageNumber != 3 || answer.FreezeCitations[1].PageNumber != 6 {
		t.Errorf("baris freeze harus memuat halaman 3 dan 6, got %d dan %d",
			answer.FreezeCitations[0].PageNumber, answer.FreezeCitations[1].PageNumber)
	}
}

// toCitations membekukan FreezeCitations bila diisi — baris yang tersimpan
// adalah daftar pre-merge, bukan chip gabungan yang dikirim.
func TestToCitationsFreezesPreMergeList(t *testing.T) {
	u := &chatUseCase{Log: logrus.New()}
	delivered := []CitationData{{
		SourceType: "document", SourceID: "701", DocumentTitle: "Perdir 018",
		PageNumber: 3, Bab: "Bab II", Pasal: "Pasal 1 ayat (3) huruf a dan b, Pasal 2 ayat (2) huruf a",
		Snippet: "…", Location: "Hal. 3 dan 6 Bab II Pasal 1 ayat (3) huruf a dan b, Pasal 2 ayat (2) huruf a",
	}}
	unmerged := []CitationData{
		{SourceType: "document", SourceID: "801", DocumentTitle: "Perdir 018", PageNumber: 3, Bab: "Bab II", Pasal: "Pasal 1 ayat (3) huruf a dan b", Snippet: "a"},
		{SourceType: "document", SourceID: "802", DocumentTitle: "Perdir 018", PageNumber: 6, Bab: "Bab II", Pasal: "Pasal 2 ayat (2) huruf a", Snippet: "b"},
	}

	rows := u.toCitations(801, cachedAnswer{Citations: delivered, FreezeCitations: unmerged}, "test-session", "TEST")

	if len(rows) != 2 {
		t.Fatalf("toCitations() = %d baris, ingin 2 baris pre-merge", len(rows))
	}
	if rows[0].PageNumber != 3 || rows[1].PageNumber != 6 {
		t.Errorf("halaman baris freeze = %d, %d; ingin 3, 6", rows[0].PageNumber, rows[1].PageNumber)
	}
	if rows[0].Pasal != "Pasal 1 ayat (3) huruf a dan b" || rows[1].Pasal != "Pasal 2 ayat (2) huruf a" {
		t.Errorf("pasal baris freeze = %q / %q; ingin baris pre-merge terpisah", rows[0].Pasal, rows[1].Pasal)
	}
}

// FreezeCitations juga harus selamat dari round-trip cache Redis (meta
// mirror-nya sendiri) supaya giliran cache-hit jalur permintaan berkas
// tetap membekukan baris pre-merge yang lengkap.
func TestFreezeMetaSurvivesCacheRoundTrip(t *testing.T) {
	delivered := []CitationData{{
		SourceType: "document", SourceID: "901", DocumentTitle: "Perdir 018",
		PageNumber: 3, Bab: "Bab II", Pasal: "Pasal 1 ayat (3) huruf a dan b, Pasal 2 ayat (2) huruf a",
		Snippet: "…", Location: "Hal. 3 dan 6 Bab II Pasal 1 ayat (3) huruf a dan b, Pasal 2 ayat (2) huruf a",
	}}
	unmerged := []CitationData{
		{SourceType: "document", SourceID: "902", DocumentTitle: "Perdir 018", PageNumber: 3, Bab: "Bab II", Pasal: "Pasal 1 ayat (3) huruf a dan b", Snippet: "a"},
		{SourceType: "document", SourceID: "903", DocumentTitle: "Perdir 018", PageNumber: 6, Bab: "Bab II", Pasal: "Pasal 2 ayat (2) huruf a", Snippet: "b"},
	}

	answer := cachedAnswer{
		Answer:          "Menurut **Perdir 018**, Hal. 3 dan 6 Bab II Pasal 1 ayat (3) huruf a dan b, Pasal 2 ayat (2) huruf a.",
		Citations:       delivered,
		FreezeCitations: unmerged,
	}
	answer.CitationMeta = citationMetaOf(answer.Citations)
	answer.FreezeMeta = citationMetaOf(answer.FreezeCitations)

	encoded, err := json.Marshal(answer)
	if err != nil {
		t.Fatalf("Marshal() error: %v", err)
	}
	var restored cachedAnswer
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatalf("Unmarshal() error: %v", err)
	}

	applyCitationMeta(&restored)

	if len(restored.FreezeCitations) != 2 {
		t.Fatalf("FreezeCitations round-trip = %d baris, ingin 2", len(restored.FreezeCitations))
	}
	if restored.FreezeCitations[0].PageNumber != 3 || restored.FreezeCitations[1].PageNumber != 6 {
		t.Errorf("trio freeze = %d/%d; ingin 3/6 setelah meta dilipat balik",
			restored.FreezeCitations[0].PageNumber, restored.FreezeCitations[1].PageNumber)
	}
	if restored.FreezeCitations[0].Bab != "Bab II" || restored.FreezeCitations[1].Pasal != "Pasal 2 ayat (2) huruf a" {
		t.Errorf("trio freeze bab/pasal salah setelah meta dilipat balik, got %+v", restored.FreezeCitations)
	}
}
