// Server-only environment access for the fullstack admin app (DROID.md:
// cilo-admin berfungsi fullstack — akses langsung PostgreSQL/Cloudinary/Redis).
// Every value is documented in .env.example; the defaults mirror cilo-api so
// a docker-compose network works out of the box.

/** PostgreSQL DSN, same DATABASE_URL the Go API uses. */
export const DATABASE_URL =
  process.env.DATABASE_URL ?? "postgresql://postgres:postgres@localhost:5432/cilo";

/** Redis connection URL shared with cilo-api (queue, cache, worker stats). */
export const REDIS_URL = process.env.REDIS_URL ?? "redis://localhost:6379/0";

/** Cloudinary URL (cloud://key:secret@cloud). Empty disables uploads. */
export const CLOUDINARY_URL = process.env.CLOUDINARY_URL ?? "";

/** Email of the (passwordless) admin account; must match cilo-api ADMIN_EMAIL. */
export const ADMIN_EMAIL = process.env.ADMIN_EMAIL ?? "admin@cilo.id";

/** HS256 secret shared with cilo-api so both stacks accept the same tokens. */
export const JWT_SECRET = process.env.JWT_SECRET ?? "change-me-in-production";

/** Admin token lifetime in hours. */
export const JWT_TTL_HOURS = Number(process.env.JWT_TTL_HOURS ?? 24);
