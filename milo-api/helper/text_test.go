package helper

import (
	"strings"
	"testing"
)

// DemoteRepeatedNarrative (DROID.md: "tolong sesuaikan milo-api ... dengan
// yang terbaru"): the chat prompt makes every fact open with
// "Menurut <dokumen>, ..." — only the FIRST mention keeps the full citation.
func TestDemoteRepeatedNarrative(t *testing.T) {
	in := "Menurut SOP Cuti Karyawan 2026, karyawan tetap mendapat 12 hari cuti.\n" +
		"Menurut SOP Cuti Karyawan 2026, pengajuan diajukan paling lambat H-3."
	want := "Menurut SOP Cuti Karyawan 2026, karyawan tetap mendapat 12 hari cuti.\n" +
		"Pengajuan diajukan paling lambat H-3."
	if got := DemoteRepeatedNarrative(in); got != want {
		t.Fatalf("DemoteRepeatedNarrative mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestDemoteRepeatedNarrativeKeepsBulletPrefix(t *testing.T) {
	in := "- Menurut Perdir 018, cuti tahunan 12 hari.\n- Menurut Perdir 018, pengajuan H-3."
	want := "- Menurut Perdir 018, cuti tahunan 12 hari.\n- Pengajuan H-3."
	if got := DemoteRepeatedNarrative(in); got != want {
		t.Fatalf("DemoteRepeatedNarrative mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestDemoteRepeatedNarrativeLocationLead(t *testing.T) {
	// The location variant "Menurut <judul> Hal. 5, ..." is recognized, so the
	// second line is demoted to its location clause + statement.
	in := "Menurut SOP Cuti Karyawan 2026 Hal. 5, cuti tahunan 12 hari.\n" +
		"Menurut SOP Cuti Karyawan 2026 Hal. 5, dibayar penuh."
	want := "Menurut SOP Cuti Karyawan 2026 Hal. 5, cuti tahunan 12 hari.\n" +
		"Hal. 5, dibayar penuh."
	if got := DemoteRepeatedNarrative(in); got != want {
		t.Fatalf("DemoteRepeatedNarrative mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestDemoteRepeatedNarrativeDropsEmptyStatement(t *testing.T) {
	// A repeated lead whose statement is empty carries no information and is
	// dropped entirely (the line count shrinks).
	in := "Menurut SOP Cuti 2026, halaman lima menjelaskan prosedur.\nMenurut SOP Cuti 2026,"
	want := "Menurut SOP Cuti 2026, halaman lima menjelaskan prosedur."
	if got := DemoteRepeatedNarrative(in); got != want {
		t.Fatalf("DemoteRepeatedNarrative mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestDemoteRepeatedNarrativeTitleKeyNormalization(t *testing.T) {
	// "SOP Cuti.pdf" and "SOP Cuti" normalize to the same repetition key, so
	// the file-typed mention is the citation and the bare one is demoted.
	in := "Menurut SOP Cuti.pdf, teks pertama.\nMenurut SOP Cuti, teks kedua."
	want := "Menurut SOP Cuti.pdf, teks pertama.\nTeks kedua."
	if got := DemoteRepeatedNarrative(in); got != want {
		t.Fatalf("DemoteRepeatedNarrative mismatch:\n got: %q\nwant: %q", got, want)
	}
}

func TestDemoteRepeatedNarrativeDifferentTitlesKept(t *testing.T) {
	// Different documents both keep their citations.
	in := "Menurut SOP Kepegawaian, aturan satu.\nMenurut Perdir 018, aturan dua."
	if got := DemoteRepeatedNarrative(in); got != in {
		t.Fatalf("distinct titles must stay untouched, got %q", got)
	}
}

func TestDemoteRepeatedNarrativeNoMenuruntUntouched(t *testing.T) {
	for _, in := range []string{
		"",
		"Jawaban tanpa narasi sumber.",
		"baris pertama\nbaris kedua tanpa sitasi",
	} {
		if got := DemoteRepeatedNarrative(in); got != in {
			t.Fatalf("text without a menurut lead must be returned untouched:\n got: %q\nwant: %q", got, in)
		}
	}
}

func TestNarrativeTitleKey(t *testing.T) {
	cases := []struct{ in, want string }{
		{"  SOP Cuti Karyawan 2026  ", "sop cuti karyawan 2026"},
		{"**SOP Cuti.pdf**", "sop cuti"},
		{"SOP Cuti.PDF", "sop cuti"},
	}
	for _, tc := range cases {
		if got := narrativeTitleKey(tc.in); got != tc.want {
			t.Errorf("narrativeTitleKey(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseNarrativeLead(t *testing.T) {
	// Plain citation lead.
	prefix, title, rest, ok := parseNarrativeLead("Menurut SOP Cuti 2026, pengajuan H-3.")
	if !ok || prefix != "" || title != "SOP Cuti 2026" || rest != "pengajuan H-3." {
		t.Fatalf("parseNarrativeLead = (%q, %q, %q, %v)", prefix, title, rest, ok)
	}

	// Bullet-prefixed lead keeps its prefix.
	prefix, title, rest, ok = parseNarrativeLead("- Menurut Perdir 018, pengajuan H-3.")
	if !ok || prefix != "-" || title != "Perdir 018" || rest != "pengajuan H-3." {
		t.Fatalf("parseNarrativeLead = (%q, %q, %q, %v)", prefix, title, rest, ok)
	}

	// Location lead splits at "Hal. 5" instead of the comma.
	_, title, rest, ok = parseNarrativeLead("Menurut SOP Cuti 2026 Hal. 5, dibayar penuh.")
	if !ok || title != "SOP Cuti 2026" || !strings.HasPrefix(rest, "Hal. 5") {
		t.Fatalf("parseNarrativeLead = (%q, %q, %q, %v)", "", title, rest, ok)
	}

	// No citation lead at all.
	if _, _, _, ok := parseNarrativeLead("Jawaban biasa tanpa sitasi."); ok {
		t.Fatal("parseNarrativeLead must reject non-citation lines")
	}
}

func TestCapitalizeLeadingSentence(t *testing.T) {
	if got := capitalizeLeadingSentence("pengajuan H-3."); got != "Pengajuan H-3." {
		t.Fatalf("capitalizeLeadingSentence = %q", got)
	}
	// Markdown emphasis is skipped, not clobbered.
	if got := capitalizeLeadingSentence("*pengajuan* H-3."); got != "*Pengajuan* H-3." {
		t.Fatalf("capitalizeLeadingSentence = %q", got)
	}
	// Already capitalized stays untouched.
	if got := capitalizeLeadingSentence("Hal. 5, dibayar."); got != "Hal. 5, dibayar." {
		t.Fatalf("capitalizeLeadingSentence = %q", got)
	}
}
