import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import * as conversations from "@/server/db/conversations";
import { guard, ok } from "@/server/http";

const UUID_RE = /^[0-9a-f-]{36}$/i;

// GET /api/v1/admin/conversations/:id — full transcript with citations.
export async function GET(req: Request, ctx: RouteContext<"/api/v1/admin/conversations/[id]">): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;

    const { id } = await ctx.params;
    if (!UUID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID percakapan tidak valid" }, { status: 400 });
    }

    const detail = await conversations.getDetail(id);
    if (!detail) {
      return NextResponse.json({ success: false, message: "Percakapan tidak ditemukan" }, { status: 404 });
    }

    return ok(detail, "ok");
  });
}
