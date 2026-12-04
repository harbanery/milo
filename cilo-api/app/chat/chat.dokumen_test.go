package chat

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// DROID.md terbaru (concern docs/my_concern_dokumen.md): giliran
// ber-basis FAQ menyimpan provenance SATU baris FAQ — faq_id + snippet
// (jawaban FAQ), pertanyaan menumpang kolom judul lewat toCitations.
func TestFaqCitationData(t *testing.T) {
	faq := &FaqVectorResult{
		Faq: entity.Faq{
			ID:       301,
			Question: "Bagaimana prosedur klaim kesehatan?",
			Answer:   "Serahkan kuitansi ke HR dalam 30 hari.",
			Status:   entity.FaqActive,
		},
		Score: 0.91,
	}
	data := faqCitationData(faq)
	if data.SourceType != "faq" {
		t.Fatalf("SourceType = %q, ingin \"faq\"", data.SourceType)
	}
	if data.SourceID != "301" {
		t.Fatalf("SourceID = %q, ingin \"301\" (faq_id)", data.SourceID)
	}
	if data.Title != "Bagaimana prosedur klaim kesehatan?" {
		t.Fatalf("Title = %q, ingin pertanyaan FAQ", data.Title)
	}
	if !strings.Contains(data.Snippet, "Serahkan kuitansi") {
		t.Fatalf("Snippet harus jawaban FAQ, got %q", data.Snippet)
	}
}

// docs/my_concern_dokumen.md Patch 6 (SumberIntentRegex): pertanyaan asal/
// dasar jawaban terdeteksi; permintaan berkas dan pertanyaan biasa tidak.
func TestSourceIntent(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want bool
	}{
		{"sumbernya apa", "sumbernya apa?", true},
		{"sumber dari mana", "itu sumber dari mana?", true},
		{"dasar hukum", "dasar hukumnya apa?", true},
		{"dasarnya", "dasarnya dari mana?", true},
		{"menurut peraturan", "menurut peraturan apa jawaban itu?", true},
		{"menurut dokumen", "menurut dokumen mana aturan itu?", true},
		{"referensi", "referensinya tolong ya", true},
		{"rujukan", "rujukannya apa?", true},
		{"asalnya", "asalnya dari mana sih", true},
		{"pertanyaan pengetahuan", "berapa jatah cuti tahunan?", false},
		{"sapaan", "selamat pagi", false},
		{"permintaan berkas", "kirim dokumennya", false},
		{"presence", "apakah ada dokumen lembur?", false},
		{"menurut saya bukan sumber", "menurut saya cuti 12 hari", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sourceIntent(tc.in); got != tc.want {
				t.Errorf("sourceIntent(%q) = %v, ingin %v", tc.in, got, tc.want)
			}
		})
	}
}

// docs/my_concern_dokumen.md Patch 4 (citationModeFor): permintaan berkas
// dievaluasi LEBIH DULU ("kirim dokumen sumbernya" tetap DISTRIBUSI),
// pertanyaan sumber menjadi RUJUKAN, selain itu DISTRIBUSI. Balasan
// klarifikasi mengikuti pertanyaan aslinya (askReplay).
func TestCitationModeFor(t *testing.T) {
	if got := citationModeFor("tunjukkan dokumennya", nil); got != citationModeDelivery {
		t.Errorf("permintaan berkas harus DISTRIBUSI, got %v", got)
	}
	if got := citationModeFor("kirim dokumen sumbernya", nil); got != citationModeDelivery {
		t.Errorf("berkas dievaluasi lebih dulu — harus DISTRIBUSI, got %v", got)
	}
	if got := citationModeFor("sumbernya apa?", nil); got != citationModeReference {
		t.Errorf("pertanyaan sumber harus RUJUKAN, got %v", got)
	}
	if got := citationModeFor("berapa jatah cuti tahunan?", nil); got != citationModeDelivery {
		t.Errorf("pertanyaan biasa harus DISTRIBUSI, got %v", got)
	}
	if got := citationModeFor("iya", &askReplayContext{Question: "sumbernya apa?"}); got != citationModeReference {
		t.Errorf("balasan klarifikasi ikut pertanyaan sumber (RUJUKAN), got %v", got)
	}
	if got := citationModeFor("iya", &askReplayContext{Question: "kirim dokumennya"}); got != citationModeDelivery {
		t.Errorf("balasan klarifikasi ikut permintaan berkas (DISTRIBUSI), got %v", got)
	}
}

