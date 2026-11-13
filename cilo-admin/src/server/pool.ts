import { Pool, types, type QueryResult, type QueryResultRow } from "pg";

import { DATABASE_URL } from "./env";

// Parse bigint (OID 20) as a JS number so audit_logs.id serializes the same
// way the Go API marshaled int64 (json number).
types.setTypeParser(20, (value) => Number.parseInt(value, 10));

// Singleton pg pool shared by every route handler (Next.js dev hot-reload
// would otherwise leak one pool per module instance).
declare global {
  var __ciloPgPool: Pool | undefined;
}

export const pool: Pool =
  global.__ciloPgPool ??
  new Pool({
    connectionString: DATABASE_URL,
    max: 10,
    idleTimeoutMillis: 30_000,
    connectionTimeoutMillis: 5_000,
  });

// A failed client release must never take the process down.
pool.on("error", (err) => {
  console.error("[pg] idle client error:", err.message);
});

global.__ciloPgPool = pool;

/** query() with parameterized values; rows typed by the caller. */
export function query<T extends QueryResultRow = QueryResultRow>(
  text: string,
  values: readonly unknown[] = []
): Promise<QueryResult<T>> {
  return pool.query<T>(text, values as unknown[]);
}
