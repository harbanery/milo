import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import * as auditLogs from "@/server/db/auditLogs";
import { buildMeta, getPagination, guard, ok } from "@/server/http";

// GET /api/v1/admin/audit-logs — filter module/action/result(/status alias)
// and a start/end window (YYYY-MM-DD or RFC3339; an end date covers the
// whole day).
export async function GET(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;

    const url = new URL(req.url);
    const { page, pageSize } = await getPagination(url);

    let result = url.searchParams.get("result")?.trim() ?? "";
    if (!result) result = url.searchParams.get("status")?.trim() ?? "";

    let start: Date | null = null;
    let end: Date | null = null;
    const rawStart = url.searchParams.get("start")?.trim() ?? "";
    const rawEnd = url.searchParams.get("end")?.trim() ?? "";
    if (rawStart) {
      start = auditLogs.parseTimeParam(rawStart);
      if (!start) {
        return NextResponse.json(
          { success: false, message: "Parameter start tidak valid (gunakan YYYY-MM-DD atau RFC3339)" },
          { status: 400 }
        );
      }
    }
    if (rawEnd) {
      end = auditLogs.parseTimeParam(rawEnd, true);
      if (!end) {
        return NextResponse.json(
          { success: false, message: "Parameter end tidak valid (gunakan YYYY-MM-DD atau RFC3339)" },
          { status: 400 }
        );
      }
    }

    const { items, total } = await auditLogs.findAll({
      module: url.searchParams.get("module")?.trim() ?? "",
      action: url.searchParams.get("action")?.trim() ?? "",
      result,
      start,
      end,
      page,
      pageSize,
    });

    return ok(items, "ok", buildMeta(page, pageSize, total));
  });
}