// docs/my_concern_dokumen.md Patch 4 (T9/T10): mode RUJUKAN menghapus
// url/url_available/url_expires_at — atribusi (judul, lokasi, snippet)
// tetap utuh; field url hilang dari JSON lewat omitempty.
func TestPresentCitationsReference(t *testing.T) {
	u := &chatUseCase{Log: logrus.New()}
	citations := []CitationData{{
		SourceType: "document", SourceID: "101",
		DocumentTitle: "SOP Cuti Karyawan 2026", Location: "Hal. 3 Bab II Pasal 7",
		URL: "https://res.cloudinary.com/demo/sop-cuti.pdf", PageNumber: 3,
		URLAvailable: true, URLExpiresAt: "2026-12-04T10:00:00Z",
		Snippet: "Cuti tahunan 12 hari kerja.",
	}}
	presented := u.presentCitations(context.Background(), citations, citationModeReference, "test-session", "TEST")
	if presented[0].URL != "" || presented[0].URLAvailable || presented[0].URLExpiresAt != "" {
		t.Fatalf("mode RUJUKAN harus tanpa URL, got url=%q available=%v expires=%q", presented[0].URL, presented[0].URLAvailable, presented[0].URLExpiresAt)
	}
	if presented[0].DocumentTitle == "" || presented[0].Location == "" || presented[0].Snippet == "" {
		t.Fatalf("atribusi harus tetap utuh, got %+v", presented[0])
	}
	payload, err := json.Marshal(presented)
	if err != nil {
		t.Fatalf("marshal gagal: %v", err)
	}
	encoded := string(payload)
	if strings.Contains(encoded, `"url"`) || strings.Contains(encoded, `"url_expires_at"`) {
		t.Fatalf("JSON mode RUJUKAN tidak boleh memuat url/url_expires_at, got %s", encoded)
	}
	if !strings.Contains(encoded, `"url_available":false`) {
		t.Fatalf("JSON mode RUJUKAN harus memuat url_available:false, got %s", encoded)
	}
	// Sitasi kosong diteruskan apa adanya (tidak ada log mode).
	if got := u.presentCitations(context.Background(), nil, citationModeReference, "test-session", "TEST"); got != nil {
		t.Fatalf("input kosong harus tetap kosong, got %v", got)
	}
}

// docs/my_concern_dokumen.md Patch 4 (T1/T11): mode DISTRIBUSI
// mem-presign URL lewat satu pintu yang sama.
func TestPresentCitationsDelivery(t *testing.T) {
	u := &chatUseCase{Log: logrus.New()}
	citations := []CitationData{{
		SourceType: "document", SourceID: "101",
		DocumentTitle: "SOP Cuti Karyawan 2026",
		URL:           "https://res.cloudinary.com/demo/sop-cuti.pdf", PageNumber: 7,
	}}
	presented := u.presentCitations(context.Background(), citations, citationModeDelivery, "test-session", "TEST")
	if !presented[0].URLAvailable {
		t.Fatalf("mode DISTRIBUSI harus url_available=true, got url=%q", presented[0].URL)
	}
	if !strings.HasSuffix(presented[0].URL, "#page=7") {
		t.Fatalf("mode DISTRIBUSI harus membawa deep link halaman, got %q", presented[0].URL)
	}
}

