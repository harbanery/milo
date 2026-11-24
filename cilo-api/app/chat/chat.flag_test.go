package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/cilo-chatbot/cilo-api/helper"
)

// DROID.md fix-list (dipulihkan setelah hilang di refactor BIGINT): deadline
// LLM-1 di-floor 30 detik — generateContent flash lewat proxy rutin butuh
// lebih dari default admin 5 detik ("502 ... context deadline exceeded").
// Nilai admin di atas floor dihormati apa adanya.
func TestGenerationTimeoutFloorsSmallSettings(t *testing.T) {
	small := helper.AppSettings{TimeoutSeconds: 5}
	if got := generationTimeout(small); got != 30*time.Second {
		t.Errorf("generationTimeout(5s) = %v, ingin floor 30s", got)
	}
	large := helper.AppSettings{TimeoutSeconds: 60}
	if got := generationTimeout(large); got != 60*time.Second {
		t.Errorf("generationTimeout(60s) = %v, ingin 60s (nilai admin dihormati)", got)
	}
}

// DROID.md fix-list: flag terjawab dari prompt LLM-1 ([[FLAG: yes|no]] di
// baris terakhir). extractAnswerFlag harus membuang markernya dari teks dan
// melaporkan terjawab/tidak; tanpa marker dianggap terjawab (kompatibel
// jawaban lama yang di-cache).
func TestExtractAnswerFlag(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantText string
		wantYes  bool
	}{
		{
			name:     "flag yes di akhir",
			input:    "Klaim diajukan maksimal 14 hari kerja.\n\n[[FLAG: yes]]",
			wantText: "Klaim diajukan maksimal 14 hari kerja.",
			wantYes:  true,
		},
		{
			name:     "flag no di akhir",
			input:    "Mohon maaf, saya tidak yakin karena informasi mengenai pesangon tidak terdapat dalam konteks yang diberikan.\n[[FLAG: no]]",
			wantText: "Mohon maaf, saya tidak yakin karena informasi mengenai pesangon tidak terdapat dalam konteks yang diberikan.",
			wantYes:  false,
		},
		{
			name:     "flag kapital dan spasi longgar",
			input:    "Jawaban.\n  [[FLAG:   YES ]]  ",
			wantText: "Jawaban.",
			wantYes:  true,
		},
		{
			name:     "tanpa flag dianggap terjawab",
			input:    "Jawaban biasa tanpa marker.",
			wantText: "Jawaban biasa tanpa marker.",
			wantYes:  true,
		},
		{
			name:     "flag terakhir yang dipakai",
			input:    "Baris.\n[[FLAG: yes]]\nPenutup.\n[[FLAG: no]]",
			wantText: "Baris.\n\nPenutup.",
			wantYes:  false,
		},
		{
			name:     "flag inline di tengah kalimat tetap dibersihkan",
			input:    "Cuti tahunan 12 hari [[FLAG: yes]] setelah 12 bulan kerja.",
			wantText: "Cuti tahunan 12 hari setelah 12 bulan kerja.",
			wantYes:  true,
		},
		{
			name:     "flag inline no di tengah kalimat",
			input:    "Mohon maaf [[FLAG: no]] informasi tidak tersedia.",
			wantText: "Mohon maaf informasi tidak tersedia.",
			wantYes:  false,
		},
		{
			name:     "teks hanya flag",
			input:    "[[FLAG: no]]",
			wantText: "",
			wantYes:  false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotText, gotYes := extractAnswerFlag(tc.input)
			if gotText != tc.wantText {
				t.Errorf("teks = %q, ingin %q", gotText, tc.wantText)
			}
			if gotYes != tc.wantYes {
				t.Errorf("terjawab = %v, ingin %v", gotYes, tc.wantYes)
			}
		})
	}
}

