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

// DROID.md fix-list: flag terjawab dari prompt LLM-1 ([[FLAG: yes|no|ask]]
// di baris terakhir). extractAnswerFlag harus membuang markernya dari teks
// dan melaporkan flag yang dipakai; tanpa marker dianggap "yes" (kompatibel
// jawaban lama yang di-cache). "ask" (fix-list terbaru) = kurang yakin
// karena pertanyaan kurang jelas namun masih dalam konteks — bot bertanya
// klarifikasi, bukan meminta maaf.
func TestExtractAnswerFlag(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantText string
		wantFlag string
	}{
		{
			name:     "flag yes di akhir",
			input:    "Klaim diajukan maksimal 14 hari kerja.\n\n[[FLAG: yes]]",
			wantText: "Klaim diajukan maksimal 14 hari kerja.",
			wantFlag: "yes",
		},
		{
			name:     "flag no di akhir",
			input:    "Mohon maaf, saya tidak yakin karena informasi mengenai pesangon tidak terdapat dalam konteks yang diberikan.\n[[FLAG: no]]",
			wantText: "Mohon maaf, saya tidak yakin karena informasi mengenai pesangon tidak terdapat dalam konteks yang diberikan.",
			wantFlag: "no",
		},
		{
			name:     "flag ask di akhir (pertanyaan klarifikasi)",
			input:    "Maksudnya cuti tahunan atau cuti besar? Mohon diperjelas ya.\n[[FLAG: ask]]",
			wantText: "Maksudnya cuti tahunan atau cuti besar? Mohon diperjelas ya.",
			wantFlag: "ask",
		},
		{
			name:     "flag kapital dan spasi longgar",
			input:    "Jawaban.\n  [[FLAG:   YES ]]  ",
			wantText: "Jawaban.",
			wantFlag: "yes",
		},
		{
			name:     "tanpa flag dianggap terjawab",
			input:    "Jawaban biasa tanpa marker.",
			wantText: "Jawaban biasa tanpa marker.",
			wantFlag: "yes",
		},
		{
			name:     "flag terakhir yang dipakai",
			input:    "Baris.\n[[FLAG: yes]]\nPenutup.\n[[FLAG: no]]",
			wantText: "Baris.\n\nPenutup.",
			wantFlag: "no",
		},
		{
			name:     "flag inline di tengah kalimat tetap dibersihkan",
			input:    "Cuti tahunan 12 hari [[FLAG: yes]] setelah 12 bulan kerja.",
			wantText: "Cuti tahunan 12 hari setelah 12 bulan kerja.",
			wantFlag: "yes",
		},
		{
			name:     "flag inline ask di tengah kalimat",
			input:    "Maksudnya [[FLAG: ask]] cuti tahunan atau cuti besar?",
			wantText: "Maksudnya cuti tahunan atau cuti besar?",
			wantFlag: "ask",
		},
		{
			name:     "teks hanya flag",
			input:    "[[FLAG: no]]",
			wantText: "",
			wantFlag: "no",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotText, gotFlag := extractAnswerFlag(tc.input)
			if gotText != tc.wantText {
				t.Errorf("teks = %q, ingin %q", gotText, tc.wantText)
			}
			if gotFlag != tc.wantFlag {
				t.Errorf("flag = %q, ingin %q", gotFlag, tc.wantFlag)
			}
		})
	}
}

