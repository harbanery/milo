import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { getWorkerStatus } from "@/server/db/worker";
import { guard, ok } from "@/server/http";

// GET /api/v1/admin/worker — counters of the ingest worker embedded in
// cilo-api (chatbot:worker:*) plus the live instance/POD table scanned from
// chatbot:worker:node:* (docs/backend_worker_telemetry_spec.md).
export async function GET(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    return ok(await getWorkerStatus(), "ok");
  });
}
