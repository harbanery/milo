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
		// DROID.md fix-list terbaru ("prioritas dari jawaban rag yaitu faq
		// statusnya aktif, baru jawaban dari sitasi dokumen (faq itu source
		// RAG juga, !IMPORTANT)"): FAQ AKTIF kini konteks PRIORITAS jalur
		// RAG (bukan lagi jawaban langsung verbatim), dan isinya tidak
		// boleh dipakai untuk pertanyaan yang tidak dibahas FAQ itu —
		// kebocoran "gaji tanggal 28" ke pertanyaan tak relevan (fix-list
		// !IMPORTANT "behaviour faq seperti dokumen yaitu base knowledge").
		if !strings.Contains(instruction, "sumber PRIORITAS RAG") || !strings.Contains(instruction, "abaikan FAQ") {
			t.Errorf("%s: instruksi harus mengutamakan FAQ AKTIF sebagai konteks RAG dan melarang pemakaiannya di luar pembahasannya", name)
		}
		if strings.Contains(instruction, "konteks pendukung") {
			t.Errorf("%s: instruksi tidak boleh lagi menyebut FAQ sebagai konteks pendukung (kini sumber prioritas RAG)", name)
		}
		if !strings.Contains(instruction, "kategori master data") || !strings.Contains(instruction, "kategori quick chat") {
			t.Errorf("%s: instruksi harus menyesuaikan kategori dari data master maupun kategori quick chat", name)
		}
		// DROID.md fix-list terbaru (tone): "tidak boleh terlalu kaku (lebih
		// baik saya daripada aku)" — jawaban LLM memakai "saya", bukan "aku".
		if !strings.Contains(instruction, "tidak kaku") || !strings.Contains(instruction, "saya (bukan aku)") {
			t.Errorf("%s: instruksi harus memerintahkan nada natural dan kata saya (bukan aku)", name)
		}
		// DROID.md fix-list terbaru: "& tidak perlu memperkenalkan diri
		// lagi kecuali user menanyakan informasi bot" — jawaban tidak
		// membuka dengan perkenalan diri; identitas hanya dijelaskan bila
		// ditanya ("kamu siapa?", "apa itu Cilo?").
		if !strings.Contains(instruction, "memperkenalkan dirimu lagi") {
			t.Errorf("%s: instruksi harus melarang perkenalan diri ulang kecuali user menanyakan informasi bot", name)
		}
		// DROID.md fix-list terbaru: "tidak perlu menjawab halo! di awal
		// kecuali user menyapa" — jawaban tidak membuka dengan sapaan;
		// sapaan hanya dibalas bila pengguna menyapa lebih dulu (jalur
		// basa-basi yang menangani pertukaran sapaan).
		if !strings.Contains(instruction, "Jangan membuka jawaban dengan sapaan") || !strings.Contains(instruction, "menyapa lebih dulu") {
			t.Errorf("%s: instruksi harus melarang sapaan pembuka kecuali pengguna menyapa lebih dulu", name)
		}
		if strings.Contains(instruction, "sapa pengguna dengan ramah") {
			t.Errorf("%s: instruksi tidak boleh lagi menyuruh menyapa pengguna di awal jawaban", name)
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
		// DROID.md fix-list terbaru (flag sitasi): "nama file dokumen harus
		// lengkap tanpa ada tipenya" + "(untuk saat ini masih 'Menurut Nama
		// Dokumen Lengkap.pdf')" — narasi sumber menyebut nama dokumen
		// lengkap TANPA ekstensi/tipe filenya.
		if !strings.Contains(instruction, "TANPA ekstensi/tipe filenya") || !strings.Contains(instruction, "disebut \"Menurut SOP Cuti Karyawan 2026 - v2 - 2026-01-15,") {
			t.Errorf("%s: instruksi harus mengajarkan narasi sumber tanpa ekstensi/tipe file", name)
		}
		// DROID.md fix-list terbaru (flag sitasi): "serta tambahkan ayat
		// jika memungkinkan" — narasi sumber menyebut pasal/ayatnya bila
		// tersedia pada konteks.
		if !strings.Contains(instruction, "pasal/ayat") || !strings.Contains(instruction, "Pasal 7 ayat (1)") {
			t.Errorf("%s: instruksi harus mengajarkan sebutan pasal/ayat pada narasi sumber", name)
		}
		// DROID.md fix-list: "di-bold untuk kata-kata penting (pakai format
		// [**bold**] tanpa kurung kotak)" — both answer instructions must
		// tell LLM-1 to bold key words with markdown **.
		if !strings.Contains(instruction, "**tebal**") {
			t.Errorf("%s: instruksi harus memerintahkan bold kata penting memakai **tebal**", name)
		}
		// DROID.md fix-list terbaru: "pastikan jawaban tidak terpotong
		// seperti ini '... yang men[1]' karena ada nomor sitasi dari
		// generate answer" — kutipan verbatim berhenti pada batas
		// kalimat/butir utuh, tidak pernah di tengah kata/kalimat.
		if !strings.Contains(instruction, "batas kalimat atau butir yang utuh") || !strings.Contains(instruction, "tengah kata") {
			t.Errorf("%s: instruksi harus memerintahkan kutipan berhenti pada batas kalimat/butir utuh, bukan di tengah kata", name)
		}
		// DROID.md fix-list terbaru (confidence average): instruksi harus
		// meminta self-assessment [[CONF: x]] pada baris terakhir.
		if !strings.Contains(instruction, "[[CONF: 0,00]]") {
			t.Errorf("%s: instruksi harus memuat marker confidence [[CONF: 0,00]]", name)
		}
	}
	// Jalur basa-basi juga diajarkan marker confidence yang sama.
	if !strings.Contains(conversationalSystemInstruction, "[[CONF: 0,00]]") {
		t.Error("conversationalSystemInstruction harus memuat marker confidence [[CONF: 0,00]]")
	}
	// Jalur basa-basi (sapaan/ucapan terima kasih) juga dilarang
	// memperkenalkan diri ulang (fix-list terbaru) — balasan sapaan
	// langsung menanggapi, bukan membuka "Halo, saya Cilo...".
	if !strings.Contains(conversationalSystemInstruction, "memperkenalkan dirimu lagi") {
		t.Error("conversationalSystemInstruction harus melarang perkenalan diri ulang kecuali user menanyakan informasi bot")
	}
}

