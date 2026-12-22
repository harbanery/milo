// Server-only environment access for the fullstack admin app (DROID.md:
// milo-portal berfungsi fullstack — akses langsung PostgreSQL/Cloudinary/Redis).
// Every value is documented in .env.example; the defaults mirror milo-api so
// a docker-compose network works out of the box.

/** PostgreSQL DSN, same DATABASE_URL the Go API uses. */
export const DATABASE_URL =
  process.env.DATABASE_URL ?? "postgresql://postgres:postgres@localhost:5432/milo";

/** Redis connection URL shared with milo-api (queue, cache, worker stats). */
export const REDIS_URL = process.env.REDIS_URL ?? "redis://localhost:6379/0";

/** Cloudinary URL (cloud://key:secret@cloud). Empty disables uploads. */
export const CLOUDINARY_URL = process.env.CLOUDINARY_URL ?? "";

// --- MinIO (DROID.md fix-list minio): fallback storage saat CLOUDINARY_URL
// kosong — bila keduanya terisi, Cloudinary yang dipakai. ---
/** MinIO endpoint "host:port" (S3-compatible). */
export const MINIO_ENDPOINT = process.env.MINIO_ENDPOINT ?? "";
/** MinIO access key. */
export const MINIO_ACCESS_KEY = process.env.MINIO_ACCESS_KEY ?? "";
/** MinIO secret key. */
export const MINIO_SECRET_KEY = process.env.MINIO_SECRET_KEY ?? "";
/** MinIO bucket untuk dokumen (dibuat manual di server MinIO). */
export const MINIO_BUCKET = process.env.MINIO_BUCKET ?? "";
/** Pakai TLS untuk endpoint MinIO (default false). */
export const MINIO_SSL = (process.env.MINIO_SSL ?? "false").toLowerCase() === "true";

/** Email of the (passwordless) admin account; must match milo-api ADMIN_EMAIL. */
export const ADMIN_EMAIL = process.env.ADMIN_EMAIL ?? "admin@milo.id";

/** HS256 secret shared with milo-api so both stacks accept the same tokens. */
export const JWT_SECRET = process.env.JWT_SECRET ?? "change-me-in-production";

/** Admin token lifetime in hours. */
export const JWT_TTL_HOURS = Number(process.env.JWT_TTL_HOURS ?? 24);
