package helper

import (
	"context"
	"fmt"

	"github.com/redis/go-redis/v9"
)

// Knowledge-base versioning (DROID.md §2A/§2B): the answer cache key combines
// the question hash with kb_version, and a successful document ingest bumps
// the version so stale cached answers are dropped immediately.
const (
	// KBVersionKey holds the current knowledge-base version in Redis.
	KBVersionKey = "chatbot:kb:version"
	// EmbeddingSignatureKey records the "<model>:<dimension>" signature of
	// the embedding configuration the stored vectors were built with, so a
	// worker boot can detect a model/dimension change and warn that the
	// knowledge base must be reindexed.
	EmbeddingSignatureKey = "chatbot:embedding:signature"
	// AnswerCachePrefix prefixes every cached chat answer key
	// (chatbot:ans:v<kb_version>:<sha256 pertanyaan>).
	AnswerCachePrefix = "chatbot:ans:"
	// IngestProcessingKey is the reliable-queue processing list: the ingest
	// worker moves a job here atomically (BRPOPLPUSH) before processing it
	// and removes it again (LREM) once done, so a crash mid-job leaves a
	// recoverable entry for the stale-job reaper instead of losing the
	// payload the way a destructive BRPOP would.
	IngestProcessingKey = "chatbot:worker:ingest:processing"
	// IngestLockKeyPrefix prefixes the per-job deduplication lock
	// (chatbot:ingest:lock:<action>:<target>) that keeps the queue loop and
	// the pending sweep (or another milo-api instance sharing Redis) from
	// processing the same job at the same time.
	IngestLockKeyPrefix = "chatbot:ingest:lock:"
)

// GetKBVersion returns the current knowledge-base version ("1" when Redis has
// no value yet). Errors fall back to "1" so chat still works during a Redis
// hiccup; only cache freshness is affected.
func GetKBVersion(ctx context.Context, rdb *redis.Client) string {
	version, err := rdb.Get(ctx, KBVersionKey).Result()
	if err != nil || version == "" {
		return "1"
	}
	return version
}

// BumpKBVersion increments kb_version after new knowledge becomes active
// (DROID.md §2B: cache lama digugurkan). docs/my_concern_answer.md
// Langkah 5: the bump is O(1) INCR only — every cache key already embeds
// the version (chatbot:ans:v<kb>:...), so the old entries become
// unreachable the moment the counter moves; no SCAN+DEL sweep is needed
// and the per-ingest-job cost stops growing with the number of cached
// answers. The old entries expire on their own TTL.
func BumpKBVersion(ctx context.Context, rdb *redis.Client) (int64, error) {
	return rdb.Incr(ctx, KBVersionKey).Result()
}

// EnsureEmbeddingSignature pins the embedding configuration signature in
// Redis and reports whether it CHANGED since the last run (an absent
// signature counts as changed on the first boot). A change means every
// stored vector was built with a different model/dimension than the one now
// configured — the caller warns that documents must be reindexed and FAQs
// re-embedded, and kb_version is bumped so cached answers cannot outlive
// the mismatched vectors. Signature bookkeeping must never block the worker:
// errors are returned, not fatal.
func EnsureEmbeddingSignature(ctx context.Context, rdb *redis.Client, model string, dimension int32) (bool, error) {
	if rdb == nil {
		return false, nil
	}
	signature := fmt.Sprintf("%s:%d", model, dimension)
	current, err := rdb.Get(ctx, EmbeddingSignatureKey).Result()
	if err == nil && current == signature {
		return false, nil
	}
	if err := rdb.Set(ctx, EmbeddingSignatureKey, signature, 0).Err(); err != nil {
		return false, err
	}
	if _, err := BumpKBVersion(ctx, rdb); err != nil {
		return true, err
	}
	return true, nil
}
