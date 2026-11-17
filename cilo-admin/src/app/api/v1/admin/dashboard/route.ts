import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { getMetricsCached } from "@/server/db/dashboard";
import { guard, ok } from "@/server/http";

// GET /api/v1/admin/dashboard — all counters + 5 recent questions + 7-day
// activity, served through the 60s chatbot:cache:dashboard Redis cache.
export async function GET(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    return ok(await getMetricsCached(), "ok");
  });
}
