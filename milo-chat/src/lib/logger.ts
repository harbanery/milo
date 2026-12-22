// Structured access logger for Dokploy monitoring (DROID.md: portal gets the
// same client+server logging as milo-portal). Every line is a single-line JSON
// object on stdout so Dokploy's container log viewer shows one entry per
// event and stays greppable:
//   {"ts":"…","level":"info","source":"client","method":"GET","path":"/v1/portal/config","status":200,"duration_ms":41.2,"request_id":"…"}
// source "client" lines are browser events shipped to POST /api/v1/logs;
// source "server" lines come from src/instrumentation.ts (onRequestError —
// unhandled server errors on pages/routes). The portal itself is a pure FE
// client of milo-api, so unlike milo-portal there are no admin API routes to
// wrap in a guard().

/** Path of the client-log ingestion endpoint (relative to the portal origin). */
export const CLIENT_LOG_INGEST_PATH = "/api/v1/logs";

type Level = "debug" | "info" | "warn" | "error";

const LEVEL_WEIGHT: Record<Level, number> = { debug: 10, info: 20, warn: 30, error: 40 };

/** LOG_LEVEL: debug|info|warn|error|off — read per call so an operator can
 * change it without a rebuild. Default "info" logs every shipped event. */
function threshold(): number {
  const raw = (process.env.LOG_LEVEL ?? "info").trim().toLowerCase();
  if (raw === "off") return Number.POSITIVE_INFINITY;
  const weight = LEVEL_WEIGHT[raw as Level];
  return weight ?? LEVEL_WEIGHT.info;
}

export interface AccessLogFields {
  source: "server" | "client";
  method: string;
  path: string;
  status: number;
  duration_ms?: number;
  request_id?: string;
  ip?: string;
  message?: string;
  /** Server error lines: the route that failed (e.g. /login, /api/v1/logs). */
  route?: string;
  /** Client-only: the page that issued the request. */
  page?: string;
}

/** Print one access line. 5xx → error, 4xx/status 0 (no response) → warn, else info. */
export function logAccess(fields: AccessLogFields): void {
  const level: Level =
    fields.status >= 500 ? "error" : fields.status >= 400 || fields.status === 0 ? "warn" : "info";
  if (LEVEL_WEIGHT[level] < threshold()) return;

  const duration = fields.duration_ms;
  const line = JSON.stringify({
    ts: new Date().toISOString(),
    level,
    source: fields.source,
    method: fields.method,
    path: fields.path,
    status: fields.status,
    ...(Number.isFinite(duration) ? { duration_ms: Math.round((duration ?? 0) * 10) / 10 } : {}),
    ...(fields.request_id ? { request_id: fields.request_id } : {}),
    ...(fields.ip ? { ip: fields.ip } : {}),
    ...(fields.message ? { message: fields.message } : {}),
    ...(fields.route ? { route: fields.route } : {}),
    ...(fields.page ? { page: fields.page } : {}),
  });
  if (level === "error") console.error(line);
  else if (level === "warn") console.warn(line);
  else console.log(line);
}

/** Truncate untrusted client strings so a hostile beacon cannot flood stdout. */
export function clip(value: unknown, max: number): string | undefined {
  if (typeof value !== "string") return undefined;
  const trimmed = value.trim();
  return trimmed ? trimmed.slice(0, max) : undefined;
}