// docs/my_concern_sitasi.md Patch 5/§4.6 (T13-T17): mode penyajian sitasi di
// detail chat DITURUNKAN dari pesan USER tepat sebelum baris BOT — balasan
// "sumbernya apa?" → RUJUKAN (url hilang, T13), balasan "kirim dokumennya"
// dan jawaban biasa → DISTRIBUSI (T14/T15). Baris tanpa anteseden USER
// (awal window, T16) atau dipisah batas halaman namun pasangannya utuh di
// window (T17) tetap deterministik per pasangan.
func TestHistoryCitationMode(t *testing.T) {
	history := []entity.Message{
		{ID: 1871, Sender: entity.SenderUser, Text: "saya mau nanya soal upacara hari pahlawan dong"},
		{ID: 1872, Sender: entity.SenderBot, Text: "Menurut MAKLUMAT_17 (09-11-2026), Hal. 1."},
		{ID: 1873, Sender: entity.SenderUser, Text: "sumbernya apa?"},
		{ID: 1874, Sender: entity.SenderBot, Text: "Menurut MAKLUMAT_17 (09-11-2026), Hal. 1."},
		{ID: 1875, Sender: entity.SenderUser, Text: "kirim dokumennya"},
		{ID: 1876, Sender: entity.SenderBot, Text: "Menurut MAKLUMAT_17 (09-11-2026), Hal. 1."},
		{ID: 1877, Sender: entity.SenderUser, Text: "berapa jatah cuti tahunan?"},
		{ID: 1878, Sender: entity.SenderBot, Text: "Cuti tahunan 12 hari kerja."},
	}
	if got := historyCitationMode(history, 3); got != citationModeReference {
		t.Errorf("T13: balasan atas \"sumbernya apa?\" harus RUJUKAN, got %v", got)
	}
	if got := historyCitationMode(history, 5); got != citationModeDelivery {
		t.Errorf("T14: balasan atas \"kirim dokumennya\" harus DISTRIBUSI, got %v", got)
	}
	if got := historyCitationMode(history, 7); got != citationModeDelivery {
		t.Errorf("T15: balasan pertanyaan biasa harus DISTRIBUSI, got %v", got)
	}
	if got := historyCitationMode(history, 1); got != citationModeDelivery {
		t.Errorf("balasan atas pertanyaan biasa harus DISTRIBUSI, got %v", got)
	}

	// T16: window riwayat dimulai dari baris BOT (USER di luar window) —
	// anteseden tidak tersedia → fallback aman DISTRIBUSI, tidak menebak.
	page := history[4:]
	if got := historyCitationMode(page, 0); got != citationModeDelivery {
		t.Errorf("T16: baris pertama window tanpa anteseden harus DISTRIBUSI, got %v", got)
	}

	// T17: halaman lanjutan (last_message_id) menurunkan mode konsisten per
	// pasangan yang utuh di dalam window-nya.
	if got := historyCitationMode(page, 2); got != citationModeDelivery {
		t.Errorf("T17: pasangan DISTRIBUSI dalam halaman harus konsisten, got %v", got)
	}
	sourcePage := history[2:]
	if got := historyCitationMode(sourcePage, 1); got != citationModeReference {
		t.Errorf("T17: pasangan RUJUKAN dalam halaman harus konsisten, got %v", got)
	}

	// Anteseden bukan USER (BOT beruntun) dan index <= 0 juga fallback
	// DISTRIBUSI — tidak ada panic, tidak ada tebakan.
	botThenBot := []entity.Message{
		{ID: 1, Sender: entity.SenderBot, Text: "a"},
		{ID: 2, Sender: entity.SenderBot, Text: "b"},
	}
	if got := historyCitationMode(botThenBot, 1); got != citationModeDelivery {
		t.Errorf("anteseden BOT harus DISTRIBUSI, got %v", got)
	}
	if got := historyCitationMode(nil, 0); got != citationModeDelivery {
		t.Errorf("window kosong harus DISTRIBUSI, got %v", got)
	}
}

