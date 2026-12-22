package helper

import (
	"bytes"
	"errors"
	"fmt"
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

// buildTestPDF assembles a minimal one-page PDF with a CORRECT xref table
// (offsets are computed while writing, the way real PDF writers emit them)
// so the ledongthuc reader accepts it as-is.
func buildTestPDF(text string) []byte {
	var buf bytes.Buffer
	offsets := make([]int, 6) // object number -> byte offset
	addObject := func(num int, body string) {
		offsets[num] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n%s\nendobj\n", num, body)
	}

	buf.WriteString("%PDF-1.4\n")
	addObject(1, "<< /Type /Catalog /Pages 2 0 R >>")
	addObject(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	addObject(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")
	stream := fmt.Sprintf("BT /F1 12 Tf 72 720 Td (%s) Tj ET", text)
	addObject(4, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	addObject(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")

	xrefOffset := buf.Len()
	buf.WriteString("xref\n0 6\n")
	buf.WriteString("0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&buf, "%010d 00000 n \n", offsets[i])
	}
	buf.WriteString("trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n")
	fmt.Fprintf(&buf, "%d\n", xrefOffset)
	buf.WriteString("%%EOF")
	return buf.Bytes()
}

func TestParsePDFJunkBytes(t *testing.T) {
	junk := bytes.Repeat([]byte("ini bukan pdf, hanya berkas sampah. "), 4)
	if _, err := ParsePDF(junk); !errors.Is(err, ErrPDFNotFile) {
		t.Fatalf("junk bytes must fail with ErrPDFNotFile, got %v", err)
	}
}

func TestParsePDFMissingEOF(t *testing.T) {
	pdf := buildTestPDF("Halaman satu.")
	cut := bytes.TrimSuffix(pdf, []byte("%%EOF")) // truncated before %%EOF
	if _, err := ParsePDF(cut); !errors.Is(err, ErrPDFMalformed) {
		t.Fatalf("PDF without %%EOF must fail with ErrPDFMalformed, got %v", err)
	}
}

func TestParsePDFValidMinimal(t *testing.T) {
	res, err := ParsePDF(buildTestPDF("Cuti tahunan 12 hari kerja."))
	if err != nil {
		t.Fatalf("valid minimal PDF must parse, got %v", err)
	}
	if res.TotalPages != 1 {
		t.Fatalf("expected 1 page, got %d", res.TotalPages)
	}
	if !strings.Contains(res.Text, "Cuti tahunan 12 hari kerja.") {
		t.Fatalf("extracted text must contain the page text, got %q", res.Text)
	}
	if len(res.EmptyPages) != 0 {
		t.Fatalf("no empty pages expected, got %v", res.EmptyPages)
	}
}

func TestParsePDFWithRecoveryTrimsTrailingGarbage(t *testing.T) {
	pdf := buildTestPDF("Cuti tahunan 12 hari kerja.")
	broken := append(append([]byte{}, pdf...), []byte("\n0f 0f footer proxy 0xdeadbeef")...)

	// ledongthuc requires the file to END with %%EOF, so appended garbage
	// fails ParsePDF (wrapped ErrPDFMalformed)...
	if _, err := ParsePDF(broken); !errors.Is(err, ErrPDFMalformed) {
		t.Fatalf("trailing garbage must fail ParsePDF with ErrPDFMalformed, got %v", err)
	}

	// ...and recovery must salvage the %%EOF-trimmed candidate.
	res, repaired, err := ParsePDFWithRecovery(broken)
	if err != nil {
		t.Fatalf("recovery must salvage the trimmed candidate, got %v", err)
	}
	if !repaired {
		t.Fatal("recovery must report repaired=true for the trimmed candidate")
	}
	if !strings.Contains(res.Text, "Cuti tahunan 12 hari kerja.") {
		t.Fatalf("recovered text mismatch: %q", res.Text)
	}
}

func TestParsePDFWithRecoveryRepointsStartxref(t *testing.T) {
	pdf := buildTestPDF("Upacara hari Senin pagi.")

	// Corrupt the startxref offset: the xref lookup then fails inside
	// ledongthuc (a wrapped ErrPDFMalformed), but validatePDFEnvelope still
	// passes because header and %%EOF are intact.
	broken := append([]byte{}, pdf...)
	idx := bytes.LastIndex(broken, []byte("startxref\n")) + len("startxref\n")
	end := idx
	for end < len(broken) && broken[end] >= '0' && broken[end] <= '9' {
		end++
	}
	broken = append(broken[:idx], append([]byte("999999"), broken[end:]...)...)

	if _, err := ParsePDF(broken); !errors.Is(err, ErrPDFMalformed) {
		t.Fatalf("corrupt startxref must fail ParsePDF with ErrPDFMalformed, got %v", err)
	}

	// repointStartXRefCandidates patches startxref to every "xref" position —
	// including the true one, which is exactly the original offset digits.
	res, repaired, err := ParsePDFWithRecovery(broken)
	if err != nil {
		t.Fatalf("recovery must repoint startxref and parse, got %v", err)
	}
	if !repaired {
		t.Fatal("recovery must report repaired=true for the repointed candidate")
	}
	if !strings.Contains(res.Text, "Upacara hari Senin pagi.") {
		t.Fatalf("recovered text mismatch: %q", res.Text)
	}
}

func TestParsePDFWithRecoveryKeepsErrPDFNotFile(t *testing.T) {
	// Non-PDF junk is NOT recoverable: the original error must pass through.
	junk := bytes.Repeat([]byte("sampah bytes, bukan pdf. "), 6)
	_, repaired, err := ParsePDFWithRecovery(junk)
	if !errors.Is(err, ErrPDFNotFile) {
		t.Fatalf("junk must keep ErrPDFNotFile, got %v", err)
	}
	if repaired {
		t.Fatal("junk must never be reported as repaired")
	}
}
