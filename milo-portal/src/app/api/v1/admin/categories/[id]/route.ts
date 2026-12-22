import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { recordAudit } from "@/server/audit";
import * as categories from "@/server/db/categories";
import * as documents from "@/server/db/documents";
import { mirrorMasterDelete, mirrorMasterRename } from "@/server/db/categorySync";
import { guard, ok, requestIP } from "@/server/http";

// DROID.md fix-list (db campion): id is a BIGINT auto-increment, not a uuid.
const ID_RE = /^\d+$/;

// PUT /api/v1/admin/categories/:id — partial update.
export async function PUT(req: Request, ctx: RouteContext<"/api/v1/admin/categories/[id]">): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    const { id } = await ctx.params;
    if (!ID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID kategori tidak valid" }, { status: 400 });
    }

    let body: Record<string, unknown>;
    try {
      body = (await req.json()) as Record<string, unknown>;
    } catch {
      return NextResponse.json({ success: false, message: "Body permintaan tidak valid" }, { status: 400 });
    }

    const category = await categories.findByID(id);
    if (!category) {
      return NextResponse.json({ success: false, message: "Kategori tidak ditemukan" }, { status: 404 });
    }

    const patch: Record<string, unknown> = {};

    if (typeof body.name === "string") {
      const name = body.name.trim();
      if (!name) {
        return NextResponse.json({ success: false, message: "Nama kategori tidak boleh kosong" }, { status: 400 });
      }
      if (await categories.existsByName(name, id)) {
        return NextResponse.json({ success: false, message: "Nama kategori sudah digunakan" }, { status: 409 });
      }
      patch.name = name;
    }
    if (typeof body.code === "string" && body.code.trim()) {
      // Uppercase display format (KAT-001), consistent with POST and milo-api.
      const code = body.code.trim().toUpperCase();
      if (await categories.existsByCode(code, id)) {
        return NextResponse.json({ success: false, message: "Kode kategori sudah digunakan" }, { status: 409 });
      }
      patch.code = code;
    }
    if (typeof body.contact_name === "string") patch.contact_name = body.contact_name.trim();
    if (typeof body.phone === "string") patch.phone = body.phone.trim();
    if (typeof body.service_hours === "string") patch.service_hours = body.service_hours.trim();
    if (typeof body.description === "string") patch.description = body.description.trim();
    if (typeof body.color === "string") patch.color = body.color.trim();
    if (typeof body.icon === "string") patch.icon = body.icon.trim();
    if (typeof body.is_default === "boolean") patch.is_default = body.is_default;
    if (typeof body.status === "string") {
      const status = normalizeStatus(body.status);
      if (!status) {
        return NextResponse.json({ success: false, message: "Status harus AKTIF atau NONAKTIF" }, { status: 400 });
      }
      patch.status = status;
    }

    const updated = await categories.updateCategory(id, patch);

    // DROID.md fix-list terbaru: a master-category rename mirrors into the
    // quick chat categories (name-linked, no FK); status stays unmirrored —
    // milo-api hides the chat chips of a NONAKTIF master category live.
    if (typeof patch.name === "string" && patch.name !== category.name) {
      await mirrorMasterRename(category.name, updated.name);
    }

    await recordAudit({
      module: "PENGATURAN",
      action: "update_category",
      entityId: id,
      actor: claims,
      detail: { name: updated.name },
      ip: requestIP(req),
    });

    return ok(updated, "Kategori berhasil diperbarui");
  });
}

// DELETE /api/v1/admin/categories/:id — 409 while documents or FAQs still
// reference the category.
export async function DELETE(req: Request, ctx: RouteContext<"/api/v1/admin/categories/[id]">): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    const { id } = await ctx.params;
    if (!ID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID kategori tidak valid" }, { status: 400 });
    }

    const category = await categories.findByID(id);
    if (!category) {
      return NextResponse.json({ success: false, message: "Kategori tidak ditemukan" }, { status: 404 });
    }

    const refs = await documents.categoryCountReferences(id);
    if (refs.documents > 0) {
      return NextResponse.json(
        { success: false, message: "Kategori masih digunakan oleh dokumen dan tidak dapat dihapus" },
        { status: 409 }
      );
    }
    if (refs.faqs > 0) {
      return NextResponse.json(
        { success: false, message: "Kategori masih digunakan oleh FAQ dan tidak dapat dihapus" },
        { status: 409 }
      );
    }

    await categories.deleteCategory(id);

    // DROID.md fix-list terbaru: deleting a master category removes its
    // mirrored quick chat category too (soft delete — deleted_at); the
    // surviving chips keep their category_id and fall back to the chat's
    // "Lainnya" bucket because the deleted tag is filtered everywhere.
    await mirrorMasterDelete(category.name);

    await recordAudit({
      module: "PENGATURAN",
      action: "delete_category",
      entityId: id,
      actor: claims,
      detail: { name: category.name },
      ip: requestIP(req),
    });

    return ok(null, "Kategori berhasil dihapus");
  });
}

function normalizeStatus(status: string): string | null {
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
