import { apiGet } from "@/lib/http";
import type { WorkerStatus } from "@/types";

/** GET /v1/admin/worker — counters of the embedded ingest worker. */
export function getWorkerStatus(): Promise<WorkerStatus> {
  return apiGet<WorkerStatus>("/admin/worker");
}
