import Redis from "ioredis";

import { REDIS_URL } from "./env";

// Singleton ioredis client. It shares the Redis instance cilo-api uses:
// chatbot:worker:ingest (job queue), chatbot:cache:system_settings,
// chatbot:cache:dashboard and the chatbot:worker:* status keys.
declare global {
  var __ciloRedis: Redis | undefined;
}

export const redis: Redis =
  global.__ciloRedis ??
  new Redis(REDIS_URL, {
    maxRetriesPerRequest: 2,
    lazyConnect: false,
  });

global.__ciloRedis = redis;

/** Redis key constants shared with cilo-api (see helper/cache.go). */
export const KEYS = {
  settingsCache: "chatbot:cache:system_settings",
  dashboardCache: "chatbot:cache:dashboard",
  kbVersion: "chatbot:kb:version",
  answerCachePrefix: "chatbot:ans:",
  ingestQueue: "chatbot:worker:ingest",
  workerProcessed: "chatbot:worker:processed",
  workerFailed: "chatbot:worker:failed",
  workerLastJobAt: "chatbot:worker:last_job_at",
  workerHeartbeat: "chatbot:worker:heartbeat",
  workerNodePrefix: "chatbot:worker:node:",
  loginRateLimit: (ip: string) => `chatbot:ratelimit:login:${ip}`,
} as const;

/**
 * BumpKBVersion increments chatbot:kb:version and drops every cached chat
 * answer (chatbot:ans:*), mirroring helper.BumpKBVersion in cilo-api: after a
 * knowledge change the next question must be answered from the fresh
 * knowledge base (DROID.md §2B "cache lama digugurkan"). SCAN-based, never
 * KEYS. Best-effort: a Redis hiccup only leaves stale cache until its TTL.
 */
export async function bumpKBVersion(): Promise<void> {
  try {
    await redis.incr(KEYS.kbVersion);
    const stream = redis.scanStream({ match: `${KEYS.answerCachePrefix}*`, count: 500 });
    stream.on("data", (keys: string[]) => {
      if (keys.length > 0) void redis.del(...keys);
    });
    await new Promise<void>((resolve) => {
      stream.on("end", () => resolve());
      stream.on("error", () => resolve());
    });
  } catch (err) {
    console.warn("[redis] kb version bump failed:", err);
  }
}
