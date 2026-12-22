# milo-api

REST API for **Milo**, an HR RAG chatbot. Golang + Fiber v2 + Gorm (PostgreSQL/pgvector) + Redis + Cloudinary/MinIO + Gemini.

Since the DROID.md fullstack split, **milo-portal is a fullstack Next.js app** that talks
to PostgreSQL/Cloudinary/Redis directly: every `/v1/admin/*` endpoint and the admin
login now live in milo-portal (`/api/v1/...`) and were removed from this service.
milo-api keeps the chat/RAG API, the portal/mobile endpoints, employee SSO, and the
embedded ingest worker (which also processes `faq_embed` jobs pushed by milo-portal —
every Gemini call stays here).

## Run (development)

```bash
cp .env.example .env       # adjust values
go mod tidy
air                        # hot reload (bin: ./tmp/main)
```

Without air: `go run .` — the server listens on `:3081` (`APP_PORT`).

On boot the service normalizes `DATABASE_URL`, runs `CREATE SCHEMA IF NOT EXISTS` +
`CREATE EXTENSION IF NOT EXISTS vector` (pgvector is **required**: boot stops with a
fatal error when it is unavailable), AutoMigrates the 14 DROID.md tables in schema
`milo`, and ensures the bootstrap rows exist (admin user + the single
`system_settings` row; insert-only). The knowledge-base seed is taken out
(DROID.md fix-list): boot never modifies or deletes existing data — categories,
quick chats, FAQs, and documents are managed from the admin UI (ready-to-upload
one-page guides live in the repo's `docs/knowledge/`).

## Environment

| Variable | Default | Description |
|---|---|---|
| `APP_PORT` | `3081` | HTTP port |
| `APP_ENV` | `development` | `development` / `production` |
| `DATABASE_URL` | – | Prisma-style Postgres URL (`?schema=milo&connection_limit=5` is normalized) |
| `REDIS_URL` | `redis://localhost:6379/0` | Cache, rate limit, ingest queue |
| `INGEST_WORKER_ENABLED` | `true` | Run the ingest worker loop inside milo-api |
| `JWT_SECRET` | `change-me` | HS256 signing secret |
| `JWT_TTL_HOURS` | `24` | Token TTL |
| `SSO_DEV_MODE` | `true` | `true` = accept `{email,name,...}` payload; `false` = validate via `SSO_BASE_URL` |
| `SSO_BASE_URL` / `SSO_API_KEY` | empty | External SSO validation endpoint |
| `CLOUDINARY_URL` | – | `cloudinary://key:secret@cloud_name` — active file storage when set |
| `MINIO_ENDPOINT` | – | S3-compatible MinIO endpoint `host:port` (fallback when `CLOUDINARY_URL` is empty) |
| `MINIO_ACCESS_KEY` / `MINIO_SECRET_KEY` | – | MinIO credentials |
| `MINIO_BUCKET` | – | MinIO bucket for document/chat-image objects |
| `MINIO_SSL` | `false` | Use TLS for the MinIO endpoint |
| `GEMINI_API_KEY` | – | Gemini API key (LLM-1, generative) |
| `GEMINI_MODEL` | `gemini-flash-lite-latest` | Answer model (LLM-1) |
| `GEMINI_EMBEDDING_API_KEY` | empty | LLM-2 key (falls back to `GEMINI_API_KEY`) |
| `GEMINI_EMBEDDING_MODEL` | `gemini-embedding-001` | LLM-2, must output 768 dims |
| `RAG_RERANK_ENABLED` | `false` | Optional LLM-1 reranker over the top-8 candidates (docs/score.md §3.4): higher precision, one extra Gemini call per question — measure first with `go run ./tools/ragdiag -golden` |
| `GEMINI_BASE_URL` | `https://generativelanguage.googleapis.com` | REST host for both LLMs; point at a proxy (e.g. `https://gemini-bypass.vercel.app`) when the region is blocked |
| `ADMIN_EMAIL` | `admin@milo.id` | Seeds the admin `users.sso_id` row (role `ADMIN`) that milo-portal's passwordless login resolves; must equal milo-portal's `ADMIN_EMAIL` |
| `CORS_ORIGINS` | `http://localhost:3082` | Allowed origins (only the portal still calls milo-api cross-origin; milo-portal serves its own API) |

## Endpoints (prefix `/v1`)

Envelope: `{success, message, data, meta}`.

> Semua endpoint versi ini juga terdaftar under prefix `/api/v1` (URL pada
> spesifikasi DROID.md, mis. `POST /api/v1/chat/messages` untuk klien Flutter),
> dengan handler yang sama: `https://<host>/api/v1/...` ≡ `https://<host>/v1/...`.

**Public**

- `GET /health`, `GET /version`
- `POST /v1/auth/sso` — portal login (dev-mode upsert or external SSO validation)
- `GET /v1/portal/quick-chats`, `GET /v1/portal/contacts`, `GET /v1/portal/config`

**Admin**

All admin features (documents, FAQs, categories, quick chats, settings, audit logs,
notifications, dashboard, conversations, worker status, and the passwordless admin
login) are served by the fullstack **milo-portal** app at `/api/v1/...` — see
`../milo-portal` and `../docs/SPEC.md`. The ingest worker still runs inside milo-api
and mirrors its counters to Redis (`chatbot:worker:processed|failed|last_job_at`,
heartbeat `chatbot:worker:heartbeat`) for the admin dashboard.

**User (Bearer JWT, role user)**

- `GET /v1/auth/me`
- `POST /v1/chat/` (alias `POST /v1/chat/messages`) — RAG flow (answer cache 600s, pgvector search + keyword rescue, FAQ match, fallback contact card; multi-source citations — FAQs and document chunks above the threshold are cited together, same-document chunks of one paragraph merge, unanswered fallbacks carry none). Responds with an ordered `bubbles[]` array (`text` | `quick_chats` | `contact`). A Gemini failure (502/timeout) degrades to the fallback error bubble instead of failing the request (DROID.md fix-list).
- `POST /v1/chat/feedback` — nilai jawaban BOT bermanfaat/tidak (DROID.md fix-list; agregat kepuasan tampil di dashboard admin)
- `GET /v1/chat/conversations`, `GET /v1/chat/conversations/:id`

**Mobile (Bearer external C-Office token or internal user token)**

- `GET /v1/mobile/welcome` — first call of a new conversation (greeting + intro + quick chats)
- `POST /v1/mobile/chat`, `GET /v1/mobile/conversations`, `GET /v1/mobile/conversations/:id`

## Docker

```bash
docker build -t milo-api .
docker run -p 3081:3081 --env-file .env milo-api
```
