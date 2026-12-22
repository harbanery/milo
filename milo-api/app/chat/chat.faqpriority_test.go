package chat

import (
	"testing"

	"github.com/milo-chatbot/milo-api/entity"
)

// DROID.md fix-list terbaru ("prioritas dari jawaban rag yaitu faq
// statusnya aktif, baru jawaban dari sitasi dokumen (faq itu source RAG
// juga, !IMPORTANT)"): FAQ AKTIF tidak lagi mengambil alih giliran dengan
// jawaban tersimpan admin — ia kini memimpin konteks LLM-1 (prioritas).
// bestActiveFaq hanya menandai slot prioritas itu: finalizeAnswerCitations
// mengirim giliran yang ditopangnya tanpa sitasi dokumen, dan retrieval
// preview melaporkannya (faq_priority_context).
func TestBestActiveFaqPrefersHighestScoringActive(t *testing.T) {
	category := nextTestID()
	activeLow := FaqVectorResult{Faq: entity.Faq{ID: nextTestID(), Question: "q1", Status: entity.FaqActive, CategoryID: &category}, Score: 0.71}
	activeHigh := FaqVectorResult{Faq: entity.Faq{ID: nextTestID(), Question: "q2", Status: entity.FaqActive, CategoryID: &category}, Score: 0.93}
	reviewTop := FaqVectorResult{Faq: entity.Faq{ID: nextTestID(), Question: "q3", Status: entity.FaqNeedsReview, CategoryID: &category}, Score: 0.99}

	if got := bestActiveFaq([]FaqVectorResult{activeLow, reviewTop, activeHigh}); got == nil || got.ID != activeHigh.ID {
		t.Fatalf("bestActiveFaq = %+v; want the highest-scoring AKTIF FAQ (q2)", got)
	}
	if got := bestActiveFaq([]FaqVectorResult{reviewTop}); got != nil {
		t.Fatalf("PERLU_TINJAUAN must never qualify for the FAQ priority context, got %+v", got)
	}
	if got := bestActiveFaq(nil); got != nil {
		t.Fatalf("no FAQs = no FAQ priority context, got %+v", got)
	}
}
