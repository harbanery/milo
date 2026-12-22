/** Small shared helpers (formatting, ids, class names). */

/** Join conditional class names (lightweight clsx replacement). */
export function cn(...classes: Array<string | false | null | undefined>): string {
  return classes.filter(Boolean).join(" ");
}

/** Generate a client-side id for optimistic messages. */
export function generateId(): string {
  if (typeof crypto !== "undefined" && "randomUUID" in crypto) {
    return crypto.randomUUID();
  }
  return `tmp-${Date.now()}-${Math.random().toString(36).slice(2, 10)}`;
}

/** "ARIF RACHMAN" -> "Arif" (title-cased first word, DROID.md greeting). */
export function firstName(name?: string | null): string {
  if (!name) return "";
  const first = name.trim().split(/\s+/)[0] ?? "";
  if (!first) return "";
  return first.charAt(0).toUpperCase() + first.slice(1).toLowerCase();
}

/** Initials for avatar bubbles: "Budi Santoso" -> "BS" */
export function initials(name?: string | null): string {
  if (!name) return "?";
  const parts = name.trim().split(/\s+/);
  const first = parts[0]?.charAt(0) ?? "?";
  const last = parts.length > 1 ? parts[parts.length - 1]?.charAt(0) : "";
  return `${first}${last}`.toUpperCase();
}

/** Format an ISO date in Indonesian, e.g. "9 Nov 2026, 14.05". */
export function formatTanggal(iso?: string | null): string {
  if (!iso) return "-";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "-";
  return new Intl.DateTimeFormat("id-ID", {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}

/** Relative time in Indonesian: "baru saja", "5 mnt lalu", "2 jam lalu", "3 hari lalu". */
export function formatRelativeTime(iso?: string | null): string {
  if (!iso) return "-";
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "-";
  const diffMs = Date.now() - date.getTime();
  const minutes = Math.floor(diffMs / 60_000);
  if (minutes < 1) return "baru saja";
  if (minutes < 60) return `${minutes} mnt lalu`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours} jam lalu`;
  const days = Math.floor(hours / 24);
  if (days < 7) return `${days} hari lalu`;
  return formatTanggal(iso);
}

/** Citation similarity score (0..1) as a percent label. */
export function formatScore(score: number): string {
  const percent = Math.round(Math.max(0, Math.min(1, score)) * 100);
  return `${percent}%`;
}
