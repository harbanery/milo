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

// BumpKBVersion increments kb_version after new knowledge becomes active and
// drops every cached answer, so the next question is answered from the fresh
// knowledge base (cache lama digugurkan, DROID.md §2B).
func BumpKBVersion(ctx context.Context, rdb *redis.Client) (int64, error) {
	version, err := rdb.Incr(ctx, KBVersionKey).Result()
	if err != nil {
		return version, err
	}
	_ = deleteByPrefix(ctx, rdb, AnswerCachePrefix)
	return version, nil
}

// deleteByPrefix removes every Redis key matching prefix* via SCAN (safe for
// production, never KEYS).
func deleteByPrefix(ctx context.Context, rdb *redis.Client, prefix string) error {
	var cursor uint64
	for {
		keys, next, err := rdb.Scan(ctx, cursor, prefix+"*", 500).Result()
		if err != nil {
			return err
		}
		if len(keys) > 0 {
			if err := rdb.Del(ctx, keys...).Err(); err != nil {
				return err
			}
		}
		cursor = next
		if cursor == 0 {
			return nil
		}
	}
}
