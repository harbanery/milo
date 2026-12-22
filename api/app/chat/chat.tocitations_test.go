package chat

import (
	"encoding/json"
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

// DROID.md fix-list !IMPORTANT ("takeout halaman (page_number), bab, pasal,
// ayat beserta huruf di response & karena sudah menggabungkan jadi satu
// (namanya location)"): the citation wire JSON must expose ONLY the combined
// location — page_number, bab, and pasal never leave the API even though
// they live on in the Go struct (cache meta + DB freeze).
func TestCitationWireJSONHidesStructuredLocation(t *testing.T) {
	payload, err := json.Marshal(CitationData{
		SourceType: "document",
		Title:      "Panduan Cuti",
		Snippet:    "…",
		PageNumber: 12,
		Bab:        "BAB IV",
		Pasal:      "Pasal 8",
		Location:   "Hal. 12 BAB IV Pasal 8",
	})
	if err != nil {
		t.Fatalf("Marshal() error: %v", err)
	}

	var wire map[string]any
	if err := json.Unmarshal(payload, &wire); err != nil {
		t.Fatalf("Unmarshal() error: %v", err)
	}
	for _, hidden := range []string{"page_number", "bab", "pasal"} {
		if _, present := wire[hidden]; present {
			t.Errorf("wire citation must not carry %q (merged into location), got %s", hidden, payload)
		}
	}
	if wire["location"] != "Hal. 12 BAB IV Pasal 8" {
		t.Errorf("location = %v, want the combined one-line position", wire["location"])
	}
}

// The same hiding must hold for the full chat response envelope (the
// Citations array rides inside ChatResponse) — the client must never see
// the structured trio there either.
func TestChatResponseCitationsHideStructuredLocation(t *testing.T) {
	payload, err := json.Marshal(ChatResponse{
		Answer:  "ok [1]",
		Bubbles: []Bubble{{Type: BubbleText, Text: "ok [1]"}},
		Citations: []CitationData{{
			SourceType: "document",
			Title:      "Panduan Cuti",
			Snippet:    "…",
			PageNumber: 3,
			Bab:        "BAB II",
			Pasal:      "Pasal 4 ayat (1)",
			Location:   "Hal. 3 BAB II Pasal 4 ayat (1)",
		}},
	})
	if err != nil {
		t.Fatalf("Marshal() error: %v", err)
	}
	if string(payload) == "" || !json.Valid(payload) {
		t.Fatalf("ChatResponse JSON invalid: %s", payload)
	}
	var wire struct {
		Citations []map[string]any `json:"citations"`
	}
	if err := json.Unmarshal(payload, &wire); err != nil {
		t.Fatalf("Unmarshal() error: %v", err)
	}
	if len(wire.Citations) != 1 {
		t.Fatalf("citations = %d, want 1", len(wire.Citations))
	}
	for _, hidden := range []string{"page_number", "bab", "pasal"} {
		if _, present := wire.Citations[0][hidden]; present {
			t.Errorf("response citation must not carry %q, got %v", hidden, wire.Citations[0][hidden])
		}
	}
	if wire.Citations[0]["location"] != "Hal. 3 BAB II Pasal 4 ayat (1)" {
		t.Errorf("location = %v, want the combined position", wire.Citations[0]["location"])
	}
}

// DROID.md fix-list !IMPORTANT: the trio hidden from the wire JSON must
// still SURVIVE the Redis answer-cache round-trip — writeAnswerCacheRow
// mirrors it into citation_meta and readAnswerCacheRow folds it back, so
// the cache-hit freeze into message_citations keeps the structured
// columns (and a stale entry without location gets it rebuilt).
func TestCitationMetaSurvivesCacheRoundTrip(t *testing.T) {
	original := []CitationData{{
		SourceType: "document",
		SourceID:   "401",
		Title:      "Panduan Lembur",
		Snippet:    "…",
		PageNumber: 7,
		Bab:        "BAB V",
		Pasal:      "Pasal 17 ayat (2) huruf a",
		Location:   "Hal. 7 BAB V Pasal 17 ayat (2) huruf a",
	}}

	encoded, err := json.Marshal(cachedAnswer{Citations: original, CitationMeta: citationMetaOf(original)})
	if err != nil {
		t.Fatalf("Marshal() error: %v", err)
	}

	var restored cachedAnswer
	if err := json.Unmarshal(encoded, &restored); err != nil {
		t.Fatalf("Unmarshal() error: %v", err)
	}
	if restored.Citations[0].PageNumber != 0 || restored.Citations[0].Bab != "" || restored.Citations[0].Pasal != "" {
		t.Fatalf("hidden trio must start empty after unmarshal (meta carries it), got %+v", restored.Citations[0])
	}

	applyCitationMeta(&restored)
	if restored.Citations[0].PageNumber != 7 || restored.Citations[0].Bab != "BAB V" || restored.Citations[0].Pasal != "Pasal 17 ayat (2) huruf a" {
		t.Errorf("applyCitationMeta() trio = %+v, want the mirrored 7/BAB V/Pasal 17", restored.Citations[0])
	}
	if restored.Citations[0].Location != "Hal. 7 BAB V Pasal 17 ayat (2) huruf a" {
		t.Errorf("location = %q, want the preserved value", restored.Citations[0].Location)
	}
}

// An entry cached before the location key existed still renders the
// combined position after applyCitationMeta rebuilds it from the meta
// trio.
func TestCitationMetaRebuildsMissingLocation(t *testing.T) {
	restored := cachedAnswer{
		Citations:    []CitationData{{SourceType: "document", Title: "Panduan Cuti", Snippet: "…"}},
		CitationMeta: []citationMeta{{PageNumber: 12, Bab: "BAB IV", Pasal: "Pasal 8"}},
	}

	applyCitationMeta(&restored)

	if restored.Citations[0].Location != "Hal. 12 BAB IV Pasal 8" {
		t.Errorf("location = %q, want rebuilt %q", restored.Citations[0].Location, "Hal. 12 BAB IV Pasal 8")
	}
}