// DROID.md fix-list terbaru (flag sitasi url): "apabila user tidak meminta
// sitasi/dokumen yang terkait maka url sitasi tidak tampil, namun jika
// meminta maka url tampil". extractSitasiURLFlag membuang markernya dan
// melaporkan hadir/tidaknya; stripCitationURLs mengosongkan url sitasi
// ketika flag tidak hadir (metadata sitasi tetap tampil).
func TestExtractSitasiURLFlag(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantText string
		wantFlag bool
	}{
		{
			name:     "flag di baris terakhir",
			input:    "Cuti tahunan 12 hari kerja.\n[[FLAG: sitasi_url]]",
			wantText: "Cuti tahunan 12 hari kerja.",
			wantFlag: true,
		},
		{
			name:     "tanpa flag berarti tidak diminta",
			input:    "Cuti tahunan 12 hari kerja.",
			wantText: "Cuti tahunan 12 hari kerja.",
			wantFlag: false,
		},
		{
			// Marker terjawab BUKAN tanggung jawab fungsi ini (dibersihkan
			// extractAnswerFlag) — di sini hanya marker sitasi_url yang hilang.
			name:     "bersama flag terjawab",
			input:    "Jawaban.\n[[FLAG: yes]]\n[[FLAG: sitasi_url]]",
			wantText: "Jawaban.\n[[FLAG: yes]]",
			wantFlag: true,
		},
		{
			name:     "kapital dan spasi longgar",
			input:    "Jawaban.\n  [[FLAG:   SITASI_URL ]]  ",
			wantText: "Jawaban.",
			wantFlag: true,
		},
		{
			name:     "marker inline di tengah kalimat tetap dibersihkan",
			input:    "Silakan cek [[FLAG: sitasi_url]] dokumen berikut.",
			wantText: "Silakan cek dokumen berikut.",
			wantFlag: true,
		},
		{
			name:     "teks hanya flag",
			input:    "[[FLAG: sitasi_url]]",
			wantText: "",
			wantFlag: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotText, gotFlag := extractSitasiURLFlag(tc.input)
			if gotText != tc.wantText {
				t.Errorf("teks = %q, ingin %q", gotText, tc.wantText)
			}
			if gotFlag != tc.wantFlag {
				t.Errorf("flag sitasi url = %v, ingin %v", gotFlag, tc.wantFlag)
			}
		})
	}

	// Ekstraksi dua tahap (yes/no dulu, sitasi_url kemudian) harus
	// menghasilkan teks bersih yang sama dengan urutan sebaliknya.
	raw := "Jawaban.\n[[FLAG: yes]]\n[[FLAG: sitasi_url]]"
	text, answered := extractAnswerFlag(raw)
	text, wantsURL := extractSitasiURLFlag(text)
	if text != "Jawaban." || !answered || !wantsURL {
		t.Errorf("ekstraksi dua tahap = (%q, %v, %v), ingin (%q, true, true)", text, answered, wantsURL, "Jawaban.")
	}
}

// DROID.md fix-list terbaru (flag sitasi url): tanpa flag, sitasi jawaban
// segar kehilangan url unduhannya (cache ikut menyimpan versi tanpa url);
// metadatanya tetap utuh.
func TestStripCitationURLs(t *testing.T) {
	citations := []CitationData{
		{DocumentTitle: "Panduan Cuti", URL: "https://minio.example/bucket/a.pdf?X-Amz-Signature=x"},
		{DocumentTitle: "Panduan Lembur", URL: "https://res.cloudinary.com/demo/raw/upload/a.pdf"},
	}
	stripped := stripCitationURLs(citations)
	for i, citation := range stripped {
		if citation.URL != "" {
			t.Errorf("sitasi %d: url harus kosong, dapat %q", i, citation.URL)
		}
		if citation.DocumentTitle == "" {
			t.Errorf("sitasi %d: metadata judul tidak boleh ikut terhapus", i)
		}
	}
}

// DROID.md fix-list ("untuk prompt perlu perubahan untuk instruksi"): the
// LLM-1 system instructions must carry the citation and category rules
// themselves — cite [n] only for document sources labeled [n] (never the
// verbose "[Sumber n]" label, which no longer exists in buildPrompt), never
// write a source number for an FAQ-sourced answer, stay inside the
// discussed category from BOTH the master-data category and the quick chat
// category, and always end with the [[FLAG: yes|no]] marker instruction.
func TestSystemInstructionCitationRules(t *testing.T) {
	for name, instruction := range map[string]string{
		"teks":   systemInstruction,
		"gambar": imageSystemInstruction,
	} {
		if !strings.Contains(instruction, "[n]") {
			t.Errorf("%s: instruksi harus menyebut label sumber dokumen [n]", name)
		}
		if strings.Contains(instruction, "[Sumber n]") {
			t.Errorf("%s: instruksi masih memakai label usang [Sumber n] (buildPrompt melabeli [n])", name)
		}
		if !strings.Contains(instruction, "bersumber FAQ") || !strings.Contains(instruction, "TANPA nomor sumber") {
			t.Errorf("%s: instruksi harus melarang nomor sumber untuk jawaban bersumber FAQ", name)
		}
		if !strings.Contains(instruction, "kategori master data") || !strings.Contains(instruction, "kategori quick chat") {
			t.Errorf("%s: instruksi harus menyesuaikan kategori dari data master maupun kategori quick chat", name)
		}
		if !strings.Contains(instruction, "[[FLAG: yes]]") || !strings.Contains(instruction, "[[FLAG: no]]") {
			t.Errorf("%s: instruksi harus memuat flag terjawab [[FLAG: yes|no]]", name)
		}
		// DROID.md fix-list terbaru (flag sitasi url): both instructions must
		// teach the optional [[FLAG: sitasi_url]] marker — emitted only when
		// the user asks for the document/source/link.
		if !strings.Contains(instruction, "[[FLAG: sitasi_url]]") {
			t.Errorf("%s: instruksi harus memuat flag sitasi url [[FLAG: sitasi_url]]", name)
		}
		// DROID.md fix-list: "di-bold untuk kata-kata penting (pakai format
		// [**bold**] tanpa kurung kotak)" — both answer instructions must
		// tell LLM-1 to bold key words with markdown **.
		if !strings.Contains(instruction, "**tebal**") {
			t.Errorf("%s: instruksi harus memerintahkan bold kata penting memakai **tebal**", name)
		}
	}
}
