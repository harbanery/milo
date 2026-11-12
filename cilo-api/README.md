# cilo-api

REST API for **Cilo**, an HR RAG chatbot. Golang + Fiber v2 + Gorm (PostgreSQL/pgvector) + Redis + Cloudinary + Gemini.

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
`cilo`, and ensures the bootstrap rows exist (admin user + the single
`system_settings` row; insert-only). The knowledge-base seed is taken out
(DROID.md fix-list): boot never modifies or deletes existing data — categories,
quick chats, FAQs, and documents are managed from the admin UI (ready-to-upload
one-page guides live in the repo's `docs/knowledge/`).

## Environment

| Variable | Default | Description |
|---|---|---|
| `APP_PORT` | `3081` | HTTP port |
| `APP_ENV` | `development` | `development` / `production` |
| `DATABASE_URL` | – | Prisma-style Postgres URL (`?schema=cilo&connection_limit=5` is normalized) |
| `REDIS_URL` | `redis://localhost:6379/0` | Cache, rate limit, ingest queue |
| `INGEST_WORKER_ENABLED` | `true` | Run the ingest worker loop inside cilo-api |
| `JWT_SECRET` | `change-me` | HS256 signing secret |
| `JWT_TTL_HOURS` | `24` | Token TTL |
| `SSO_DEV_MODE` | `true` | `true` = accept `{email,name,...}` payload; `false` = validate via `SSO_BASE_URL` |
| `SSO_BASE_URL` / `SSO_API_KEY` | empty | External SSO validation endpoint |
| `CLOUDINARY_URL` | – | `cloudinary://key:secret@cloud_name` |
| `GEMINI_API_KEY` | – | Gemini API key (LLM-1, generative) |
| `GEMINI_MODEL` | `gemini-flash-lite-latest` | Answer model (LLM-1) |
| `GEMINI_EMBEDDING_API_KEY` | empty | LLM-2 key (falls back to `GEMINI_API_KEY`) |
| `GEMINI_EMBEDDING_MODEL` | `gemini-embedding-001` | LLM-2, must output 768 dims |
| `ADMIN_EMAIL` | `admin@cilo.id` | Seed admin `users.sso_id` (role `ADMIN`) |
| `ADMIN_PASSWORD` | `Admin#1234` | Plain admin password (used when `ADMIN_PASSWORD_HASH` is empty) |
| `ADMIN_PASSWORD_HASH` | empty | Optional bcrypt hash; takes precedence over `ADMIN_PASSWORD` |
| `CORS_ORIGINS` | `http://localhost:3080,http://localhost:3082` | Allowed origins |

## Endpoints (prefix `/v1`)

Envelope: `{success, message, data, meta}`.

> Semua endpoint versi ini juga terdaftar under prefix `/api/v1` (URL pada
> spesifikasi DROID.md, mis. `POST /api/v1/chat/messages` untuk klien Flutter),
> dengan handler yang sama: `https://<host>/api/v1/...` ≡ `https://<host>/v1/...`.

**Public**

- `GET /health`, `GET /version`
- `POST /v1/auth/admin/login` — admin login (Redis rate limit 10 req / 15 min / IP)
- `POST /v1/auth/sso` — portal login (dev-mode upsert or external SSO validation)
- `GET /v1/portal/quick-chats`, `GET /v1/portal/contacts`, `GET /v1/portal/config`

**Admin (Bearer JWT, role admin)**

- `GET|POST /v1/admin/documents`, `GET|PUT|DELETE /v1/admin/documents/:id`, `POST /v1/admin/documents/:id/reindex`
- `GET|POST /v1/admin/faqs`, `GET|PUT|DELETE /v1/admin/faqs/:id`
- `GET /v1/admin/conversations`, `GET /v1/admin/conversations/:id`
- `GET /v1/admin/audit-logs`
- `GET|POST /v1/admin/categories`, `GET|PUT|DELETE /v1/admin/categories/:id`
- `GET|POST /v1/admin/quick-chats`, `PUT|DELETE /v1/admin/quick-chats/:id`
- `GET|POST /v1/admin/quick-chat-categories`, `PUT|DELETE /v1/admin/quick-chat-categories/:id`
- `GET|PUT /v1/admin/settings` — single `system_settings` row: `{threshold, timeout_seconds, page_size}`. The row is cached to Redis (`cache:system_settings`, no TTL; refreshed at boot and on every PUT) and injected into every request by the setting middleware: `page_size` is the sole rows-per-page source of all list endpoints (the `page_size` query param is gone), while chat reads `threshold`/`timeout_seconds` without hitting the DB per request.
- `GET /v1/admin/notifications`, `GET /v1/admin/notifications/unread-count`, `PUT /v1/admin/notifications/:id/read`, `PUT /v1/admin/notifications/read-all`
- `GET /v1/admin/worker` — embedded ingest worker counters
- `GET /v1/admin/dashboard`

**User (Bearer JWT, role user)**

- `GET /v1/auth/me`
- `POST /v1/chat/` (alias `POST /v1/chat/messages`) — RAG flow (answer cache 600s, pgvector search + keyword rescue, FAQ match, fallback contact card; exactly ONE citation per answered reply, unanswered fallbacks carry none). Responds with an ordered `bubbles[]` array (`text` | `quick_chats` | `contact`). A Gemini failure (502/timeout) degrades to the fallback error bubble instead of failing the request (DROID.md fix-list).
- `POST /v1/chat/feedback` — nilai jawaban BOT bermanfaat/tidak (DROID.md fix-list; agregat kepuasan tampil di dashboard admin)
- `GET /v1/chat/conversations`, `GET /v1/chat/conversations/:id`

**Mobile (Bearer external C-Office token or internal user token)**

- `GET /v1/mobile/welcome` — first call of a new conversation (greeting + intro + quick chats)
- `POST /v1/mobile/chat`, `GET /v1/mobile/conversations`, `GET /v1/mobile/conversations/:id`

## Docker

```bash
docker build -t cilo-api .
docker run -p 3081:3081 --env-file .env cilo-api
```
