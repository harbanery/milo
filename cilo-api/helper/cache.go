package helper

import (
	"context"

	"github.com/redis/go-redis/v9"
)

// Knowledge-base versioning (DROID.md §2A/§2B): the answer cache key combines
// the question hash with kb_version, and a successful document ingest bumps
// the version so stale cached answers are dropped immediately.
const (
	// KBVersionKey holds the current knowledge-base version in Redis.
	KBVersionKey = "chatbot:kb:version"
	// AnswerCachePrefix prefixes every cached chat answer key
	// (chatbot:ans:v<kb_version>:<sha256 pertanyaan>).
	AnswerCachePrefix = "chatbot:ans:"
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
