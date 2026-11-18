package helper

import (
	"strings"
	"testing"
)

// DROID.md fix-list ("contentnya bukan hanya teks tapi juga image yang
// berisikan teks"): the mixed-PDF merge must keep the local text pages and
// slot the vision pages back in at their original positions.
func TestSplitPDFPages(t *testing.T) {
	text := "[page 1]\nCuti tahunan 12 hari.\n\n[page 2]\nBab II peraturan.\n\n[page 3]\nTabel gaji."
	pages := SplitPDFPages(text)

	if len(pages) != 3 {
		t.Fatalf("expected 3 pages, got %d (%v)", len(pages), pages)
	}
	if pages[1] != "Cuti tahunan 12 hari." || pages[2] != "Bab II peraturan." || pages[3] != "Tabel gaji." {
		t.Fatalf("unexpected split: %v", pages)
	}

	if got := SplitPDFPages("tanpa marker sama sekali"); len(got) != 0 {
		t.Fatalf("marker-less text must return an empty map, got %v", got)
	}
	if got := SplitPDFPages("   "); len(got) != 0 {
		t.Fatalf("blank text must return an empty map, got %v", got)
	}
}

func TestMergePDFPageTextsMixedPdf(t *testing.T) {
	local := "[page 1]\nCuti tahunan 12 hari.\n\n[page 3]\nTabel gaji."
	vision := "[page 2]\nHasil scan halaman dua: upacara pahlawan."

	merged := MergePDFPageTexts(local, vision, []int{2})

	// Page order must stay 1, 2, 3 with the vision text in the middle.
	want := "[page 1]\nCuti tahunan 12 hari.\n\n[page 2]\nHasil scan halaman dua: upacara pahlawan.\n\n[page 3]\nTabel gaji."
	if merged != want {
		t.Fatalf("merged mismatch:\n got: %q\nwant: %q", merged, want)
	}
}

func TestMergePDFPageTextsVisionWithoutMarkers(t *testing.T) {
	// A single requested page and a model reply without the [page N] marker:
	// the whole reply is assigned to that page.
	local := "[page 1]\nTeks lokal."
	vision := "Hasil scan tanpa marker."

	merged := MergePDFPageTexts(local, vision, []int{2})
	if !strings.Contains(merged, "Hasil scan tanpa marker.") || !strings.Contains(merged, "[page 2]") {
		t.Fatalf("single-page marker-less vision text must be assigned to page 2, got %q", merged)
	}
	if !strings.Contains(merged, "Teks lokal.") {
		t.Fatalf("local page must survive the merge, got %q", merged)
	}
}

func TestMergePDFPageTextsKeepsOrdering(t *testing.T) {
	local := "[page 3]\nhalaman tiga lokal."
	vision := "[page 1]\nsatu.\n\n[page 2]\ndua."

	merged := MergePDFPageTexts(local, vision, []int{1, 2})
	if !strings.HasPrefix(merged, "[page 1]") || !strings.Contains(merged, "[page 2]\ndua.") || !strings.HasSuffix(merged, "halaman tiga lokal.") {
		t.Fatalf("pages must be re-ordered 1,2,3, got %q", merged)
	}
}
