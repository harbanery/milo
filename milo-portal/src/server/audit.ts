import { query } from "./pool";
import type { AdminClaims } from "./auth";

// Audit trail writer mirroring app/audit in milo-api: module normalized to
// the four documented enums, detail stored as jsonb, actor from the admin
// claims, IP from the request. Never throws — an audit failure must not
// roll back the mutation it describes.

export type AuditModule = "PERCAKAPAN" | "KNOWLEDGE_BASE" | "PENGATURAN" | "SISTEM";
export type AuditResult = "BERHASIL" | "GAGAL";

/** Map internal module names onto the DROID.md audit_logs.module enum. */
export function normalizeModule(module: string): AuditModule {
  switch (module.trim().toUpperCase()) {
    case "PERCAKAPAN":
    case "CONVERSATION":
    case "CONVERSATIONS":
    case "CHAT":
    case "MESSAGE":
    case "MESSAGES":
      return "PERCAKAPAN";
    case "KNOWLEDGE_BASE":
    case "DOCUMENT":
    case "DOCUMENTS":
    case "FAQ":
    case "FAQS":
    case "KNOWLEDGE":
      return "KNOWLEDGE_BASE";
    case "PENGATURAN":
    case "SETTING":
    case "SETTINGS":
    case "CATEGORY":
    case "CATEGORIES":
    case "QUICK_CHAT":
    case "QUICK_CHATS":
    case "MASTER":
      return "PENGATURAN";
    default:
      return "SISTEM";
  }
}

/** Map a status string onto BERHASIL/GAGAL. */
export function normalizeResult(status: string): AuditResult {
  switch (status.trim().toLowerCase()) {
    case "failed":
    case "failure":
    case "error":
    case "gagal":
      return "GAGAL";
    default:
      return "BERHASIL";
  }
}

export interface AuditInput {
  module: string;
  action: string;
  entityId?: string;
  status?: string;
  detail?: Record<string, unknown>;
  actor?: AdminClaims | null;
  ip?: string;
}

export async function recordAudit(input: AuditInput): Promise<void> {
  try {
    // Guard the inet cast: only pass values PostgreSQL accepts (IPv4/IPv6),
    // anything else is stored as NULL so a malformed proxy header can never
    // fail the audit insert.
    const rawIP = (input.ip ?? "").trim();
    const ip =
      /^\d{1,3}(?:\.\d{1,3}){3}$/.test(rawIP) || /^[0-9a-fA-F:]+$/.test(rawIP) ? rawIP : null;
    // id is a bigserial (auto-increment bigint, DROID.md audit_logs.id).
    await query(
      `INSERT INTO milo.audit_logs (user_id, action, module, entity_type, entity_id, detail, result, ip, created_at)
       VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8::inet, NOW())`,
      [
        input.actor?.sub ?? null,
        input.action,
        normalizeModule(input.module),
        "",
        input.entityId ?? "",
        JSON.stringify(input.detail ?? {}),
        normalizeResult(input.status ?? "success"),
        ip,
      ]
    );
  } catch (err) {
    console.error("[audit] insert failed:", err);
  }
}