// DROID.md terbaru ("apabila message source faq di chat, tolong simpan di
// table message_citations juga dengan mengisi faq_id dan snippet saja (namun
// response di chat tetap bukan di sitasi/citation)"): giliran FAQ membekukan
// baris faq (payload Citations tetap NIL) — baris tersimpan ber-faq_id +
// snippet tanpa chunk_id, dan dibaca ulang sebagai sitasi faq.
func TestFaqFreezeRoundTrip(t *testing.T) {
	u := &chatUseCase{Log: logrus.New()}
	faq := &FaqVectorResult{
		Faq: entity.Faq{
			ID:       301,
			Question: "Bagaimana prosedur klaim kesehatan?",
			Answer:   "Serahkan kuitansi ke HR dalam 30 hari.",
			Status:   entity.FaqActive,
		},
		Score: 0.91,
	}
	// Bentuk cachedAnswer giliran FAQ: payload TANPA sitasi, freeze baris FAQ.
	answer := cachedAnswer{
		Answered:        true,
		Source:          "RAG",
		FaqBacked:       true,
		Citations:       nil,
		FreezeCitations: []CitationData{faqCitationData(faq)},
	}
	rows := u.toCitations(77, answer, "test-session", "TEST")
	if len(rows) != 1 {
		t.Fatalf("giliran FAQ harus membekukan 1 baris sitasi, got %d", len(rows))
	}
	if rows[0].FaqID == nil || *rows[0].FaqID != 301 {
		t.Fatalf("baris FAQ harus ber-faq_id 301, got %v", rows[0].FaqID)
	}
	if rows[0].ChunkID != nil {
		t.Fatalf("baris FAQ tidak boleh ber-chunk_id, got %v", rows[0].ChunkID)
	}
	if !strings.Contains(rows[0].Snippet, "Serahkan kuitansi") {
		t.Fatalf("snippet baris FAQ harus jawaban FAQ, got %q", rows[0].Snippet)
	}
	// Baca ulang: baris menjadi sitasi faq (SourceType + SourceID utuh).
	replayed := citationToData(rows[0])
	if replayed.SourceType != "faq" {
		t.Fatalf("replay SourceType = %q, ingin \"faq\"", replayed.SourceType)
	}
	if id, err := strconv.ParseInt(replayed.SourceID, 10, 64); err != nil || id != 301 {
		t.Fatalf("replay SourceID = %q, ingin \"301\"", replayed.SourceID)
	}
}

// DROID.md terbaru (concern docs/my_concern_dokumen.md, kasus 1882): LLM-1
// menulis marker GABUNGAN "[[FLAG: yes, sitasi]]" alih-alih dua marker
// terpisah — regex token-tunggal lama tidak pernah cocok sehingga flag
// bocor utuh ke text + bubbles respons. Ekstraktor token-aware kini
// mencabut "yes" untuk flag jawaban, MENYISAKAN "sitasi" bagi ekstraktor
// sitasi — flag terjawab TERBACA (yes) dan sitasi TAMPIL (true).
func TestExtractCombinedFlag(t *testing.T) {
	raw := "Menurut **MAKLUMAT_17 (09-11-2026) - Panduan Mengikuti Upacara Peringatan Hari Pahlawan Tahun 2026**, Hal. 1, kewajiban mengikuti upacara tersebut diatur dalam maklumat direksi nomor 17/MAKLUMAT/CL.105/KCI/XI/2026.\n\n[[FLAG: yes, sitasi]]"

	text, flag := extractAnswerFlag(raw)
	if flag != "yes" {
		t.Fatalf("flag gabungan harus terbaca \"yes\", got %q", flag)
	}
	if !strings.Contains(text, "[[FLAG: sitasi]]") {
		t.Fatalf("token sitasi harus tersisa bagi ekstraktor berikutnya, got %q", text)
	}

	text, wantsSitasi := extractSitasiFlag(text)
	if !wantsSitasi {
		t.Fatal("token sitasi pada marker gabungan harus menyalakan sitasi")
	}
	if strings.Contains(text, "[[FLAG") {
		t.Fatalf("teks setelah dua tahap masih memuat marker, got %q", text)
	}
	if !strings.Contains(text, "MAKLUMAT_17") || !strings.HasSuffix(text, "XI/2026.") {
		t.Fatalf("isi jawaban harus utuh tanpa flag, got %q", text)
	}

	// Urutan terbalik ("sitasi, yes") harus sama hasilnya.
	reversed, flag := extractAnswerFlag("Jawaban.\n[[FLAG: sitasi, yes]]")
	if flag != "yes" || !strings.Contains(reversed, "[[FLAG: sitasi]]") {
		t.Fatalf("urutan token terbalik: flag=%q teks=%q", flag, reversed)
	}
}

