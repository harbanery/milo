package helper

import (
	"archive/zip"
	"bytes"
	"strconv"
	"strings"
	"testing"
)

// buildPPTX zips slide parts into a minimal PPTX container for the parser
// tests (a real PPTX carries more parts, but ParsePPTX only reads
// ppt/slides/slideN.xml).
func buildPPTX(t *testing.T, slides map[int]string) []byte {
	t.Helper()
	buffer := new(bytes.Buffer)
	writer := zip.NewWriter(buffer)
	for number, body := range slides {
		entry, err := writer.Create("ppt/slides/slide" + strconv.Itoa(number) + ".xml")
		if err != nil {
			t.Fatalf("create slide %d: %v", number, err)
		}
		if _, err := entry.Write([]byte(body)); err != nil {
			t.Fatalf("write slide %d: %v", number, err)
		}
	}
	// A non-slide part must be ignored.
	if _, err := writer.Create("[Content_Types].xml"); err != nil {
		t.Fatalf("create content types: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buffer.Bytes()
}

const slideXMLHeader = `<?xml version="1.0"?><p:sld xmlns:a="a"><p:txBody>`

// DROID.md fix-list terbaru ("upload dokumen melalui pptx"): ParsePPTX
// extracts <a:t> runs per slide, emits "[page N]" markers in SLIDE-number
// order (2 before 10), skips empty slides without shifting numbers, and
// feeds the meta-aware chunker the slide number as page_number.
func TestParsePPTX(t *testing.T) {
	t.Run("slides in numeric order with page markers", func(t *testing.T) {
		data := buildPPTX(t, map[int]string{
			1:  slideXMLHeader + `<a:p><a:r><a:t>Cuti tahunan 12 hari</a:t></a:r></a:p><a:p><a:r><a:t>Setelah 12 bulan</a:t></a:r></a:p></p:txBody></p:sld>`,
			2:  slideXMLHeader + `<a:p><a:r><a:t>Lembur maksimal</a:t></a:r><a:br/><a:r><a:t>18 jam per pekan</a:t></a:r></a:p></p:txBody></p:sld>`,
			10: slideXMLHeader + `<a:p><a:r><a:t>Slide kesepuluh</a:t></a:r></a:p></p:txBody></p:sld>`,
		})
		text, err := ParsePPTX(data)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for _, want := range []string{"[page 1]", "[page 2]", "[page 10]", "Cuti tahunan 12 hari", "18 jam per pekan", "Slide kesepuluh"} {
			if !strings.Contains(text, want) {
				t.Fatalf("parsed text must contain %q, got %q", want, text)
			}
		}
		if strings.Index(text, "[page 1]") > strings.Index(text, "[page 2]") ||
			strings.Index(text, "[page 2]") > strings.Index(text, "[page 10]") {
			t.Fatalf("slides must be ordered by number, got %q", text)
		}
		// <a:br/> becomes a line break inside the slide body.
		if !strings.Contains(text, "Lembur maksimal\n18 jam per pekan") {
			t.Fatalf("line break token must split runs, got %q", text)
		}
	})

	t.Run("empty slides are skipped without shifting numbers", func(t *testing.T) {
		data := buildPPTX(t, map[int]string{
			1: slideXMLHeader + `<a:p><a:r><a:t>Slide satu</a:t></a:r></a:p></p:txBody></p:sld>`,
			2: slideXMLHeader + `<a:p><a:r><a:t>   </a:t></a:r></a:p></p:txBody></p:sld>`,
			3: slideXMLHeader + `<a:p><a:r><a:t>Slide tiga</a:t></a:r></a:p></p:txBody></p:sld>`,
		})
		text, err := ParsePPTX(data)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if strings.Contains(text, "[page 2]") {
			t.Fatalf("empty slide 2 must be skipped, got %q", text)
		}
		if !strings.Contains(text, "[page 3]") {
			t.Fatalf("slide numbering must not shift, got %q", text)
		}
	})

	t.Run("chunker records the slide number as page", func(t *testing.T) {
		data := buildPPTX(t, map[int]string{
			1: slideXMLHeader + `<a:p><a:r><a:t>` + strings.Repeat("Ketentuan cuti pegawai tahunan. ", 40) + `</a:t></a:r></a:p></p:txBody></p:sld>`,
			2: slideXMLHeader + `<a:p><a:r><a:t>` + strings.Repeat("Ketentuan lembur dan waktu kerja. ", 40) + `</a:t></a:r></a:p></p:txBody></p:sld>`,
		})
		text, err := ParsePPTX(data)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		chunks := ChunkTextWithMeta(text)
		if len(chunks) == 0 {
			t.Fatal("chunker produced no chunks")
		}
		pages := map[int]bool{}
		for _, chunk := range chunks {
			if chunk.PageNumber != 0 {
				pages[chunk.PageNumber] = true
			}
			if strings.Contains(chunk.Content, "[page ") {
				t.Fatalf("marker must be consumed by the chunker, got %q", chunk.Content)
			}
		}
		if !pages[1] || !pages[2] {
			t.Fatalf("chunks must carry slide numbers 1 and 2, got %v", pages)
		}
	})

	t.Run("missing slides and empty text fail loudly", func(t *testing.T) {
		if _, err := ParsePPTX([]byte("not a zip")); err == nil {
			t.Fatal("invalid zip must be an error")
		}
		if _, err := ParsePPTX(buildPPTX(t, nil)); err == nil {
			t.Fatal("pptx without slides must be an error")
		}
		if _, err := ParsePPTX(buildPPTX(t, map[int]string{
			1: slideXMLHeader + `<a:p><a:r><a:t></a:t></a:r></a:p></p:txBody></p:sld>`,
		})); err == nil {
			t.Fatal("pptx with no extractable text must be an error")
		}
	})
}
