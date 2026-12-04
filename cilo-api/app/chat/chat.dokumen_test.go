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
