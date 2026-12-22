package chat

import (
	"testing"
)

// DROID.md fix-list ("golden set & rerank bisa disediakan tanpa perlu
// env"): the LLM-1 reranker is ON by default — no environment variable
// needed; RAG_RERANK_ENABLED=false|0 is the explicit opt-out for cost
// control.
func TestRerankEnabledDefaultOn(t *testing.T) {
	t.Setenv("RAG_RERANK_ENABLED", "")
	if !rerankEnabled() {
		t.Fatal("rerank must be enabled by default (tanpa env)")
	}
	t.Setenv("RAG_RERANK_ENABLED", "false")
	if rerankEnabled() {
		t.Fatal("RAG_RERANK_ENABLED=false must disable the reranker")
	}
	t.Setenv("RAG_RERANK_ENABLED", "0")
	if rerankEnabled() {
		t.Fatal("RAG_RERANK_ENABLED=0 must disable the reranker")
	}
	t.Setenv("RAG_RERANK_ENABLED", "true")
	if !rerankEnabled() {
		t.Fatal("RAG_RERANK_ENABLED=true must keep the reranker on")
	}
}
