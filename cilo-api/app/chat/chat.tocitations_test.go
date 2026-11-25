package chat

import (
	"strconv"
	"testing"

	"github.com/sirupsen/logrus"
)

// DROID.md fix-list ("position ... juga tolong diperbaiki"): the citation
// position is the display number of the citation — a CONTIGUOUS 1..N
// counter. Legacy rows used the slice index, so skipping a non-persisted
// item (a contact citation) left gaps and the chips no longer matched the
// [n] markers inside the answer text.
func TestToCitationsPositionIsContiguous(t *testing.T) {
	useCase := &chatUseCase{Log: logrus.New()}

	answer := cachedAnswer{
		Citations: []CitationData{
			{SourceType: "document", SourceID: "101", Title: "Panduan Cuti", Snippet: "a"},
			{SourceType: "contact", Title: "Kontak SDM", Snippet: "b"}, // not persisted
			{SourceType: "document", SourceID: "102", Title: "Panduan Gaji", Snippet: "c"},
		},
	}

	rows := useCase.toCitations(1, answer, "test-session", "TEST")

	if len(rows) != 2 {
		t.Fatalf("toCitations() persisted %d rows, want 2 (contact skipped)", len(rows))
	}
	if rows[0].Position != 1 || rows[1].Position != 2 {
		t.Fatalf("positions = %d, %d; want contiguous 1, 2", rows[0].Position, rows[1].Position)
	}
	if rows[0].ChunkID == nil || rows[1].ChunkID == nil {
		t.Fatalf("document citations must keep their chunk id, got %+v", rows)
	}
}

// DROID.md fix-list: the citation carries page/bab/pasal plus the fixed
// snippet (word-boundary cut) — the metadata is frozen per row.
func TestToCitationsFreezesLocationAndSnippet(t *testing.T) {
	useCase := &chatUseCase{Log: logrus.New()}

	answer := cachedAnswer{
		Citations: []CitationData{{
			SourceType:      "document",
			SourceID:        "201",
			DocumentTitle:   "Panduan Pesangon",
			DocumentVersion: "v1.2",
			PageNumber:      12,
			Bab:             "BAB IV",
			Pasal:           "Pasal 8",
			Title:           "Panduan Pesangon",
			Snippet:         "Besaran pesangon delapan bulan upah…",
		}},
	}

	rows := useCase.toCitations(2, answer, "test-session", "TEST")
	if len(rows) != 1 {
		t.Fatalf("toCitations() = %d rows, want 1", len(rows))
	}
	row := rows[0]
	if row.PageNumber != 12 || row.Bab != "BAB IV" || row.Pasal != "Pasal 8" {
		t.Errorf("location = page %d bab %q pasal %q; want 12, BAB IV, Pasal 8",
			row.PageNumber, row.Bab, row.Pasal)
	}
	if row.Snippet != "Besaran pesangon delapan bulan upah…" {
		t.Errorf("Snippet = %q, want the frozen snippet", row.Snippet)
	}
	if row.DocumentVersion != "v1.2" {
		t.Errorf("DocumentVersion = %q, want v1.2", row.DocumentVersion)
	}
}

// A FAQ citation freezes its question in document_title and keys on faq_id
// instead of chunk_id.
func TestToCitationsFaqRow(t *testing.T) {
	useCase := &chatUseCase{Log: logrus.New()}
	faqID := int64(301)

	rows := useCase.toCitations(3, cachedAnswer{
		Citations: []CitationData{{
			SourceType: "faq",
			SourceID:   strconv.FormatInt(faqID, 10),
			Title:      "Bagaimana prosedur klaim kesehatan?",
			Snippet:    "Serahkan kuitansi ke HR.",
		}},
	}, "test-session", "TEST")

	if len(rows) != 1 {
		t.Fatalf("toCitations() = %d rows, want 1", len(rows))
	}
	if rows[0].FaqID == nil || *rows[0].FaqID != faqID {
		t.Errorf("FaqID = %v, want %d", rows[0].FaqID, faqID)
	}
	if rows[0].ChunkID != nil {
		t.Errorf("ChunkID = %v, want nil for a FAQ citation", rows[0].ChunkID)
	}
	if rows[0].DocumentTitle != "Bagaimana prosedur klaim kesehatan?" {
		t.Errorf("DocumentTitle = %q, want the frozen FAQ question", rows[0].DocumentTitle)
	}
	if rows[0].Position != 1 {
		t.Errorf("Position = %d, want 1", rows[0].Position)
	}
}
