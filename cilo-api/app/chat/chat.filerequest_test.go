package chat

import (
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
		{"pertanyaan pengetahuan", "berapa hari cuti tahunan?", false},
		{"kirim tanpa benda berkas", "cara kirim laporan ke HR?", false},
		{"sapaan", "selamat pagi", false},
		{"kontak saja", "kirim ke email saya ya", false},
		{"kosong", "", false},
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
	if !strings.Contains(answer.Answer, "Menurut **SOP Cuti Karyawan 2026**, Bab II, Pasal 7 ayat (1).") {
		t.Errorf("teks jawaban harus narasi sumber, got %q", answer.Answer)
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
