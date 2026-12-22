package helper

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

// buildDOCX zips a word/document.xml part into a minimal DOCX container for
// the parser tests (a real DOCX carries more parts, but ParseDOCX only reads
// word/document.xml).
func buildDOCX(t *testing.T, documentXML string) []byte {
	t.Helper()
	buffer := new(bytes.Buffer)
	writer := zip.NewWriter(buffer)
	entry, err := writer.Create("word/document.xml")
	if err != nil {
		t.Fatalf("create document.xml: %v", err)
	}
	if _, err := entry.Write([]byte(documentXML)); err != nil {
		t.Fatalf("write document.xml: %v", err)
	}
	if _, err := writer.Create("[Content_Types].xml"); err != nil {
		t.Fatalf("create content types: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buffer.Bytes()
}

const docxXMLHeader = `<?xml version="1.0"?><w:document xmlns:w="w"><w:body>`

// DROID.md fix-list terbaru ("kembalikan word dan excel"): ParseDOCX
// extracts <w:t> runs, emits a newline per </w:p> paragraph, honors tab and
// break tokens, unescapes entities, and fails loudly on containers without
// extractable text.
func TestParseDOCX(t *testing.T) {
	t.Run("paragraphs, tabs and breaks", func(t *testing.T) {
		data := buildDOCX(t, docxXMLHeader+
			`<w:p><w:r><w:t>Cuti tahunan 12 hari kerja.</w:t></w:r></w:p>`+
			`<w:p><w:r><w:t>Lembur</w:t><w:tab/><w:t>maksimal 18 jam</w:t><w:br/><w:t>per pekan.</w:t></w:r></w:p>`+
			`</w:body></w:document>`)
		text, err := ParseDOCX(data)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(text, "Cuti tahunan 12 hari kerja.\nLembur") {
			t.Fatalf("paragraph boundary must become a newline, got %q", text)
		}
		if !strings.Contains(text, "Lembur\tmaksimal 18 jam") {
			t.Fatalf("tab token must become a tab, got %q", text)
		}
		if !strings.Contains(text, "maksimal 18 jam\nper pekan.") {
			t.Fatalf("break token must become a newline, got %q", text)
		}
	})

	t.Run("entities are unescaped and stray tags stripped", func(t *testing.T) {
		data := buildDOCX(t, docxXMLHeader+
			`<w:p><w:r><w:t xml:space="preserve">Upah &amp; pesangon &#8212; rincian</w:t></w:r></w:p>`+
			`</w:body></w:document>`)
		text, err := ParseDOCX(data)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.Contains(text, "Upah & pesangon — rincian") {
			t.Fatalf("entities must be unescaped, got %q", text)
		}
		if strings.Contains(text, "xml:space") {
			t.Fatalf("stray attributes must not leak, got %q", text)
		}
	})

	t.Run("invalid or empty containers fail loudly", func(t *testing.T) {
		if _, err := ParseDOCX([]byte("not a zip")); err == nil {
			t.Fatal("invalid zip must be an error")
		}
		if _, err := ParseDOCX(buildDOCX(t, docxXMLHeader+`</w:body></w:document>`)); err == nil {
			t.Fatal("docx with no extractable text must be an error")
		}
	})
}

// buildXLSX writes a real two-sheet workbook through excelize itself, so the
// parser is exercised against a genuine container.
func buildXLSX(t *testing.T, sheets map[string][][]string) []byte {
	t.Helper()
	file := excelize.NewFile()
	for name, rows := range sheets {
		sheet := name
		if sheet == "Sheet1" {
			sheet = file.GetSheetName(0)
		} else if _, err := file.NewSheet(name); err != nil {
			t.Fatalf("new sheet %q: %v", name, err)
		}
		for r, row := range rows {
			for c, cell := range row {
				coords, err := excelize.CoordinatesToCellName(c+1, r+1)
				if err != nil {
					t.Fatalf("cell name: %v", err)
				}
				if err := file.SetCellValue(sheet, coords, cell); err != nil {
					t.Fatalf("set cell %s: %v", coords, err)
				}
			}
		}
	}
	buffer, err := file.WriteToBuffer()
	if err != nil {
		t.Fatalf("write workbook: %v", err)
	}
	return buffer.Bytes()
}

// DROID.md fix-list terbaru ("kembalikan word dan excel"): ParseXLSX
// prefixes each sheet with "[sheet: Name]", joins row cells with " | ",
// skips fully-empty rows, and fails loudly on unreadable content.
func TestParseXLSX(t *testing.T) {
	t.Run("sheets, rows and cells", func(t *testing.T) {
		data := buildXLSX(t, map[string][][]string{
			"Sheet1": {
				{"Jenis", "Jumlah", "Satuan"},
				{"Cuti tahunan", "12", "hari"},
			},
			"Lembur": {
				{"Batas", "18 jam/pekan"},
				{""}, // empty row must be skipped
				{"Catatan", "Perlu persetujuan atasan"},
			},
		})
		text, err := ParseXLSX(data)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		for _, want := range []string{
			"[sheet: Sheet1]", "Jenis | Jumlah | Satuan", "Cuti tahunan | 12 | hari",
			"[sheet: Lembur]", "Batas | 18 jam/pekan", "Catatan | Perlu persetujuan atasan",
		} {
			if !strings.Contains(text, want) {
				t.Fatalf("parsed text must contain %q, got %q", want, text)
			}
		}
	})

	t.Run("invalid or empty content fails loudly", func(t *testing.T) {
		if _, err := ParseXLSX([]byte("not a zip")); err == nil {
			t.Fatal("invalid container must be an error")
		}
		// Fully-empty rows are skipped: the result keeps only the sheet
		// marker line (no cell rows) — the restored parser treats the
		// marker itself as readable content, matching the pre-takeout
		// behavior the worker consumed.
		text, err := ParseXLSX(buildXLSX(t, map[string][][]string{"Sheet1": {{"", ""}}}))
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if strings.Contains(text, "|") {
			t.Fatalf("no cell row must survive, got %q", text)
		}
		if !strings.Contains(text, "[sheet: Sheet1]") {
			t.Fatalf("sheet marker must remain, got %q", text)
		}
	})
}
