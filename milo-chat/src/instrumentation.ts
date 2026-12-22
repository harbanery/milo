// Next.js instrumentation hook (see node_modules/next/dist/docs — file
// convention: src/instrumentation.ts). The portal is a pure FE client of
// milo-api, so its "server" surface is: this onRequestError hook (unhandled
// errors from page renders / route handlers / server actions land here) plus
// the client-log ingestion route app/api/v1/logs/route.ts. Both print the
// same single-line JSON format as milo-portal (DROID.md fix-list: logger
// client & server seperti milo-portal) straight to the container stdout that
// Dokploy's Logs tab shows.

export function register(): void {
  // Nothing to bootstrap — the hook below is registered by the framework.
}

/** One JSON error line per unhandled server error (render/route/action). */
export async function onRequestError(
  err: unknown,
  request: { path: string; method: string; headers: Record<string, string | string[]> },
  context: { routerKind: string; routePath: string; routeType: string },
): Promise<void> {
  const { logAccess } = await import("./lib/logger");

  const message = err instanceof Error ? err.message : String(err);
  const digest =
    typeof err === "object" && err !== null && "digest" in err
      ? String((err as { digest?: unknown }).digest)
      : undefined;

  const forwarded = request.headers["x-forwarded-for"];
  const ip = (Array.isArray(forwarded) ? forwarded[0] : forwarded)?.split(",")[0].trim();

  logAccess({
    source: "server",
    method: request.method,
    path: request.path,
    status: 500,
    request_id: digest,
    ip: ip || undefined,
    message: `${context.routerKind} ${context.routeType} ${context.routePath}: ${message}`,
  });
}
