import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { recordAudit } from "@/server/audit";
import * as documents from "@/server/db/documents";
import { documentFolder, uploadDocument, storageLabel, resolveFileUrl } from "@/server/storage";
import { created, guard, ok, buildMeta, getPagination, requestIP } from "@/server/http";
import type { DocumentItem } from "@/types";

// DROID.md fix-list (db campion: id bigint, bukan uuid) — same ID shape as
// the [id] route; category ids are plain digits, never uuid.
const ID_RE = /^\d+$/;

/** Serve a document row with a client-usable file_url: minio:// references
 *  (and unsigned endpoint URLs) become presigned links — a PRIVATE bucket
 *  denies the raw reference; Cloudinary URLs pass through. */
async function withResolvedFileUrl(document: DocumentItem): Promise<DocumentItem> {
  return { ...document, file_url: await resolveFileUrl(document.file_url) };
}

// GET /api/v1/admin/documents — paged knowledge-base documents.
export async function GET(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;

    const url = new URL(req.url);
    const { page, pageSize } = await getPagination(url);
    const categoryId = url.searchParams.get("category_id")?.trim() ?? "";
    if (categoryId && !ID_RE.test(categoryId)) {
      return NextResponse.json({ success: false, message: "category_id tidak valid" }, { status: 400 });
    }

    const { items, total } = await documents.findAll({
      search: url.searchParams.get("search")?.trim() ?? "",
      status: url.searchParams.get("status")?.trim() ?? "",
      categoryId: categoryId || null,
      page,
      pageSize,
    });

    return ok(await Promise.all(items.map(withResolvedFileUrl)), "ok", buildMeta(page, pageSize, total));
  });
}

// DROID.md §2B + fix-list terbaru (pptx + "kembalikan word dan excel"):
// unggah dokumen maksimal 10 MB; ekstensi yang diizinkan pptx, pdf, txt,
// docx (Word), dan xlsx (Excel).
const MAX_FILE_SIZE = 10 << 20;
const ALLOWED_EXTENSIONS = new Set(["pptx", "pdf", "txt", "docx", "xlsx"]);

// POST /api/v1/admin/documents — multipart upload (file, title, category_id,
// version, description). The file goes to the active storage provider
// (Cloudinary cilo/documents, or MinIO chatbot/documents), the row starts as
// PERLU_DIPROSES and an ingest job is queued for the cilo-api worker (which
// parses, chunks and embeds it).
export async function POST(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    const form = await req.formData();
    const title = String(form.get("title") ?? "").trim();
    const categoryParam = String(form.get("category_id") ?? "").trim();
    let version = String(form.get("version") ?? "").trim();
    const description = String(form.get("description") ?? "").trim();

    if (!title) return NextResponse.json({ success: false, message: "Judul dokumen wajib diisi" }, { status: 400 });
    if (!version) version = "v1.0";

    const file = form.get("file");
    if (!(file instanceof File)) {
      return NextResponse.json({ success: false, message: "File wajib diunggah" }, { status: 400 });
    }
    if (file.size <= 0) {
      return NextResponse.json({ success: false, message: "File kosong" }, { status: 400 });
    }
    if (file.size > MAX_FILE_SIZE) {
      return NextResponse.json({ success: false, message: "Ukuran file maksimal 10MB" }, { status: 400 });
    }

    const extension = (file.name.split(".").pop() ?? "").toLowerCase();
    if (!ALLOWED_EXTENSIONS.has(extension)) {
      return NextResponse.json(
        { success: false, message: "Ekstensi file tidak diizinkan (pptx, pdf, txt, docx, xlsx)" },
        { status: 400 }
      );
    }

    let categoryId: string | null = null;
    if (categoryParam) {
      if (!ID_RE.test(categoryParam)) {
        return NextResponse.json({ success: false, message: "category_id tidak valid" }, { status: 400 });
      }
      if (!(await documents.categoryExists(categoryParam))) {
        return NextResponse.json({ success: false, message: "Kategori tidak ditemukan" }, { status: 400 });
      }
      categoryId = categoryParam;
    }

    let upload;
    try {
      upload = await uploadDocument(file.name, Buffer.from(await file.arrayBuffer()), file.type);
    } catch (err) {
      const message = err instanceof Error ? err.message : "Gagal mengunggah file";
      const provider = storageLabel();
      return NextResponse.json(
        {
          success: false,
          message:
            message.toLowerCase().includes(provider.toLowerCase()) || message.includes("belum dikonfigurasi")
              ? message
              : `${provider} menolak unggahan: ${message}`,
        },
        { status: message.includes("belum dikonfigurasi") ? 503 : 422 }
      );
    }

    const document = await documents.createDocument({
      title,
      categoryId,
      version,
      description,
      fileName: file.name,
      s3Key: upload.publicId,
      fileUrl: upload.secureUrl,
      mimeType: file.type || "application/octet-stream",
      sizeBytes: file.size,
      checksum: upload.checksum,
      uploadedBy: claims.sub,
    });

    // Processing history row + queue job for the embedded worker.
    await documents.createIngestJobRow(document.id);
    try {
      await documents.pushIngestJob({ documentId: document.id, action: "ingest" });
    } catch (err) {
      console.error("[documents] queue push failed:", err);
    }

    await recordAudit({
      module: "KNOWLEDGE_BASE",
      action: "create_document",
      entityId: document.id,
      actor: claims,
      detail: { title: document.title, file_name: document.file_name, folder: documentFolder() },
      ip: requestIP(req),
    });

    return created(await withResolvedFileUrl(document), "Dokumen berhasil diunggah");
  });
}
