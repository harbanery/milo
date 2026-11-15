import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { recordAudit } from "@/server/audit";
import * as quickchats from "@/server/db/quickchats";
import { created, guard, ok, requestIP } from "@/server/http";

// GET /api/v1/admin/quick-chat-categories — tag groups ordered by sort_order.
export async function GET(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    return ok(await quickchats.findAllCategories(), "ok");
  });
}

// POST /api/v1/admin/quick-chat-categories — {name, sort_order}.
export async function POST(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    let body: { name?: string; sort_order?: number };
    try {
      body = (await req.json()) as typeof body;
    } catch {
      return NextResponse.json({ success: false, message: "Body permintaan tidak valid" }, { status: 400 });
    }

    const name = (body.name ?? "").trim();
    if (!name) {
      return NextResponse.json({ success: false, message: "Nama kategori wajib diisi" }, { status: 400 });
    }
    if (await quickchats.categoryNameTaken(name)) {
      return NextResponse.json({ success: false, message: "Nama kategori sudah digunakan" }, { status: 409 });
    }

    const sortOrder = Number.isFinite(body.sort_order) ? Number(body.sort_order) : 0;

    const category = await quickchats.createQuickChatCategory({ name, sortOrder });

    await recordAudit({
      module: "PENGATURAN",
      action: "create_quick_chat_category",
      entityId: category.id,
      actor: claims,
      detail: { name: category.name },
      ip: requestIP(req),
    });

    return created(category, "Kategori chat cepat berhasil dibuat");
  });
}
