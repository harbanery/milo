package helper

import "testing"

// docs/my_concern_answer.md Langkah 1: normalisasi pertanyaan untuk identitas
// cache — huruf kecil, tanda baca tepi dibuang, spasi dirapikan.
func TestNormalizeQuestion(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"  Cara mengajukan cuti?  ", "cara mengajukan cuti"},
		{"Cara  mengajukan   cuti??", "cara mengajukan cuti"},
		{"!!!berapa gaji???", "berapa gaji"},
		{"\n\t berapa gaji tahunan \n", "berapa gaji tahunan"},
		{"Apa itu 12 hari cuti?", "apa itu 12 hari cuti"},
		{"???", ""},
		{"   ", ""},
	}
	for _, testCase := range cases {
		if got := NormalizeQuestion(testCase.in); got != testCase.want {
			t.Errorf("NormalizeQuestion(%q) = %q, ingin %q", testCase.in, got, testCase.want)
		}
	}
	// Pertanyaan yang sama dengan variasi ketikan harus identik.
	if NormalizeQuestion("Cara mengajukan cuti?") != NormalizeQuestion("cara  MENGajukan cuti") {
		t.Error("variasi kapital/spasi/tanda baca harus menghasilkan normalisasi yang sama")
	}
}

// docs/my_concern_answer.md Langkah 3 (IsSelfContained): pertanyaan yang
// menyebut subjeknya sendiri berdiri sendiri; rujukan konteks ("itu",
// "tersebut", "lanjutkan", "kalau begitu") dan pesan terlalu pendek
// tidak — jawabannya tergantung percakapan dan tidak boleh berkunci
// lintas-percakapan.
func TestIsSelfContained(t *testing.T) {
	selfContained := []string{
		"berapa jatah cuti tahunan karyawan",
		"bagaimana cara mengajukan izin sakit",
		"apa syarat pengajuan lembur kerja",
		"tolong jelaskan proses klaim kesehatan",
	}
	for _, question := range selfContained {
		if !IsSelfContained(question) {
			t.Errorf("IsSelfContained(%q) = false, ingin true", question)
		}
	}
	dependent := []string{
		"kalau yang itu bagaimana",
		"bagaimana dengan dokumen tersebut",
		"lanjutkan penjelasannya",
		"kalau begitu berapa",
		"berapa?",
		"iya",
		"hal ini mengatur apa",
		"soalnya gimana",
	}
	for _, question := range dependent {
		if IsSelfContained(question) {
			t.Errorf("IsSelfContained(%q) = true, ingin false", question)
		}
	}
}