// DROID.md fix-list terbaru (confidence average): "confidence itu value
// average dari confidence embedding dan generate answer, ada confidence
// embedding dan confidence answer". extractAnswerConf harus membuang marker
// [[CONF: x]] dari teks (titik/koma desimal, model menulis persen) dan
// flagDefaultConfidence memberi default per flag; averageConfidence
// merata-rata kedua komponen (2 desimal).
func TestExtractAnswerConf(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		wantText  string
		wantConf  float64
		wantFound bool
	}{
		{
			name:      "koma desimal di baris terakhir",
			input:     "Cuti tahunan 12 hari kerja.\n[[FLAG: yes]] [[CONF: 0,85]]",
			wantText:  "Cuti tahunan 12 hari kerja.\n[[FLAG: yes]]",
			wantConf:  0.85,
			wantFound: true,
		},
		{
			name:      "titik desimal",
			input:     "Jawaban.\n[[CONF: 0.7]]",
			wantText:  "Jawaban.",
			wantConf:  0.7,
			wantFound: true,
		},
		{
			name:      "model menulis persen — diskalakan",
			input:     "Jawaban.\n[[CONF: 85]]",
			wantText:  "Jawaban.",
			wantConf:  0.85,
			wantFound: true,
		},
		{
			name:      "nilai di luar rentang di-clamp",
			input:     "Jawaban.\n[[CONF: 1,4]]",
			wantText:  "Jawaban.",
			wantConf:  1,
			wantFound: true,
		},
		{
			name:      "marker inline di tengah kalimat dibersihkan",
			input:     "Keyakinan [[CONF: 0.9]] penuh.",
			wantText:  "Keyakinan penuh.",
			wantConf:  0.9,
			wantFound: true,
		},
		{
			name:      "tanpa marker",
			input:     "Jawaban biasa.",
			wantText:  "Jawaban biasa.",
			wantConf:  0,
			wantFound: false,
		},
		{
			name:      "dua marker — terakhir menang",
			input:     "Jawaban.\n[[CONF: 0.4]] [[CONF: 0,95]]",
			wantText:  "Jawaban.",
			wantConf:  0.95,
			wantFound: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotText, gotConf, gotFound := extractAnswerConf(tc.input)
			if gotText != tc.wantText {
				t.Errorf("teks = %q, ingin %q", gotText, tc.wantText)
			}
			if gotConf != tc.wantConf {
				t.Errorf("confidence = %v, ingin %v", gotConf, tc.wantConf)
			}
			if gotFound != tc.wantFound {
				t.Errorf("found = %v, ingin %v", gotFound, tc.wantFound)
			}
		})
	}

	// Ekstraksi berantai penuh (terjawab → conf → sitasi → nada) tidak
	// boleh menyisakan marker apa pun di teks.
	raw := "Jawaban.\n[[FLAG: yes]] [[CONF: 0,8]] [[FLAG: sitasi]] [[FLAG: pujian]]"
	text, flag := extractAnswerFlag(raw)
	text, conf, found := extractAnswerConf(text)
	text, wantsSitasi := extractSitasiFlag(text)
	text, feedback := extractFeedbackFlag(text)
	if text != "Jawaban." || flag != "yes" || conf != 0.8 || !found || !wantsSitasi || feedback != "pujian" {
		t.Errorf("ekstraksi berantai = (%q, %q, %v, %v, %v, %q), ingin (%q, %q, 0.8, true, true, %q)",
			text, flag, conf, found, wantsSitasi, feedback, "Jawaban.", "yes", "pujian")
	}
}

