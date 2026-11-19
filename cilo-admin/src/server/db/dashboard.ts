import { KEYS, redis } from "../redis";
import { query } from "../pool";
import type { DashboardData } from "@/types";

// Dashboard metrics â€” a 1:1 port of app/dashboard in cilo-api, including the
// 60s chatbot:cache:dashboard Redis cache.

export async function getMetrics(): Promise<DashboardData> {
  const metrics: DashboardData = {
    total_conversations: 0,
    answered: 0,
    unanswered: 0,
    cache_hits: 0,
    shortcut_answers: 0,
    fallback_answers: 0,
    active_documents: 0,
    inactive_documents: 0,
    total_faqs: 0,
    active_faqs: 0,
    total_users: 0,
    feedback_helpful: 0,
    feedback_not_helpful: 0,
    feedback_total: 0,
    feedback_rate: 0,
    recent_questions: [],
    daily_stats: [],
  };

  metrics.total_conversations = await scalar(`SELECT COUNT(*) AS v FROM cilo.conversations WHERE deleted_at IS NULL`);
  // DROID.md fix-list: users is ADMIN-only — "total pengguna" counts the
  // DISTINCT employee NIKs seen in conversations (identity rides the JWT).
  metrics.total_users = await scalar(
    `SELECT COUNT(DISTINCT nik) AS v FROM cilo.conversations WHERE nik <> '' AND deleted_at IS NULL`
  );

  // Answered/unanswered over USER messages.
  const answeredRows = await query<{ unanswered: boolean; total: string }>(
    `SELECT unanswered, COUNT(*) AS total FROM cilo.messages WHERE sender = 'USER' AND deleted_at IS NULL GROUP BY unanswered`
  );
  for (const row of answeredRows.rows) {
    if (row.unanswered) metrics.unanswered = Number(row.total);
    else metrics.answered = Number(row.total);
  }

  // BOT answer source breakdown.
  const sourceRows = await query<{ source: string; total: string }>(
    `SELECT source, COUNT(*) AS total FROM cilo.messages WHERE sender = 'BOT' AND deleted_at IS NULL GROUP BY source`
  );
  for (const row of sourceRows.rows) {
    if (row.source === "CACHE") metrics.cache_hits = Number(row.total);
    if (row.source === "SHORTCUT") metrics.shortcut_answers = Number(row.total);
    if (row.source === "FALLBACK") metrics.fallback_answers = Number(row.total);
  }

  // Documents split AKTIF vs the rest (soft-deleted rows excluded).
  const docRows = await query<{ status: string; total: string }>(
    `SELECT status, COUNT(*) AS total FROM cilo.documents WHERE deleted_at IS NULL GROUP BY status`
  );
  for (const row of docRows.rows) {
    if (row.status === "AKTIF") metrics.active_documents += Number(row.total);
    else metrics.inactive_documents += Number(row.total);
  }

  const faqRows = await query<{ status: string; total: string }>(
    `SELECT status, COUNT(*) AS total FROM cilo.faqs WHERE deleted_at IS NULL GROUP BY status`
  );
  for (const row of faqRows.rows) {
    metrics.total_faqs += Number(row.total);
    if (row.status === "AKTIF") metrics.active_faqs = Number(row.total);
  }

  // Feedback satisfaction (DROID.md fix-list: rating is a BOOLEAN â€”
  // true = puas, false = tidak puas).
  const feedbackRows = await query<{ helpful: string; not_helpful: string; total: string }>(
    `SELECT COUNT(*) FILTER (WHERE rating) AS helpful, COUNT(*) FILTER (WHERE NOT rating) AS not_helpful, COUNT(*) AS total FROM cilo.feedbacks`
  );
  const feedbackRow = feedbackRows.rows[0];
  if (feedbackRow) {
    metrics.feedback_helpful = Number(feedbackRow.helpful);
    metrics.feedback_not_helpful = Number(feedbackRow.not_helpful);
    metrics.feedback_total = Number(feedbackRow.total);
  }
  if (metrics.feedback_total > 0) {
    metrics.feedback_rate = (metrics.feedback_helpful / metrics.feedback_total) * 100;
  }

  metrics.recent_questions = (
    await query<DashboardData["recent_questions"][number]>(
      `SELECT m.id::text AS id, m.text AS question, c.category_id::text AS category,
              m.created_at AS time, (NOT m.unanswered) AS answered
       FROM cilo.messages m
       JOIN cilo.conversations c ON c.id = m.conversation_id
       WHERE m.sender = 'USER' AND m.deleted_at IS NULL AND c.deleted_at IS NULL
       ORDER BY m.created_at DESC
       LIMIT 5`
    )
  ).rows;

  // 7-day window (today included).
  const since = new Date();
  since.setUTCHours(0, 0, 0, 0);
  since.setUTCDate(since.getUTCDate() - 6);

  const conversationDays = await query<{ day: string; total: string }>(
    `SELECT TO_CHAR(created_at, 'YYYY-MM-DD') AS day, COUNT(*) AS total
     FROM cilo.conversations WHERE created_at >= $1 AND deleted_at IS NULL GROUP BY day`,
    [since.toISOString()]
  );
  const messageDays = await query<{ day: string; total: string }>(
    `SELECT TO_CHAR(created_at, 'YYYY-MM-DD') AS day, COUNT(*) AS total
     FROM cilo.messages WHERE created_at >= $1 AND deleted_at IS NULL GROUP BY day`,
    [since.toISOString()]
  );
  const conversationsByDay = new Map(conversationDays.rows.map((r) => [r.day, Number(r.total)]));
  const messagesByDay = new Map(messageDays.rows.map((r) => [r.day, Number(r.total)]));

  for (let i = 6; i >= 0; i -= 1) {
    const day = new Date();
    day.setUTCHours(0, 0, 0, 0);
    day.setUTCDate(day.getUTCDate() - i);
    const key = day.toISOString().slice(0, 10);
    metrics.daily_stats.push({
      date: key,
      total_conversations: conversationsByDay.get(key) ?? 0,
      total_messages: messagesByDay.get(key) ?? 0,
    });
  }

  return metrics;
}

async function scalar(sql: string): Promise<number> {
  const rows = await query<{ v: string }>(sql);
  return Number(rows.rows[0]?.v ?? 0);
}

/** getMetrics with the 60s chatbot:cache:dashboard Redis cache in front. */
export async function getMetricsCached(): Promise<DashboardData> {
  try {
    const cached = await redis.get(KEYS.dashboardCache);
    if (cached) return JSON.parse(cached) as DashboardData;
  } catch {
    // fall through to a live query
  }

  const metrics = await getMetrics();
  try {
    await redis.set(KEYS.dashboardCache, JSON.stringify(metrics), "EX", 60);
  } catch {
    // cache write is best-effort
  }
  return metrics;
}
