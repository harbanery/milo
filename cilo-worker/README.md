# cilo-worker

Background worker for the Cilo HR RAG chatbot (SPEC section 5). It consumes
ingest jobs from the Redis list `queue:ingest`, downloads the document
(Cloudinary secure URL, max 100 MB), extracts plain text (PDF / DOCX / XLSX /
TXT), splits it into ~1200-character chunks with 150-character overlap,
generates 768-dim Gemini embeddings (`text-embedding-004`, batches of ≤32) and
stores everything in PostgreSQL (schema `cilo`, pgvector).

## Queue contract

cilo-api pushes jobs with `LPUSH queue:ingest` as JSON strings; the worker
consumes them with `BRPOP queue:ingest 5`:

```json
{"document_id":"<uuid>","action":"ingest|reindex|delete"}
```

- `ingest` / `reindex` — download → parse → chunk → embed → insert
  `cilo.document_chunks` + `cilo.chunk_embeddings` → `index_status=indexed`.
- `delete` — remove the document's chunks (embeddings cascade).

Any error marks the document `index_status=failed` (with logs) and the loop
continues; the worker never crashes on a bad job.

## HTTP endpoints (net/http stdlib, default port 3083)

- `GET /health` → `{"status":"ok","processed":N,"failed":N,"last_job_at":...}`
- `GET /version` → `{"version":"1.0.0","service":"cilo-worker"}`

## Environment

See [.env.example](.env.example); key variables (SPEC section 1):

| Variable | Default | Notes |
|---|---|---|
| `APP_PORT` | `3083` | HTTP health/version port |
| `APP_ENV` | `development` | `production` switches logs to JSON |
| `DATABASE_URL` | — | Prisma-style DSN; `schema`/`connection_limit` stripped, `options=-c search_path=<schema>,public` appended |
| `REDIS_URL` | — | e.g. `redis://default:pass@host:6379/0` |
| `GEMINI_API_KEY` | — | Gemini API key for embeddings |
| `GEMINI_EMBEDDING_MODEL` | `text-embedding-004` | must output 768 dimensions |

## Run locally

```bash
# env vars must be exported (viper AutomaticEnv, env-only)
go mod download
go build -o cilo-worker .
./cilo-worker
```

Hot reload (optional): `air -c .air.toml`

## Docker

```bash
docker build -t cilo-worker .
docker run --rm -p 3083:3083 \
  -e DATABASE_URL="postgres://user:pass@host:5432/postgredevdb?schema=cilo&connection_limit=5" \
  -e REDIS_URL="redis://default:pass@host:6379/0" \
  -e GEMINI_API_KEY="..." \
  cilo-worker
```

## Notes / limitations

- The worker does **not** run migrations (`cilo-api` owns them); it only runs
  `CREATE SCHEMA IF NOT EXISTS` and tries `CREATE EXTENSION IF NOT EXISTS vector`
  at boot (warning + continue when pgvector is missing).
- Legacy `.doc` is not parseable → document marked failed with a clear log;
  legacy binary `.xls` is not supported by excelize → same treatment.
- Scanned/image-only PDFs yield no text → document marked failed.
