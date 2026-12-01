package chat

import (
	"strings"
	"testing"

	"github.com/sirupsen/logrus"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// DROID.md fix-list terbaru ("masih case 'Pasal 2 chunk 26' dan bukan
// ayat"): nomor chunk tidak boleh bocor ke narasi jawaban LLM-1. Label
// sumber prompt sudah tidak membawanya; stripNarrativeChunkLabels adalah
// jaring pengaman terakhir bila model tetap menulisnya.
func TestStripNarrativeChunkLabels(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"label di tengah", "Menurut SOP Cuti, Pasal 2, chunk 26, halaman 5.", "Menurut SOP Cuti, Pasal 2, halaman 5."},
		{"tanpa koma depan", "Pasal 2 chunk 26.", "Pasal 2."},
		{"label berakhiran", "Sumbernya halaman 12 chunk 7", "Sumbernya halaman 12"},
		{"bentuk strip", "lihat chunk-26 ya", "lihat ya"},
		{"kapital", "Pasal 2 Chunk 26 berbunyi", "Pasal 2 berbunyi"},
		{"tanpa label", "Batas lembur 18 jam per pekan.", "Batas lembur 18 jam per pekan."},
		{"kata chunk tanpa nomor dibiarkan", "potongan (chunk) dokumen", "potongan (chunk) dokumen"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := stripNarrativeChunkLabels(tc.in); got != tc.want {
				t.Errorf("stripNarrativeChunkLabels(%q) = %q, ingin %q", tc.in, got, tc.want)
			}
		})
	}
}

// DROID.md fix-list terbaru (baris skor retrieval): model harus tahu seberapa
// kuat konteksnya cocok dengan pertanyaan supaya [[FLAG: no]] / [[CONF: 0]]
// tidak dipakai pada konteks yang kuat. Skor >= strongConfidence (turunan
// threshold admin lewat minimumConfidenceOf; test ini memakai 0.75) membawa
// arahan "jangan menolak", skor lemah hanya angka, tanpa konteks =
// tanpa baris.
func TestRetrievalConfidenceLine(t *testing.T) {
	strong := retrievalConfidenceLine([]VectorResult{{Score: 0.88}}, nil, 0.75)
	if !strings.Contains(strong, "Skor kemiripan konteks terhadap pertanyaan: 88%.") {
		t.Errorf("baris skor harus memuat persentasenya, got %q", strong)
	}
	if !strings.Contains(strong, "TINGGI") || !strings.Contains(strong, "[[FLAG: ask]]") {
		t.Errorf("skor kuat harus membawa arahan jangan-menolak, got %q", strong)
	}

	weak := retrievalConfidenceLine([]VectorResult{{Score: 0.55}}, nil, 0.75)
	if !strings.Contains(weak, "55%") {
		t.Errorf("baris skor lemah tetap memuat angkanya, got %q", weak)
	}
	if strings.Contains(weak, "TINGGI") {
		t.Errorf("skor lemah tidak membawa arahan jangan-menolak, got %q", weak)
	}

	if got := retrievalConfidenceLine(nil, nil, 0.75); got != "" {
		t.Errorf("tanpa konteks tidak ada baris skor, got %q", got)
	}

	// FAQ ikut dihitung: konteks FAQ kuat pun membawa arahan.
	faqOnly := retrievalConfidenceLine(nil, []FaqVectorResult{{entity.Faq{Status: entity.FaqActive}, 0.9}}, 0.75)
	if !strings.Contains(faqOnly, "90%") || !strings.Contains(faqOnly, "TINGGI") {
		t.Errorf("konteks FAQ kuat harus membawa baris skor + arahan, got %q", faqOnly)
	}

	// Baris skor sampai ke prompt (antara kategori dan konteks).
	documentID := nextTestID()
	prompt := buildPrompt("pertanyaan?", []VectorResult{chunkResult(documentID, 5, "Bab I", "Pasal 1", "isi", 0.82)}, nil, "", "", 0.75)
	if !strings.Contains(prompt, "Skor kemiripan konteks terhadap pertanyaan: 82%") {
		t.Errorf("prompt harus memuat baris skor retrieval, got %q", prompt)
	}
	if questionAt, scoreAt, contextAt := strings.Index(prompt, "Pertanyaan:"), strings.Index(prompt, "Skor kemiripan"), strings.Index(prompt, "Konteks:"); questionAt == -1 || scoreAt == -1 || contextAt == -1 || questionAt > scoreAt || scoreAt > contextAt {
		t.Errorf("layout harus pertanyaan -> skor -> konteks, got %q", prompt)
	}
}

// DROID.md fix-list terbaru (penolakan spurius): pertanyaan "syarat izin
// yang diperlukan" ditolak dengan confidence answer 0 padahal embedding
// 0.88 — retrieval kuat + penolakan dikonversi menjadi pertanyaan
// klarifikasi (layout flag ask), confidence answer naik dari 0 ke 0,5.
func TestBuildSpuriousRefusalAsk(t *testing.T) {
	u := &chatUseCase{Log: logrus.New()}

	answer := u.buildSpuriousRefusalAsk("kalau sakit 3-4 hari kerja apa saja syarat izinnya?", 0.88, 0.75, 120, 40, "test-session", "TEST")

	if !answer.IsAsk || !answer.Answered {
		t.Errorf("konversi harus layout flag ask (answered %v, is_ask %v)", answer.Answered, answer.IsAsk)
	}
	if answer.Source != entity.SourceRAG {
		t.Errorf("source = %s, ingin RAG", answer.Source)
	}
	if !strings.Contains(answer.Answer, "?") || len(answer.Answer) > 200 {
		t.Errorf("teks harus pertanyaan klarifikasi singkat, got %q", answer.Answer)
	}
	if len(answer.Citations) != 0 || answer.ContactCard != nil {
		t.Errorf("ask tanpa sitasi (%d) dan tanpa kartu kontak (%v)", len(answer.Citations), answer.ContactCard != nil)
	}
	if answer.ConfidenceAnswer != 0.5 {
		t.Errorf("confidence answer naik dari 0 ke default ask (0,5), got %v", answer.ConfidenceAnswer)
	}
	if answer.Confidence != averageConfidence(0.88, 0.5) {
		t.Errorf("confidence = rata-rata embedding/answer, got %v", answer.Confidence)
	}
}

// flagInstruction harus memuat aturan baru: [[FLAG: no]] hanya untuk
// informasi yang benar-benar absen (bukan konteks kuat yang belum jelas),
// [[CONF: 0,00]] hanya untuk penolakan sungguhan, dan larangan menyebut
// nomor chunk pada jawaban (periksa isi konteks untuk ayat/huruf).
func TestFlagInstructionSpuriousRefusalRules(t *testing.T) {
	for name, instruction := range map[string]string{
		"teks":   systemInstruction,
		"gambar": imageSystemInstruction,
	} {
		if !strings.Contains(instruction, "jangan tulis [[CONF: 0,00]] untuk jawaban yang didukung konteks") {
			t.Errorf("%s: instruksi harus melarang CONF 0 untuk jawaban terdukung konteks", name)
		}
		if !strings.Contains(instruction, "JANGAN menolak") {
			t.Errorf("%s: instruksi harus melarang penolakan saat konteks relevan", name)
		}
		if !strings.Contains(instruction, "nomor chunk") {
			t.Errorf("%s: instruksi harus melarang nomor chunk pada jawaban", name)
		}
		if !strings.Contains(instruction, "periksa ISI konteksnya") {
			t.Errorf("%s: instruksi harus mengarahkan ayat dari isi konteks bila label tanpa ayat", name)
		}
	}
}
