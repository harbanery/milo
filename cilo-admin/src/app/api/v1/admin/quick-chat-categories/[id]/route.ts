import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { recordAudit } from "@/server/audit";
import * as quickchats from "@/server/db/quickchats";
import { guard, ok, requestIP } from "@/server/http";

// DROID.md fix-list (db campion): id is a BIGINT auto-increment, not a uuid.
const ID_RE = /^\d+$/;

// PUT /api/v1/admin/quick-chat-categories/:id.
export async function PUT(
  req: Request,
  ctx: RouteContext<"/api/v1/admin/quick-chat-categories/[id]">
): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    const { id } = await ctx.params;
    if (!ID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID kategori tidak valid" }, { status: 400 });
    }

    let body: { name?: string; sort_order?: number };
    try {
      body = (await req.json()) as typeof body;
    } catch {
      return NextResponse.json({ success: false, message: "Body permintaan tidak valid" }, { status: 400 });
    }

    const category = await quickchats.findCategoryByID(id);
    if (!category) {
      return NextResponse.json({ success: false, message: "Kategori chat cepat tidak ditemukan" }, { status: 404 });
    }

    const patch: { name?: string; sortOrder?: number } = {};
    if (body.name !== undefined) {
      const name = body.name.trim();
      if (!name) {
        return NextResponse.json({ success: false, message: "Nama kategori tidak boleh kosong" }, { status: 400 });
      }
      if (await quickchats.categoryNameTaken(name, id)) {
        return NextResponse.json({ success: false, message: "Nama kategori sudah digunakan" }, { status: 409 });
      }
      patch.name = name;
    }
    if (body.sort_order !== undefined && Number.isFinite(body.sort_order)) {
      patch.sortOrder = Number(body.sort_order);
    }

    const updated = await quickchats.updateQuickChatCategory(id, patch);

    await recordAudit({
      module: "PENGATURAN",
      action: "update_quick_chat_category",
      entityId: id,
      actor: claims,
      detail: { name: updated.name },
      ip: requestIP(req),
    });

    return ok(updated, "Kategori chat cepat berhasil diperbarui");
  });
}

// DELETE /api/v1/admin/quick-chat-categories/:id — chips keep existing with
// a NULL category (FK ON DELETE SET NULL).
export async function DELETE(
  req: Request,
  ctx: RouteContext<"/api/v1/admin/quick-chat-categories/[id]">
): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    const { id } = await ctx.params;
    if (!ID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID kategori tidak valid" }, { status: 400 });
    }

    const category = await quickchats.findCategoryByID(id);
    if (!category) {
      return NextResponse.json({ success: false, message: "Kategori chat cepat tidak ditemukan" }, { status: 404 });
    }

    await quickchats.deleteQuickChatCategory(id);

    await recordAudit({
      module: "PENGATURAN",
      action: "delete_quick_chat_category",
      entityId: id,
      actor: claims,
      detail: { name: category.name },
      ip: requestIP(req),
    });

    return ok(null, "Kategori chat cepat berhasil dihapus");
  });
}
