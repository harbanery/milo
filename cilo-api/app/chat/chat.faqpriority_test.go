package chat

import (
	"strings"
	"testing"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// DROID.md fix-list terbaru ("prioritas dari jawaban faq yang statusnya
// aktif, baru jawaban dari rag"): only an AKTIF FAQ wins the direct-answer
// slot — PERLU_TINJAUAN entries stay supporting context for the RAG path.
func TestBestActiveFaqPrefersHighestScoringActive(t *testing.T) {
	category := nextTestID()
	activeLow := FaqVectorResult{Faq: entity.Faq{ID: nextTestID(), Question: "q1", Status: entity.FaqActive, CategoryID: &category}, Score: 0.71}
	activeHigh := FaqVectorResult{Faq: entity.Faq{ID: nextTestID(), Question: "q2", Status: entity.FaqActive, CategoryID: &category}, Score: 0.93}
	reviewTop := FaqVectorResult{Faq: entity.Faq{ID: nextTestID(), Question: "q3", Status: entity.FaqNeedsReview, CategoryID: &category}, Score: 0.99}

	if got := bestActiveFaq([]FaqVectorResult{activeLow, reviewTop, activeHigh}); got == nil || got.ID != activeHigh.ID {
		t.Fatalf("bestActiveFaq = %+v; want the highest-scoring AKTIF FAQ (q2)", got)
	}
	if got := bestActiveFaq([]FaqVectorResult{reviewTop}); got != nil {
		t.Fatalf("PERLU_TINJAUAN must never qualify for the direct answer, got %+v", got)
	}
	if got := bestActiveFaq(nil); got != nil {
		t.Fatalf("no FAQs = no direct answer, got %+v", got)
	}
}

// faqDirectAnswer ships the stored admin-authored wording verbatim: no
// LLM-1 call (0 tokens), no citations, source=FAQ, the FAQ's category
// anchors the history title, and the FAQ id is carried for
// messages.faq_id.
func TestFaqDirectAnswerShipsStoredWording(t *testing.T) {
	category := nextTestID()
	faqID := nextTestID()
	faq := FaqVectorResult{Faq: entity.Faq{
		ID:         faqID,
		Question:   "Berapa cuti tahunan?",
		Answer:     "Paling sedikit 12 hari kerja.\n\nSetelah 12 bulan bekerja terus-menerus.",
		Status:     entity.FaqActive,
		CategoryID: &category,
	}, Score: 0.88}

	answer := faqDirectAnswer(faq)
	if answer.Answer != faq.Answer {
		t.Fatalf("answer text must be the stored FAQ wording verbatim, got %q", answer.Answer)
	}
	if !answer.Answered || answer.Source != entity.SourceFAQ {
		t.Fatalf("direct FAQ answer = answered %v source %s; want true/%s", answer.Answered, answer.Source, entity.SourceFAQ)
	}
	if answer.ConfidenceEmbedding != faq.Score {
		t.Fatalf("confidence_embedding = %v; want the FAQ similarity score %v", answer.ConfidenceEmbedding, faq.Score)
	}
	if answer.ConfidenceAnswer != 1 {
		t.Fatalf("confidence_answer = %v; want 1 (admin-authored verbatim, no generation)", answer.ConfidenceAnswer)
	}
	if want := averageConfidence(faq.Score, 1); answer.Confidence != want {
		t.Fatalf("confidence = %v; want the embedding/answer average %v (DROID.md fix-list terbaru)", answer.Confidence, want)
	}
	if len(answer.Citations) != 0 {
		t.Fatalf("AKTIF FAQ answer needs no citations, got %d", len(answer.Citations))
	}
	if len(answer.Bubbles) != 2 || !strings.Contains(answer.Bubbles[0].Text, "12 hari kerja") {
		t.Fatalf("each FAQ answer paragraph becomes its own bubble, got %+v", answer.Bubbles)
	}
	if answer.CategoryID == nil || *answer.CategoryID != category {
		t.Fatalf("category anchor = %v; want the FAQ's own category", answer.CategoryID)
	}
	if answer.FaqID == nil || *answer.FaqID != faqID {
		t.Fatalf("faq id = %v; want %d (messages.faq_id)", answer.FaqID, faqID)
	}
	if answer.TokensIn != 0 || answer.TokensOut != 0 {
		t.Fatalf("direct FAQ answer costs no LLM tokens, got in=%d out=%d", answer.TokensIn, answer.TokensOut)
	}
}