// DROID.md terbaru ("pastikan flag-flag tersebut seharusnya tidak muncul
// di response chat (terutama di bubbles), karena itu hanya keperluan dari
// kodingan saja"): rantai ekstraksi LENGKAP pada teks kasus 1882 tidak
// menyisakan satu pun marker di text maupun NUL sisa scrub.
func TestFlagChainNeverLeaks(t *testing.T) {
	raw := "Menurut **MAKLUMAT_17 (09-11-2026) - Panduan Mengikuti Upacara Peringatan Hari Pahlawan Tahun 2026**, Hal. 1, kewajiban mengikuti upacara tersebut diatur dalam maklumat direksi nomor 17/MAKLUMAT/CL.105/KCI/XI/2026.\n\n[[FLAG: yes, sitasi]]"

	text, flag := extractAnswerFlag(raw)
	text, _, _ = extractAnswerConf(text)
	text, wantsSitasi := extractSitasiFlag(text)
	text, feedback := extractFeedbackFlag(text)
	text = stripStrayFlags(text)

	if flag != "yes" || !wantsSitasi || feedback != "" {
		t.Fatalf("sinyal rantai = (%q, %v, %q), ingin (\"yes\", true, \"\")", flag, wantsSitasi, feedback)
	}
	if strings.Contains(text, "[[FLAG") || strings.Contains(text, "[[CONF") || strings.Contains(text, "\x00") {
		t.Fatalf("marker/NUL tidak boleh tersisa di teks respons, got %q", text)
	}
	if !strings.HasSuffix(text, "XI/2026.") {
		t.Fatalf("jawaban harus berakhir bersih, got %q", text)
	}
}

// stripStrayFlags adalah jaring pengaman terakhir (DROID.md terbaru kasus
// 1882): token yang tidak dikenal pipeline mana pun ("ok"), warisan
// "sitasi_url", dan marker gabungan sisa ikut disapu; teks bersih tidak
// berubah.
func TestStripStrayFlags(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantText string
	}{
		{
			name:     "token tak dikenal",
			input:    "Jawaban.\n[[FLAG: ok]]",
			wantText: "Jawaban.",
		},
		{
			name:     "warisan sitasi_url",
			input:    "Jawaban.\n[[FLAG: sitasi_url]]",
			wantText: "Jawaban.",
		},
		{
			name:     "gabungan yang tersisa",
			input:    "Jawaban.\n[[FLAG: yes, sitasi]]",
			wantText: "Jawaban.",
		},
		{
			name:     "inline di tengah kalimat",
			input:    "Cuti 12 hari [[FLAG: ok]] setelah 12 bulan.",
			wantText: "Cuti 12 hari setelah 12 bulan.",
		},
		{
			name:     "teks bersih tidak berubah",
			input:    "Cuti tahunan 12 hari kerja.",
			wantText: "Cuti tahunan 12 hari kerja.",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := stripStrayFlags(tc.input); got != tc.wantText {
				t.Errorf("stripStrayFlags(%q) = %q, ingin %q", tc.input, got, tc.wantText)
			}
		})
	}
}
