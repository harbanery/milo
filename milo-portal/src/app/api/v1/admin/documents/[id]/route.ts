import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { recordAudit } from "@/server/audit";
import * as documents from "@/server/db/documents";
import { destroyDocumentAsset, resolveFileUrl } from "@/server/storage";
import { guard, ok, requestIP } from "@/server/http";
import { query } from "@/server/pool";
import type { DocumentItem } from "@/types";

// DROID.md fix-list (db campion): id is a BIGINT auto-increment, not a uuid.
const ID_RE = /^\d+$/;

// PUT /api/v1/admin/documents/:id — metadata update (no file swap).
export async function PUT(req: Request, ctx: RouteContext<"/api/v1/admin/documents/[id]">): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    const { id } = await ctx.params;
    if (!ID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID dokumen tidak valid" }, { status: 400 });
    }

    let body: Partial<DocumentPayload>;
    try {
      body = (await req.json()) as Partial<DocumentPayload>;
    } catch {
      return NextResponse.json({ success: false, message: "Body permintaan tidak valid" }, { status: 400 });
    }

    const document = await documents.findByID(id);
    if (!document) {
      return NextResponse.json({ success: false, message: "Dokumen tidak ditemukan" }, { status: 404 });
    }

    const patch: { title?: string; description?: string; version?: string; category_id?: string | null } = {};

    if (body.title !== undefined) {
      const title = String(body.title).trim();
      if (!title) {
        return NextResponse.json({ success: false, message: "Judul tidak boleh kosong" }, { status: 400 });
      }
      patch.title = title;
    }
    if (body.description !== undefined) patch.description = String(body.description).trim();
    if (body.version !== undefined) {
      const version = String(body.version).trim();
      if (!version) {
        return NextResponse.json({ success: false, message: "Versi tidak boleh kosong" }, { status: 400 });
      }
      patch.version = version;
    }
    if (body.category_id !== undefined) {
      const raw = String(body.category_id ?? "").trim();
      if (raw === "") {
        patch.category_id = null;
      } else {
        if (!ID_RE.test(raw)) {
          return NextResponse.json({ success: false, message: "category_id tidak valid" }, { status: 400 });
        }
        if (!(await documents.categoryExists(raw))) {
          return NextResponse.json({ success: false, message: "Kategori tidak ditemukan" }, { status: 400 });
        }
        patch.category_id = raw;
      }
    }

    const updated = await updateDocumentRow(id, patch);

    await recordAudit({
      module: "KNOWLEDGE_BASE",
      action: "update_document",
      entityId: id,
      actor: claims,
      detail: { title: updated.title },
      ip: requestIP(req),
    });

    // Serve the presigned link (minio:// rows) — mirrors the list/upload
    // responses so the UI always gets a client-usable file_url.
    return ok({ ...updated, file_url: await resolveFileUrl(updated.file_url) }, "Dokumen berhasil diperbarui");
  });
}

// DELETE /api/v1/admin/documents/:id — removes the stored asset (Cloudinary
// or MinIO, following the row's file_url), the chunks and (soft) the row.
export async function DELETE(req: Request, ctx: RouteContext<"/api/v1/admin/documents/[id]">): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    const { id } = await ctx.params;
    if (!ID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID dokumen tidak valid" }, { status: 400 });
    }

    const document = await documents.findByID(id);
    if (!document) {
      return NextResponse.json({ success: false, message: "Dokumen tidak ditemukan" }, { status: 404 });
    }

    if (document.s3_key) {
      const extension = (document.file_name.split(".").pop() ?? "").toLowerCase();
      try {
        await destroyDocumentAsset(document.file_url, document.s3_key, extension);
      } catch (err) {
        console.error("[documents] storage destroy failed:", err);
        return NextResponse.json(
          { success: false, message: "Gagal menghapus file dari penyimpanan" },
          { status: 500 }
        );
      }
    }

    await documents.deleteChunks(id);
    await documents.softDelete(id);

    await recordAudit({
      module: "KNOWLEDGE_BASE",
      action: "delete_document",
      entityId: id,
      actor: claims,
      detail: { title: document.title },
      ip: requestIP(req),
    });

    return ok(null, "Dokumen berhasil dihapus");
  });
}

interface DocumentPayload {
  title?: string;
  category_id?: string;
  version?: string;
  description?: string;
}

/** Apply a metadata patch and return the fresh row (documents.updateDocument). */
async function updateDocumentRow(
  id: string,
  patch: { title?: string; description?: string; version?: string; category_id?: string | null }
): Promise<DocumentItem> {
  const sets: string[] = ["updated_at = NOW()"];
  const values: unknown[] = [];

  const add = (column: string, value: unknown, cast = "") => {
    values.push(value);
    sets.push(`${column} = $${values.length}${cast}`);
  };

  if (patch.title !== undefined) add("title", patch.title);
  if (patch.description !== undefined) add("description", patch.description);
  if (patch.version !== undefined) add("version", patch.version);
  if (patch.category_id !== undefined) add("category_id", patch.category_id, "::bigint");

  values.push(id);
  const rows = await query<DocumentItem>(
    `UPDATE milo.documents SET ${sets.join(", ")} WHERE id = $${values.length}::bigint RETURNING *`,
    values
  );
  return rows.rows[0];
}
