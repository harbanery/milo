import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { recordAudit } from "@/server/audit";
import * as documents from "@/server/db/documents";
import * as faqs from "@/server/db/faqs";
import { bumpKBVersion } from "@/server/redis";
import { guard, ok, requestIP } from "@/server/http";
import type { Faq } from "@/types";

// DROID.md fix-list (db campion): id is a BIGINT auto-increment, not a uuid.
const ID_RE = /^\d+$/;

// PUT /api/v1/admin/faqs/:id — partial update. Question/answer changes push
// a fresh faq_embed job (the worker owns every Gemini call) and bump
// kb_version so cached answers are dropped.
export async function PUT(req: Request, ctx: RouteContext<"/api/v1/admin/faqs/[id]">): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    const { id } = await ctx.params;
    if (!ID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID FAQ tidak valid" }, { status: 400 });
    }

    let body: { question?: string; answer?: string; category_id?: string | null; status?: string };
    try {
      body = (await req.json()) as typeof body;
    } catch {
      return NextResponse.json({ success: false, message: "Body permintaan tidak valid" }, { status: 400 });
    }

    const faq = await faqs.findByID(id);
    if (!faq) {
      return NextResponse.json({ success: false, message: "FAQ tidak ditemukan" }, { status: 404 });
    }

    let needsEmbedding = false;

    if (body.question !== undefined) {
      const question = body.question.trim();
      if (!question) {
        return NextResponse.json({ success: false, message: "Pertanyaan tidak boleh kosong" }, { status: 400 });
      }
      if (question !== faq.question) needsEmbedding = true;
    }
    if (body.answer !== undefined) {
      const answer = body.answer.trim();
      if (!answer) {
        return NextResponse.json({ success: false, message: "Jawaban tidak boleh kosong" }, { status: 400 });
      }
      if (answer !== faq.answer) needsEmbedding = true;
    }

    let status: string | null | undefined;
    if (body.status !== undefined) {
      status = normalizeStatus(body.status);
      if (!status) {
        return NextResponse.json(
          { success: false, message: "Status harus AKTIF, PERLU_TINJAUAN, atau NONAKTIF" },
          { status: 400 }
        );
      }
    }

    let categoryId: string | null | undefined;
    if (body.category_id !== undefined) {
      const raw = (body.category_id ?? "").trim();
      if (raw === "") {
        categoryId = null;
      } else {
        if (!ID_RE.test(raw)) {
          return NextResponse.json({ success: false, message: "category_id tidak valid" }, { status: 400 });
        }
        if (!(await documents.categoryExists(raw))) {
          return NextResponse.json({ success: false, message: "Kategori tidak ditemukan" }, { status: 400 });
        }
        categoryId = raw;
      }
    }

    const updated = await faqs.updateFaq(id, {
      ...(body.question !== undefined ? { question: body.question.trim() } : {}),
      ...(body.answer !== undefined ? { answer: body.answer.trim() } : {}),
      ...(status !== undefined && status !== null ? { status: status as Faq["status"] } : {}),
      ...(categoryId !== undefined ? { categoryId } : {}),
      ...(status === "AKTIF" ? { reviewedAt: new Date() } : {}),
      updatedBy: claims.sub,
    });

    if (needsEmbedding) {
      try {
        await documents.pushIngestJob({ faqId: id, action: "faq_embed" });
      } catch (err) {
        console.error("[faqs] faq_embed queue push failed:", err);
      }
    }
    await bumpKBVersion();

    await recordAudit({
      module: "KNOWLEDGE_BASE",
      action: "update_faq",
      entityId: id,
      actor: claims,
      detail: { question: updated.question },
      ip: requestIP(req),
    });

    return ok(updated, "FAQ berhasil diperbarui");
  });
}

// DELETE /api/v1/admin/faqs/:id.
export async function DELETE(req: Request, ctx: RouteContext<"/api/v1/admin/faqs/[id]">): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    const { id } = await ctx.params;
    if (!ID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID FAQ tidak valid" }, { status: 400 });
    }

    const faq = await faqs.findByID(id);
    if (!faq) {
      return NextResponse.json({ success: false, message: "FAQ tidak ditemukan" }, { status: 404 });
    }

    await faqs.deleteFaq(id);
    await bumpKBVersion();

    await recordAudit({
      module: "KNOWLEDGE_BASE",
      action: "delete_faq",
      entityId: id,
      actor: claims,
      detail: { question: faq.question },
      ip: requestIP(req),
    });

    return ok(null, "FAQ berhasil dihapus");
  });
}

function normalizeStatus(status: string): string | null {
  switch (status.trim().toUpperCase()) {
    case "":
    case "AKTIF":
    case "ACTIVE":
      return "AKTIF";
    case "PERLU_TINJAUAN":
      return "PERLU_TINJAUAN";
    case "NONAKTIF":
    case "INACTIVE":
      return "NONAKTIF";
    default:
      return null;
  }
}