// DROID.md fix-list terbaru (flag sitasi): "apabila user tidak meminta
// sitasi/dokumen yang terkait maka sitasi tidak tampil, namun jika
// sebaliknya maka sitasi muncul (dan sekarang sitasi ... berbentuk narasi
// seperti 'Menurut...' ... & takeout flag sitasi url)". extractSitasiFlag
// membuang markernya dan melaporkan hadir/tidaknya — hadir hanya bila
// pengguna meminta sitasi/dokumen/sumber.
func TestExtractSitasiFlag(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantText string
		wantFlag bool
	}{
		{
			name:     "flag di baris terakhir",
			input:    "Menurut Panduan Cuti, cuti tahunan 12 hari kerja.\n[[FLAG: sitasi]]",
			wantText: "Menurut Panduan Cuti, cuti tahunan 12 hari kerja.",
			wantFlag: true,
		},
		{
			name:     "tanpa flag berarti tidak diminta",
			input:    "Cuti tahunan 12 hari kerja.",
			wantText: "Cuti tahunan 12 hari kerja.",
			wantFlag: false,
		},
		{
			name:     "bersama flag terjawab",
			input:    "Jawaban.\n[[FLAG: yes]]\n[[FLAG: sitasi]]",
			wantText: "Jawaban.\n[[FLAG: yes]]",
			wantFlag: true,
		},
		{
			name:     "kapital dan spasi longgar",
			input:    "Jawaban.\n  [[FLAG:   SITASI ]]  ",
			wantText: "Jawaban.",
			wantFlag: true,
		},
		{
			name:     "marker inline di tengah kalimat tetap dibersihkan",
			input:    "Silakan cek [[FLAG: sitasi]] dokumen berikut.",
			wantText: "Silakan cek dokumen berikut.",
			wantFlag: true,
		},
		{
			name:     "teks hanya flag",
			input:    "[[FLAG: sitasi]]",
			wantText: "",
			wantFlag: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotText, gotFlag := extractSitasiFlag(tc.input)
			if gotText != tc.wantText {
				t.Errorf("teks = %q, ingin %q", gotText, tc.wantText)
			}
			if gotFlag != tc.wantFlag {
				t.Errorf("flag sitasi = %v, ingin %v", gotFlag, tc.wantFlag)
			}
		})
	}

	// Ekstraksi dua tahap (yes/no/ask dulu, sitasi kemudian) menghasilkan
	// teks bersih; marker sitasi_url warisan (run sebelumnya, kini
	// di-takeout) TIDAK dikenali sebagai flag sitasi dan tidak boleh
	// lolos begitu saja ke tampilan.
	raw := "Jawaban.\n[[FLAG: ask]]\n[[FLAG: sitasi]]"
	text, flag := extractAnswerFlag(raw)
	text, wantsSitasi := extractSitasiFlag(text)
	if text != "Jawaban." || flag != "ask" || !wantsSitasi {
		t.Errorf("ekstraksi dua tahap = (%q, %q, %v), ingin (%q, %q, true)", text, flag, wantsSitasi, "Jawaban.", "ask")
	}
	legacy, legacyFlag := extractSitasiFlag("Jawaban.\n[[FLAG: sitasi_url]]")
	if legacyFlag {
		t.Errorf("marker warisan sitasi_url tidak boleh dihitung sebagai flag sitasi, got %q", legacy)
	}
}

