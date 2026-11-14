package chat

import "testing"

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
