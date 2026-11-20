import { KEYS, redis } from "../redis";

// Worker status: read straight from the Redis keys the embedded worker in
// cilo-api mirrors after every job (chatbot:worker:processed / _failed /
// last_job_at). The heartbeat key (15s TTL) distinguishes a live loop from a
// dead one with stale counters.
//
// docs/backend_worker_telemetry_spec.md §2A: each instance/POD also publishes
// a JSON telemetry payload under chatbot:worker:node:{instance_id} (TTL 15s,
// refreshed every 5s) — a live key means the instance is up.

export interface WorkerNodeTelemetry {
  instance_id: string;
  version: string;
  active_job: string | null;
  cpu_percent: number;
  memory_mb: number;
  uptime_seconds: number;
  started_at: string;
  last_finished_at: string | null;
  heartbeat_at: string;
}

export interface WorkerStatusData {
  processed: number;
  failed: number;
  last_job_at: string | null;
  instances: WorkerNodeTelemetry[];
}

export async function getWorkerStatus(): Promise<WorkerStatusData> {
  try {
    const [processed, failed, lastJobAt, instances] = await Promise.all([
      redis.get(KEYS.workerProcessed),
      redis.get(KEYS.workerFailed),
      redis.get(KEYS.workerLastJobAt),
      getWorkerNodes(),
    ]);
    return {
      processed: Number(processed ?? 0),
      failed: Number(failed ?? 0),
      last_job_at: lastJobAt ?? null,
      instances,
    };
  } catch {
    return { processed: 0, failed: 0, last_job_at: null, instances: [] };
  }
}

/** SCAN the per-node telemetry keys (never KEYS) and parse each JSON payload,
 *  sorted by instance id for a stable table. Unreadable/corrupted entries are
 *  skipped; keys expire ≤15s after their pod dies, so only live instances
 *  are ever listed. */
async function getWorkerNodes(): Promise<WorkerNodeTelemetry[]> {
  const keys = await new Promise<string[]>((resolve) => {
    const found: string[] = [];
    const stream = redis.scanStream({ match: `${KEYS.workerNodePrefix}*`, count: 100 });
    stream.on("data", (batch: string[]) => found.push(...batch));
    stream.on("end", () => resolve(found));
    stream.on("error", () => resolve(found));
  });
  if (keys.length === 0) return [];

  const nodes: WorkerNodeTelemetry[] = [];
  for (const raw of await redis.mget(...keys)) {
    if (!raw) continue;
    try {
      const parsed = JSON.parse(raw) as WorkerNodeTelemetry;
      if (parsed?.instance_id) nodes.push(parsed);
    } catch {
      // corrupted payload — skip the node rather than fail the whole table
    }
  }
  return nodes.sort((a, b) => a.instance_id.localeCompare(b.instance_id));
}
