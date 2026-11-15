import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { recordAudit } from "@/server/audit";
import * as documents from "@/server/db/documents";
import { guard, ok, requestIP } from "@/server/http";

const UUID_RE = /^[0-9a-f-]{36}$/i;

// POST /api/v1/admin/documents/:id/reindex — drops the old chunks, marks the
// row PERLU_DIPROSES and queues a reindex job; the worker rebuilds the
// embeddings and bumps kb_version (dropping cached answers) when done.
export async function POST(req: Request, ctx: RouteContext<"/api/v1/admin/documents/[id]/reindex">): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    const { id } = await ctx.params;
    if (!UUID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID dokumen tidak valid" }, { status: 400 });
    }

    const document = await documents.findByID(id);
    if (!document) {
      return NextResponse.json({ success: false, message: "Dokumen tidak ditemukan" }, { status: 404 });
    }

    await documents.deleteChunks(id);
    await documents.markPending(id);
    await documents.createIngestJobRow(id);

    try {
      await documents.pushIngestJob({ documentId: id, action: "reindex" });
    } catch (err) {
      console.error("[documents] reindex queue push failed:", err);
      return NextResponse.json(
        { success: false, message: "Gagal mengantrean pekerjaan reindex" },
        { status: 500 }
      );
    }

    await recordAudit({
      module: "KNOWLEDGE_BASE",
      action: "reindex_document",
      entityId: id,
      actor: claims,
      detail: { title: document.title },
      ip: requestIP(req),
    });

    return ok({ document_id: id, status: "PERLU_DIPROSES" }, "Dokumen berhasil diantrean untuk index ulang");
  });
}