// TestExtractFeedbackFlag memastikan marker nada [[FLAG: kritik]] /
// [[FLAG: pujian]] (fix-list terbaru "flag pujian/kritikan") terdeteksi dan
// dibersihkan dari teks jawaban — kritik menampilkan kartu kontak, pujian
// menampilkan quick chat; marker lain tidak terganggu.
func TestExtractFeedbackFlag(t *testing.T) {
	cases := []struct {
		name     string
		input    string
		wantText string
		wantFlag string
	}{
		{
			name:     "kritik di baris terakhir",
			input:    "Maaf atas ketidaknyamanannya.\n[[FLAG: kritik]]",
			wantText: "Maaf atas ketidaknyamanannya.",
			wantFlag: "kritik",
		},
		{
			name:     "pujian di baris terakhir",
			input:    "Terima kasih kembali!\n[[FLAG: pujian]]",
			wantText: "Terima kasih kembali!",
			wantFlag: "pujian",
		},
		{
			name:     "tanpa flag berarti nada netral",
			input:    "Selamat pagi!",
			wantText: "Selamat pagi!",
			wantFlag: "",
		},
		{
			name:     "bersama flag terjawab dan sitasi",
			input:    "Jawaban.\n[[FLAG: yes]]\n[[FLAG: sitasi]]\n[[FLAG: kritik]]",
			wantText: "Jawaban.\n[[FLAG: yes]]\n[[FLAG: sitasi]]",
			wantFlag: "kritik",
		},
		{
			name:     "kapital dan spasi longgar",
			input:    "Jawaban.\n  [[FLAG:   PUJIAN ]]  ",
			wantText: "Jawaban.",
			wantFlag: "pujian",
		},
		{
			name:     "marker inline di tengah kalimat tetap dibersihkan",
			input:    "Terima kasih [[FLAG: pujian]] atas pujiannya.",
			wantText: "Terima kasih atas pujiannya.",
			wantFlag: "pujian",
		},
		{
			name:     "dua marker — terakhir menang",
			input:    "Jawaban.\n[[FLAG: pujian]]\n[[FLAG: kritik]]",
			wantText: "Jawaban.",
			wantFlag: "kritik",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotText, gotFlag := extractFeedbackFlag(tc.input)
			if gotText != tc.wantText {
				t.Errorf("teks = %q, ingin %q", gotText, tc.wantText)
			}
			if gotFlag != tc.wantFlag {
				t.Errorf("flag nada = %q, ingin %q", gotFlag, tc.wantFlag)
			}
		})
	}

	// Ekstraksi berantai (terjawab → sitasi → nada) menghasilkan teks
	// bersih tanpa marker apa pun yang bocor ke tampilan.
	raw := "Jawaban.\n[[FLAG: yes]]\n[[FLAG: sitasi]]\n[[FLAG: pujian]]"
	text, flag := extractAnswerFlag(raw)
	text, wantsSitasi := extractSitasiFlag(text)
	text, feedback := extractFeedbackFlag(text)
	if text != "Jawaban." || flag != "yes" || !wantsSitasi || feedback != "pujian" {
		t.Errorf("ekstraksi berantai = (%q, %q, %v, %q), ingin (%q, %q, true, %q)",
			text, flag, wantsSitasi, feedback, "Jawaban.", "yes", "pujian")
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
		// DROID.md fix-list terbaru (tone): "tidak boleh terlalu kaku (lebih
		// baik saya daripada aku)" — jawaban LLM memakai "saya", bukan "aku".
		if !strings.Contains(instruction, "tidak kaku") || !strings.Contains(instruction, "saya (bukan aku)") {
			t.Errorf("%s: instruksi harus memerintahkan nada natural dan kata saya (bukan aku)", name)
		}
		if !strings.Contains(instruction, "[[FLAG: yes]]") || !strings.Contains(instruction, "[[FLAG: no]]") {
			t.Errorf("%s: instruksi harus memuat flag terjawab [[FLAG: yes|no]]", name)
		}
		// DROID.md fix-list terbaru (flag ask): kurang yakin karena
		// pertanyaan kurang jelas namun masih dalam konteks → bot bertanya
		// klarifikasi, bukan meminta maaf.
		if !strings.Contains(instruction, "[[FLAG: ask]]") {
			t.Errorf("%s: instruksi harus memuat flag ask [[FLAG: ask]]", name)
		}
		// DROID.md fix-list terbaru (flag sitasi): emit only when the user
		// asks for the citation/document/source, and narrate sources
		// ("Menurut ..."); the former sitasi_url flag was taken out.
		if !strings.Contains(instruction, "[[FLAG: sitasi]]") {
			t.Errorf("%s: instruksi harus memuat flag sitasi [[FLAG: sitasi]]", name)
		}
		// DROID.md fix-list terbaru (flag pujian/kritikan): kritik →
		// contact card, pujian → quick chat.
		if !strings.Contains(instruction, "[[FLAG: kritik]]") || !strings.Contains(instruction, "[[FLAG: pujian]]") {
			t.Errorf("%s: instruksi harus memuat flag pujian/kritikan [[FLAG: kritik]] dan [[FLAG: pujian]]", name)
		}
		// Jalur basa-basi juga diajarkan flag nada yang sama.
		if !strings.Contains(conversationalSystemInstruction, "[[FLAG: kritik]]") || !strings.Contains(conversationalSystemInstruction, "[[FLAG: pujian]]") {
			t.Error("conversationalSystemInstruction harus memuat flag pujian/kritikan")
		}
		if strings.Contains(instruction, "[[FLAG: sitasi_url]]") {
			t.Errorf("%s: flag sitasi_url sudah di-takeout oleh fix-list terbaru", name)
		}
		if !strings.Contains(instruction, "Menurut") {
			t.Errorf("%s: instruksi harus mengajarkan atribusi sumber naratif (Menurut ...)", name)
		}
		// DROID.md fix-list: "di-bold untuk kata-kata penting (pakai format
		// [**bold**] tanpa kurung kotak)" — both answer instructions must
		// tell LLM-1 to bold key words with markdown **.
		if !strings.Contains(instruction, "**tebal**") {
			t.Errorf("%s: instruksi harus memerintahkan bold kata penting memakai **tebal**", name)
		}
	}
}
