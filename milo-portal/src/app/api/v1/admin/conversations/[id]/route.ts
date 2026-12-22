import { NextResponse } from "next/server";

import { requireAdmin } from "@/server/auth";
import * as conversations from "@/server/db/conversations";
import { resolveFileUrl } from "@/server/storage";
import { guard, ok } from "@/server/http";

// DROID.md fix-list (db campion): id is a BIGINT auto-increment, not a uuid.
const ID_RE = /^\d+$/;

// GET /api/v1/admin/conversations/:id — full transcript with citations.
export async function GET(req: Request, ctx: RouteContext<"/api/v1/admin/conversations/[id]">): Promise<NextResponse> {
  return guard(req, async () => {
    const auth = requireAdmin(req);
    if (auth.response) return auth.response;

    const { id } = await ctx.params;
    if (!ID_RE.test(id)) {
      return NextResponse.json({ success: false, message: "ID percakapan tidak valid" }, { status: 400 });
    }

    const detail = await conversations.getDetail(id);
    if (!detail) {
      return NextResponse.json({ success: false, message: "Percakapan tidak ditemukan" }, { status: 404 });
    }

    // DROID.md fix-list (minio bucket private): user image attachments are
    // stored as durable minio:// references — presign them per read (24h
    // lease) like milo-api does, never hand the raw reference to the client.
    const messages = await Promise.all(
      detail.messages.map(async (message) =>
        message.image_url ? { ...message, image_url: await resolveFileUrl(message.image_url) } : message
      )
    );

    return ok({ ...detail, messages }, "ok");
  });
}
