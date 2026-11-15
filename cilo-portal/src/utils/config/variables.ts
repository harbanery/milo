/**
 * Environment variables and constants.
 * NEXT_PUBLIC_* values are injected at Docker build time (ARG), with local defaults.
 */
export const API_URL =
  process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:3081/v1";

export const APP_NAME = process.env.NEXT_PUBLIC_APP_NAME ?? "Cilo";

/** localStorage key for the persisted auth session (zustand persist). */
export const AUTH_STORAGE_KEY = "cilo-portal-auth";

/**
 * Loud API misconfiguration guard (DROID.md fix-list: "portal masih get api
 * local localhost:3081"). NEXT_PUBLIC_* tertanam di bundle JS saat BUILD:
 * bila bundle ter-build dengan default localhost lalu dibuka dari origin
 * publik, semua panggilan API mati (CORS loopback / ERR_CONNECTION_REFUSED)
 * dan console hanya menampilkan error browser yang criptic. Guard ini
 * mengubahnya jadi pesan yang langsung menyebut perbaikannya.
 * Dipanggil sekali dari lib/clientLogger.ts (client-side only).
 */
export function warnIfApiMisconfigured(): string | undefined {
  if (typeof window === "undefined") return undefined; // server render: skip
  const localHostnames = ["localhost", "127.0.0.1", "::1", "[::1]"];
  if (localHostnames.includes(window.location.hostname)) return undefined; // dev biasa
  if (!API_URL.includes("localhost")) return undefined; // sudah benar

  const hint =
    `[cilo-portal] KONFIGURASI API SALAH: halaman dibuka dari ${window.location.origin} ` +
    `tetapi bundle memanggil ${API_URL} (nilai ini tertanam saat build, restart tidak ` +
    `menggantinya). Set NEXT_PUBLIC_API_URL=https://<domain-cilo-api>/v1 sebelum build ` +
    `lalu REDEPLOY.`;
  console.error(hint);
  return hint;
}
