// Structured access logger for Dokploy monitoring (DROID.md: "logger request
// dan response baik client (web) maupun server (api/route)"). Every line is a
// single-line JSON object on stdout so Dokploy's container log viewer shows
// one entry per request and stays greppable:
//   {"ts":"…","level":"info","source":"server","method":"POST","path":"/api/v1/admin/categories","status":201,"duration_ms":12,"request_id":"…","ip":"…","user":"admin@cilo.id"}
// source "server" lines come from guard() in server/http.ts; source "client"
// lines are browser events shipped to POST /api/v1/logs (below) — the browser
// timing includes the network round trip, the server line only handler time,
// and both share x-request-id for correlation.

/** Path of the client-log ingestion endpoint (skipped by guard logging so a
 * beacon flush never logs itself — avoids a feedback line per flush). */
export const CLIENT_LOG_INGEST_PATH = "/api/v1/logs";

type Level = "debug" | "info" | "warn" | "error";

const LEVEL_WEIGHT: Record<Level, number> = { debug: 10, info: 20, warn: 30, error: 40 };

/** LOG_LEVEL: debug|info|warn|error|off — read per call so an operator can
 * change it without a rebuild. Default "info" logs every request. */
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
  duration_ms: number;
  request_id: string;
  /** Caller IP (server) or the IP the beacon arrived from (client). */
  ip?: string;
  /** Actor label: admin email / SSO identity decoded best-effort. */
  user?: string;
  /** Human-readable message (error envelope, network failure). */
  message?: string;
  /** Client-only: the page that issued the request. */
  page?: string;
}

/** Print one access line. 5xx → error, 4xx/status 0 (client: no response) → warn, else info. */
export function logAccess(fields: AccessLogFields): void {
  const level: Level =
    fields.status >= 500 ? "error" : fields.status >= 400 || fields.status === 0 ? "warn" : "info";
  if (LEVEL_WEIGHT[level] < threshold()) return;

  const line = JSON.stringify({
    ts: new Date().toISOString(),
    level,
    source: fields.source,
    method: fields.method,
    path: fields.path,
    status: fields.status,
    duration_ms: Math.round(fields.duration_ms * 10) / 10,
    request_id: fields.request_id,
    ...(fields.ip ? { ip: fields.ip } : {}),
    ...(fields.user ? { user: fields.user } : {}),
    ...(fields.message ? { message: fields.message } : {}),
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
