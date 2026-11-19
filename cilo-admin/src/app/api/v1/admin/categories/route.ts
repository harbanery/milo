import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { recordAudit } from "@/server/audit";
import * as categories from "@/server/db/categories";
import { mirrorMasterCreate } from "@/server/db/categorySync";
import { buildMeta, created, getPagination, guard, ok, requestIP } from "@/server/http";

// GET /api/v1/admin/categories — paged list ordered by name.
export async function GET(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;

    const { page, pageSize } = await getPagination(new URL(req.url));
    const { items, total } = await categories.findAll({ page, pageSize });
    return ok(items, "ok", buildMeta(page, pageSize, total));
  });
}

// POST /api/v1/admin/categories — create; code auto KAT-### when omitted.
export async function POST(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    let body: CategoryPayload;
    try {
      body = (await req.json()) as CategoryPayload;
    } catch {
      return NextResponse.json({ success: false, message: "Body permintaan tidak valid" }, { status: 400 });
    }

    const name = (body.name ?? "").trim();
    if (!name) {
      return NextResponse.json({ success: false, message: "Nama kategori wajib diisi" }, { status: 400 });
    }
    if (await categories.existsByName(name)) {
      return NextResponse.json({ success: false, message: "Nama kategori sudah digunakan" }, { status: 409 });
    }

    // Normalize to the DROID.md display format (KAT-001, uppercase) — matches
    // how cilo-api stores generated codes; uniqueness is case-insensitive.
    const code = (body.code ?? "").trim().toUpperCase() || (await categories.nextCode());
    if (await categories.existsByCode(code)) {
      return NextResponse.json({ success: false, message: "Kode kategori sudah digunakan" }, { status: 409 });
    }

    const status = normalizeStatus(body.status);
    if (!status) {
      return NextResponse.json({ success: false, message: "Status harus AKTIF atau NONAKTIF" }, { status: 400 });
    }

    const category = await categories.createCategory({
      code,
      name,
      contactName: (body.contact_name ?? "").trim(),
      phone: (body.phone ?? "").trim(),
      serviceHours: (body.service_hours ?? "").trim(),
      description: (body.description ?? "").trim(),
      status,
      color: (body.color ?? "").trim(),
      icon: (body.icon ?? "").trim(),
      isDefault: Boolean(body.is_default),
    });

    // DROID.md fix-list terbaru: a master-category CRUD mirrors into the
    // quick chat categories (no FK between them — the name is the link).
    // Status is not mirrored; cilo-api filters chat visibility live.
    await mirrorMasterCreate(category.name);

    await recordAudit({
      module: "PENGATURAN",
      action: "create_category",
      entityId: category.id,
      actor: claims,
      detail: { name: category.name },
      ip: requestIP(req),
    });

    return created(category, "Kategori berhasil dibuat");
  });
}

interface CategoryPayload {
  code?: string;
  name?: string;
  contact_name?: string;
  phone?: string;
  service_hours?: string;
  description?: string;
  status?: string;
  color?: string;
  icon?: string;
  is_default?: boolean;
}

function normalizeStatus(status: string | undefined): string | null {
  switch ((status ?? "").trim().toUpperCase()) {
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
