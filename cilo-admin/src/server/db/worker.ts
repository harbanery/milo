import { KEYS, redis } from "../redis";

// Worker status: read straight from the Redis keys the embedded worker in
// cilo-api mirrors after every job (chatbot:worker:processed / _failed /
// last_job_at). The heartbeat key (15s TTL) distinguishes a live loop from a
// dead one with stale counters.

export interface WorkerStatusData {
  processed: number;
  failed: number;
  last_job_at: string | null;
}

export async function getWorkerStatus(): Promise<WorkerStatusData> {
  try {
    const [processed, failed, lastJobAt] = await Promise.all([
      redis.get(KEYS.workerProcessed),
      redis.get(KEYS.workerFailed),
      redis.get(KEYS.workerLastJobAt),
    ]);
    return {
      processed: Number(processed ?? 0),
      failed: Number(failed ?? 0),
      last_job_at: lastJobAt ?? null,
    };
  } catch {
    return { processed: 0, failed: 0, last_job_at: null };
  }
}
