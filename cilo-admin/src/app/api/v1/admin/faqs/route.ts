import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { recordAudit } from "@/server/audit";
import * as documents from "@/server/db/documents";
import * as faqs from "@/server/db/faqs";
import { bumpKBVersion } from "@/server/redis";
import {
  buildMeta,
  created,
  getPagination,
  guard,
  ok,
  requestIP,
} from "@/server/http";

// GET /api/v1/admin/faqs — paged FAQ list with category names.
export async function GET(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;

    const url = new URL(req.url);
    const { page, pageSize } = await getPagination(url);
    const { items, total } = await faqs.findAll({
      search: url.searchParams.get("search")?.trim() ?? "",
      status: url.searchParams.get("status")?.trim() ?? "",
      page,
      pageSize,
    });

    return ok(items, "ok", buildMeta(page, pageSize, total));
  });
}

// DROID.md fix-list (db campion): category_id is a BIGINT, not a uuid.
const ID_RE = /^\d+$/;

function normalizeFaqStatus(status: string | undefined): string | null {
  switch ((status ?? "").trim().toUpperCase()) {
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

async function resolveCategory(
  raw: unknown,
): Promise<string | null | NextResponse> {
  const value = typeof raw === "string" ? raw.trim() : "";
  if (value === "") return null;
  if (!ID_RE.test(value)) {
    return NextResponse.json(
      { success: false, message: "category_id tidak valid" },
      { status: 400 },
    );
  }
  if (!(await documents.categoryExists(value))) {
    return NextResponse.json(
      { success: false, message: "Kategori tidak ditemukan" },
      { status: 400 },
    );
  }
  return value;
}

// POST /api/v1/admin/faqs — create a FAQ. Embedding no longer happens inline
// (fullstack split): a faq_embed job is pushed to chatbot:worker:ingest and the
// cilo-api worker fills faqs.embedding via LLM-2.
export async function POST(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    let body: {
      question?: string;
      answer?: string;
      category_id?: string;
      status?: string;
    };
    try {
      body = (await req.json()) as typeof body;
    } catch {
      return NextResponse.json(
        { success: false, message: "Body permintaan tidak valid" },
        { status: 400 },
      );
    }

    const question = (body.question ?? "").trim();
    const answer = (body.answer ?? "").trim();
    if (!question) {
      return NextResponse.json(
        { success: false, message: "Pertanyaan wajib diisi" },
        { status: 400 },
      );
    }
    if (!answer) {
      return NextResponse.json(
        { success: false, message: "Jawaban wajib diisi" },
        { status: 400 },
      );
    }

    const status = normalizeFaqStatus(body.status);
    if (!status) {
      return NextResponse.json(
        {
          success: false,
          message: "Status harus AKTIF, PERLU_TINJAUAN, atau NONAKTIF",
        },
        { status: 400 },
      );
    }

    const resolved = await resolveCategory(body.category_id);
    if (resolved instanceof NextResponse) return resolved;
    const categoryId = resolved;

    const faq = await faqs.createFaq({
      question,
      answer,
      categoryId,
      status,
      createdBy: claims.sub,
      updatedBy: claims.sub,
    });

    try {
      await documents.pushIngestJob({ faqId: faq.id, action: "faq_embed" });
    } catch (err) {
      console.error("[faqs] faq_embed queue push failed:", err);
    }
    await bumpKBVersion();

    await recordAudit({
      module: "KNOWLEDGE_BASE",
      action: "create_faq",
      entityId: faq.id,
      actor: claims,
      detail: { question: faq.question },
      ip: requestIP(req),
    });

    return created(faq, "FAQ berhasil dibuat");
  });
}