// flagDefaultConfidence mengikuti flag jawaban saat marker [[CONF: x]]
// tidak ditulis LLM-1: yes → 1, ask → 0.5, no → 0.
func TestFlagDefaultConfidence(t *testing.T) {
	cases := map[string]float64{
		"yes": 1,
		"ask": 0.5,
		"no":  0,
		"":    1,
	}
	for flag, want := range cases {
		if got := flagDefaultConfidence(flag); got != want {
			t.Errorf("flagDefaultConfidence(%q) = %v, ingin %v", flag, got, want)
		}
	}
}

// averageConfidence merata-ratakan komponen embedding dan answer dengan
// pembulatan 2 desimal (0.72 dan 0.85 → 0.78; konvensi rounding sama dengan
// bestConfidence).
func TestAverageConfidence(t *testing.T) {
	if got := averageConfidence(0.72, 0.85); got != 0.78 {
		t.Errorf("averageConfidence(0.72, 0.85) = %v, ingin 0.78", got)
	}
	if got := averageConfidence(0.45, 0); got != 0.23 {
		t.Errorf("averageConfidence(0.45, 0) = %v, ingin 0.23 (fallback tanpa jawaban)", got)
	}
	if got := averageConfidence(1, 1); got != 1 {
		t.Errorf("averageConfidence(1, 1) = %v, ingin 1", got)
	}
}

// stripNarrativeFileExtensions menghapus tipe/ekstensi berkas dari sebutan
// naratif dokumen pada teks jawaban (DROID.md fix-list terbaru flag sitasi:
// "(untuk saat ini masih 'Menurut Nama Dokumen Lengkap.pdf')" — nama file
// harus lengkap TANPA tipenya), sementara URL ter-presign (segment jalur
// berisi "/") dan teks biasa tidak tersentuh.
func TestStripNarrativeFileExtensions(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "narasi sumber pdf",
			in:   "Menurut Nama Dokumen Lengkap.pdf, cuti tahunan 12 hari kerja.",
			want: "Menurut Nama Dokumen Lengkap, cuti tahunan 12 hari kerja.",
		},
		{
			name: "nama panjang bertanggal",
			in:   "Menurut SOP Cuti Karyawan 2026 - v2 - 2026-01-15.pdf, izin diajukan lewat aplikasi.",
			want: "Menurut SOP Cuti Karyawan 2026 - v2 - 2026-01-15, izin diajukan lewat aplikasi.",
		},
		{
			name: "pptx uppercase",
			in:   "Panduan_Slide.PPTX membahas prosedurnya.",
			want: "Panduan_Slide membahas prosedurnya.",
		},
		{
			name: "txt di akhir kalimat",
			in:   "Ketentuannya ada pada Panduan Absensi.txt.",
			want: "Ketentuannya ada pada Panduan Absensi.",
		},
		{
			name: "dua sebutan sekaligus",
			in:   "Menurut Perdir Izin.pdf dan SOP Sakit.pdf, keduanya 2 hari.",
			want: "Menurut Perdir Izin dan SOP Sakit, keduanya 2 hari.",
		},
		{
			name: "url ter-presign tetap utuh",
			in:   "Unduh di https://storage.host/bucket/Panduan_Cuti_2026.pdf?token=abc ya.",
			want: "Unduh di https://storage.host/bucket/Panduan_Cuti_2026.pdf?token=abc ya.",
		},
		{
			name: "teks biasa tanpa ekstensi",
			in:   "Izin sakit 1 sampai 2 hari kerja wajib memberitahukan atasan.",
			want: "Izin sakit 1 sampai 2 hari kerja wajib memberitahukan atasan.",
		},
		{
			name: "angka desimal bukan ekstensi",
			in:   "Batasnya 18 (delapan belas) jam, skor 0,85.",
			want: "Batasnya 18 (delapan belas) jam, skor 0,85.",
		},
	}
	for _, tc := range cases {
		if got := stripNarrativeFileExtensions(tc.in); got != tc.want {
			t.Errorf("%s: stripNarrativeFileExtensions(%q) = %q, ingin %q", tc.name, tc.in, got, tc.want)
		}
	}
}
