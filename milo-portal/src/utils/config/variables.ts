// Environment variables & shared constants (see docs/SPEC.md section 1).

// The admin app is fullstack (DROID.md): its own Next.js server exposes the
// admin API under /api/v1, so the default is a same-origin relative base.
// NEXT_PUBLIC_API_URL still lets a deployment point the UI at a remote host.
export const API_URL = process.env.NEXT_PUBLIC_API_URL ?? "/api/v1";

export const APP_NAME = process.env.NEXT_PUBLIC_APP_NAME ?? "Milo Portal";
