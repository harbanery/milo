import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { recordAudit } from "@/server/audit";
import * as quickchats from "@/server/db/quickchats";
import { guard, ok, requestIP } from "@/server/http";
import type { QuickChat } from "@/types";

// DROID.md fix-list (db campion): id is a BIGINT auto-increment, not a uuid.
const ID_RE = /^\d+$/;

// PUT /api/v1/admin/quick-chats/:id — partial update.
export async function PUT(req: Request, ctx: RouteContext<"/api/v1/admin/quick-chats/[id]">): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    const { id } = await ctx.params;
    if (!ID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID chat cepat tidak valid" }, { status: 400 });
    }

    let body: Record<string, unknown>;
    try {
      body = (await req.json()) as Record<string, unknown>;
    } catch {
      return NextResponse.json({ success: false, message: "Body permintaan tidak valid" }, { status: 400 });
    }

    const quickChat = await quickchats.findByID(id);
    if (!quickChat) {
      return NextResponse.json({ success: false, message: "Chat cepat tidak ditemukan" }, { status: 404 });
    }

    const patch: {
      categoryId?: string | null;
      shortcut?: string;
      title?: string;
      message?: string;
      status?: QuickChat["status"];
      usageCount?: number;
    } = {};

    if (typeof body.title === "string") {
      const title = body.title.trim();
      if (!title) {
        return NextResponse.json({ success: false, message: "Judul tidak boleh kosong" }, { status: 400 });
      }
      patch.title = title;
    }
    if (typeof body.message === "string") {
      const message = body.message.trim();
      if (!message) {
        return NextResponse.json({ success: false, message: "Pesan tidak boleh kosong" }, { status: 400 });
      }
      patch.message = message;
    }
    if (typeof body.shortcut === "string") {
      const shortcut = body.shortcut.trim();
      if (!shortcut.startsWith("/") || shortcut.length < 2) {
        return NextResponse.json(
          { success: false, message: "Shortcut harus dimulai dengan \"/\" dan tidak boleh kosong" },
          { status: 400 }
        );
      }
      if (await quickchats.shortcutTaken(shortcut, id)) {
        return NextResponse.json({ success: false, message: "Shortcut sudah digunakan" }, { status: 409 });
      }
      patch.shortcut = shortcut;
    }
    if (body.category_id !== undefined) {
      const raw = (typeof body.category_id === "string" ? body.category_id : "").trim();
      if (raw === "") {
        patch.categoryId = null;
      } else {
        if (!ID_RE.test(raw)) {
          return NextResponse.json({ success: false, message: "category_id tidak valid" }, { status: 400 });
        }
        if (!(await quickchats.findCategoryByID(raw))) {
          return NextResponse.json(
            { success: false, message: "Kategori chat cepat tidak ditemukan" },
            { status: 400 }
          );
        }
        patch.categoryId = raw;
      }
    }
    if (typeof body.status === "string") {
      const status = normalizeStatus(body.status);
      if (!status) {
        return NextResponse.json({ success: false, message: "Status harus AKTIF atau NONAKTIF" }, { status: 400 });
      }
      patch.status = status;
    }
    if (typeof body.usage_count === "number" && Number.isFinite(body.usage_count)) {
      patch.usageCount = Math.max(0, Math.trunc(body.usage_count));
    }

    const updated = await quickchats.updateQuickChat(id, patch);

    await recordAudit({
      module: "PENGATURAN",
      action: "update_quick_chat",
      entityId: id,
      actor: claims,
      detail: { title: updated.title },
      ip: requestIP(req),
    });

    return ok(updated, "Chat cepat berhasil diperbarui");
  });
}

// DELETE /api/v1/admin/quick-chats/:id.
export async function DELETE(req: Request, ctx: RouteContext<"/api/v1/admin/quick-chats/[id]">): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    const { id } = await ctx.params;
    if (!ID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID chat cepat tidak valid" }, { status: 400 });
    }

    const quickChat = await quickchats.findByID(id);
    if (!quickChat) {
      return NextResponse.json({ success: false, message: "Chat cepat tidak ditemukan" }, { status: 404 });
    }

    await quickchats.deleteQuickChat(id);

    await recordAudit({
      module: "PENGATURAN",
      action: "delete_quick_chat",
      entityId: id,
      actor: claims,
      detail: { title: quickChat.title },
      ip: requestIP(req),
    });

    return ok(null, "Chat cepat berhasil dihapus");
  });
}

function normalizeStatus(status: string): "AKTIF" | "NONAKTIF" | null {
  switch (status.trim().toUpperCase()) {
    case "":
    case "AKTIF":
    case "ACTIVE":
      return "AKTIF";
    case "NONAKTIF":
    case "INACTIVE":
      return "NONAKTIF";
    default:
      return null;
  }
}
