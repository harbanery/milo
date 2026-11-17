import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import { recordAudit } from "@/server/audit";
import * as quickchats from "@/server/db/quickchats";
import { created, guard, ok, requestIP } from "@/server/http";

// DROID.md fix-list (db campion): category_id is a BIGINT, not a uuid.
const ID_RE = /^\d+$/;

// GET /api/v1/admin/quick-chats — plain array (no pagination meta), the same
// shape cilo-api served.
export async function GET(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;

    const items = await quickchats.findAll();
    return ok(items, "ok");
  });
}

// POST /api/v1/admin/quick-chats — create an instant-reply template; the
// shortcut must start with "/" and be unique.
export async function POST(req: Request): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;
    const claims = auth.claims;

    let body: QuickChatPayload;
    try {
      body = (await req.json()) as QuickChatPayload;
    } catch {
      return NextResponse.json({ success: false, message: "Body permintaan tidak valid" }, { status: 400 });
    }

    const shortcut = normalizeShortcut(body.shortcut);
    if (!shortcut) {
      return NextResponse.json(
        { success: false, message: "Shortcut harus dimulai dengan \"/\" dan tidak boleh kosong" },
        { status: 400 }
      );
    }
    if (await quickchats.shortcutTaken(shortcut)) {
      return NextResponse.json({ success: false, message: "Shortcut sudah digunakan" }, { status: 409 });
    }

    const title = (body.title ?? "").trim();
    const message = (body.message ?? "").trim();
    if (!title) {
      return NextResponse.json({ success: false, message: "Judul wajib diisi" }, { status: 400 });
    }
    if (!message) {
      return NextResponse.json({ success: false, message: "Pesan wajib diisi" }, { status: 400 });
    }

    const status = normalizeStatus(body.status);
    if (!status) {
      return NextResponse.json({ success: false, message: "Status harus AKTIF atau NONAKTIF" }, { status: 400 });
    }

    let categoryId: string | null = null;
    const rawCategory = (body.category_id ?? "").trim();
    if (rawCategory) {
      if (!ID_RE.test(rawCategory)) {
        return NextResponse.json({ success: false, message: "category_id tidak valid" }, { status: 400 });
      }
      if (!(await quickchats.findCategoryByID(rawCategory))) {
        return NextResponse.json({ success: false, message: "Kategori chat cepat tidak ditemukan" }, { status: 400 });
      }
      categoryId = rawCategory;
    }

    const quickChat = await quickchats.createQuickChat({ categoryId, shortcut, title, message, status });

    await recordAudit({
      module: "PENGATURAN",
      action: "create_quick_chat",
      entityId: quickChat.id,
      actor: claims,
      detail: { title: quickChat.title },
      ip: requestIP(req),
    });

    return created(quickChat, "Chat cepat berhasil dibuat");
  });
}

interface QuickChatPayload {
  category_id?: string | null;
  shortcut?: string;
  title?: string;
  message?: string;
  status?: string;
  usage_count?: number;
}

function normalizeShortcut(shortcut: string | undefined): string | null {
  const value = (shortcut ?? "").trim();
  if (!value.startsWith("/") || value.length < 2) return null;
  return value;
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
