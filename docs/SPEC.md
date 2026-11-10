# Cilo — Spesifikasi Teknis Bersama (Single Source of Truth)

Chatbot HR berbasis RAG. Tiga aplikasi dalam monorepo ini (worker ingest berjalan di dalam cilo-api sebagai proses background — DROID.md: "cilo-worker digabung ke cilo-api"):

| App | Stack | Port (dev & container) | Peran |
|---|---|---|---|
| cilo-admin | Next.js 16 (UI murni) | 3080 | Admin panel: Dashboard, Knowledge (Dokumen & FAQ), Percakapan, Master (Kategori & Chat Cepat), Pengaturan + Audit Log, Notifikasi |
| cilo-api | Golang (Fiber v2 + Gorm + air) | 3081 | REST API: Auth/SSO, Chat/RAG, manajemen admin, upload Cloudinary, cache Redis + **worker ingest background** (konsumen antrean Redis: unduh Cloudinary, parse PDF/DOCX/XLSX/TXT, chunking, embedding, simpan DB) |
| cilo-portal | Next.js 16 | 3082 | Portal karyawan: Chat, Sitasi, Kartu Kontak, Chat Cepat |

Aturan global: bahasa antarmuka **Indonesia**, kode & komentar **Inggris sederhana**. Semua app wajib lolos build tanpa error.

---

## 1. Environment Variables

### cilo-api (dibaca via viper, env-only)
```
APP_PORT=3081
APP_ENV=development            # development|production
DATABASE_URL=postgres://user:pass@host:5432/postgredevdb?schema=cilo&connection_limit=5
REDIS_URL=redis://default:pass@host:6379/0
INGEST_WORKER_ENABLED=true     # worker ingest background di dalam cilo-api (merged cilo-worker); false = matikan (mis. replika tambahan)
JWT_SECRET=change-me
JWT_TTL_HOURS=24
SSO_DEV_MODE=true              # true = terima payload SSO tanpa validasi eksternal (dev)
SSO_BASE_URL=                  # jika diisi & SSO_DEV_MODE=false, validasi token ke endpoint ini
SSO_API_KEY=
CLOUDINARY_URL=cloudinary://api_key:api_secret@cloud_name
GEMINI_API_KEY=                # LLM-1 (generatif)
GEMINI_MODEL=gemini-2.0-flash  # LLM-1 (generatif)
GEMINI_EMBEDDING_API_KEY=      # LLM-2 (embedding); kosong = pakai GEMINI_API_KEY
GEMINI_EMBEDDING_MODEL=text-embedding-004   # LLM-2; output 768 dimensi
ADMIN_EMAIL=admin@cilo.id      # seed admin awal
ADMIN_PASSWORD=Admin#1234      # seed admin awal
CORS_ORIGINS=http://localhost:3080,http://localhost:3082
```

Arsitektur **2 LLM** (DROID.md): LLM-2 (embedding) mengubah pertanyaan & chunk dokumen menjadi vektor dan **mencari** konteks relevan di pgvector; hasilnya menjadi konteks bagi LLM-1 (generatif Gemini Flash) yang **menjawab**. Kedua LLM dapat memakai model/kunci API berbeda (`GEMINI_API_KEY` vs `GEMINI_EMBEDDING_API_KEY`). Redis hanya dipakai cilo-api (API + worker ingest), frontend tidak.

Catatan DSN: `DATABASE_URL` bergaya Prisma (`?schema=cilo&connection_limit=5`). **Wajib** dinormalisasi sebelum dipakai Gorm/pgx: hapus parameter `schema` dan `connection_limit`, ambil nilai `schema` (default `cilo`), lalu tambahkan parameter `options=-c search_path=<schema>,public` (URL-encoded: `options=-c%20search_path%3Dcilo%2Cpublic`). Saat boot: `CREATE SCHEMA IF NOT EXISTS <schema>` dan `CREATE EXTENSION IF NOT EXISTS vector` (log warning jelas bila pgvector tidak tersedia, lalu lanjut tanpa vektor).

### cilo-admin (Next.js)
```
NEXT_PUBLIC_API_URL=http://localhost:3081/v1
NEXT_PUBLIC_APP_NAME=Cilo Admin
PORT=3080
```

### cilo-portal (Next.js)
```
NEXT_PUBLIC_API_URL=http://localhost:3081/v1
NEXT_PUBLIC_APP_NAME=Cilo
PORT=3082
```

`NEXT_PUBLIC_API_URL` di-inject saat build Docker (ARG). FE fallback default `http://localhost:3081/v1` via `src/utils/config/variables.ts`.

---

## 2. Skema Database — PostgreSQL + pgvector, schema `cilo`, 15 tabel

Nama tabel memakai prefix schema eksplisit di Gorm `TableName()` → `cilo.xxx`. Semua PK `id uuid default gen_random_uuid()` (aktifkan `pgcrypto` atau generate UUID di aplikasi). Timestamps `created_at`, `updated_at` timestamptz.

1. **cilo.admins** — id, email (unique), name, password_hash, role (string, default `superadmin`), last_login_at, created_at, updated_at
2. **cilo.users** — id, sso_id (unique), email (unique), nik varchar(64) index (identitas penanya dari token eksternal C-Office, DROID.md), name, department, position, is_active bool, last_seen_at, created_at, updated_at
3. **cilo.categories** — id, name, description, phone, status (`active`/`inactive`), created_at, updated_at. (Kategori berlaku ganda: kategori dokumen/FAQ + kartu kontak dengan nomor telepon.)
4. **cilo.documents** — id, category_id FK categories, title, description, version, file_name, file_url (secure_url Cloudinary), file_public_id, file_type (ekstensi), mime_type, file_size int64, chunk_count int, index_status (`pending`/`processing`/`indexed`/`failed`), indexed_at, created_by (uuid admin), created_at, updated_at
5. **cilo.document_chunks** — id, document_id FK documents (ON DELETE CASCADE), chunk_index int, content text, token_count int, created_at
6. **cilo.chunk_embeddings** — id, chunk_id FK document_chunks (CASCADE), document_id (CASCADE), embedding vector(768), created_at
7. **cilo.faqs** — id, category_id FK categories (SET NULL), question text, answer text, status, created_by, created_at, updated_at
8. **cilo.conversations** — id, user_id FK users, title, category (string nullable), message_count int, status (`open`/`closed`), last_message_at, created_at, updated_at
9. **cilo.messages** — id, conversation_id FK conversations (CASCADE), role (`user`/`assistant`), content text, answered bool (untuk pesan user: apakah terjawab; untuk assistant: flag kualitas), source varchar(20) — untuk pesan assistant: `shortcut`|`cache`|`faq`|`rag`|`fallback` (DROID.md), created_at
10. **cilo.citations** — id, message_id FK messages (CASCADE), conversation_id, source_type (`document`/`faq`), source_id uuid, title, snippet text, url, score float64, created_at
11. **cilo.audit_logs** — id, admin_id (nullable), user_id (nullable), action (mis. `create_document`), module (`documents`,`faqs`,`categories`,`quick_chats`,`settings`,`auth`), target_id, detail jsonb, ip, status (`success`/`failed`), created_at
12. **cilo.quick_chats** — id, label, prompt text, shortcut varchar(40) unik opsional (diawali `/`, lowercase; dipakai sebagai perintah balasan instan, DROID.md flowchart A.2), answer text (templat balasan instan; wajib bila shortcut diisi), usage_count bigint (naik tiap pintasan dipakai), sort_order int, status, created_at, updated_at
13. **cilo.settings** — id, key (unique), value text, value_type (`string`/`number`/`boolean`), updated_by, updated_at. Kunci wajib tersedia (seed): `app_name=Cilo`, `app_description`, `timezone=Asia/Jakarta`, `answer_threshold=55` (persen 0–100), `response_timeout=30` (detik), `log_unanswered=true`, `quality_alert=true`, `welcome_greeting=Halo, {first_name}! 👋`, `welcome_intro=Aku Cilo, asisten kepegawaianmu. Ada yang bisa aku bantu seputar kepegawaian hari ini? Kamu juga bisa kirim foto atau dokumen ya! 😊` (dua terakhir: pesan pembuka percakapan baru, DROID.md; placeholder `{first_name}`/`{name}` dirender dari nama user login)
14. **cilo.feedbacks** — id, message_id FK messages (CASCADE), conversation_id, rating (`up`/`down`), comment, created_at
15. **cilo.notifications** — id, type (`index_done`/`index_failed`/`system`), title, body, entity_type, entity_id uuid nullable, is_read bool (default false), created_at. Ditulis worker setelah job indeks selesai/gagal; ditampilkan di bel notifikasi web admin (DROID.md menu 5)

Seed awal (idempoten saat boot cilo-api): admin dari `ADMIN_EMAIL`/`ADMIN_PASSWORD` (bcrypt cost 10), settings default, 4 kategori (HRD `021-5551`, IT Helpdesk `021-5552`, Payroll `021-5553`, Fasilitas `021-5554`), 5 quick chats prompt (label+prompt Indonesia, mis. "Aturan cuti tahunan" / "Bagaimana aturan cuti tahunan di perusahaan?") + 2 quick chat pintasan instan (`/salam`, `/kontak` beserta templat balasannya).

---

## 3. Kontrak API (cilo-api, prefix `/v1`)

Envelop respons (helper): `{ "success": true, "message": "ok", "data": <payload>, "meta": <optional> }`. Error: HTTP non-2xx dengan body sama, `data:null`. Pagination query `page` (1-based) & `page_size` (default 10) → `meta: {page, page_size, total, total_pages}`.

### Health
- `GET /health` → `{status:"ok"}` ; `GET /version` → `{version:"1.0.0", service:"cilo-api"}`

### Auth
- `POST /v1/auth/admin/login` `{email,password}` → `{token, admin:{id,name,email,role}}`. Rate limit via Redis: 10 percobaan / 15 menit / IP. Gagal login → audit_logs `auth` status failed.
- `GET /v1/auth/admin/me` (Bearer, role admin) → `{admin}`
- `POST /v1/auth/sso` (portal) body `{sso_token}` atau dev-mode `{email,name,department,position}`. Jika `SSO_DEV_MODE=true`: upsert user by email (sso_id = email), issue token. Jika false: validasi `sso_token` dengan GET `SSO_BASE_URL` + header `Authorization: Bearer SSO_API_KEY` (map field `sub|email|name`); gagal → 401. → `{token, user}`
- `GET /v1/auth/me` (Bearer, role user) → `{user}`

JWT HS256 claims: `sub` (uuid), `role` (`admin`/`user`), `email`, `name`, `exp`. Middleware: `AdminAuth` & `UserAuth` (cek role) di `middleware/auth.middleware.go`.

### Admin (semua butuh AdminAuth, semua aksi tulis menulis audit_logs)
- Documents:
  - `GET /v1/admin/documents?search=&category_id=&status=&page=&page_size=` → list + meta
  - `POST /v1/admin/documents` **multipart**: `file` + fields `title,category_id,version,description` → upload Cloudinary folder `cilo/documents` (resource_type auto, max 25MB, ekstensi diperbolehkan pdf/doc/docx/xls/xlsx/txt) → insert document `index_status=pending` → `LPUSH queue:ingest {"document_id":"<uuid>","action":"ingest"}` → 201 `{document}`
  - `GET/PUT/DELETE /v1/admin/documents/:id` (PUT tanpa file; DELETE menghapus chunks+embeddings via CASCADE + hapus aset Cloudinary `file_public_id`)
  - `POST /v1/admin/documents/:id/reindex` → hapus chunks lama, status `pending`, push job ulang
- FAQs: `GET/POST /v1/admin/faqs` (+search), `GET/PUT/DELETE /v1/admin/faqs/:id`
- Conversations: `GET /v1/admin/conversations?search=&page=`, `GET /v1/admin/conversations/:id` → `{conversation, messages:[{...message, citations:[]}]}`
- Audit: `GET /v1/admin/audit-logs?module=&action=&status=&start=&end=&page=`
- Categories: `GET/POST /v1/admin/categories`, `GET/PUT/DELETE /v1/admin/categories/:id` (default category atau category w/ dokumen tidak boleh dihapus → 409)
- Quick chats: `GET/POST /v1/admin/quick-chats` (payload: label, prompt, shortcut opsional `/xxx`, answer wajib bila shortcut diisi, sort_order, status), `PUT/DELETE /v1/admin/quick-chats/:id`
- Settings: `GET /v1/admin/settings` → array; `PUT /v1/admin/settings` body `{settings:[{key,value}]}` (validasi tipe)
- Notifications (DROID.md menu 5): `GET /v1/admin/notifications?unread=1&page=&page_size=` → `{notifications:[], meta}`, `GET /v1/admin/notifications/unread-count` → `{unread}`, `PUT /v1/admin/notifications/:id/read`, `PUT /v1/admin/notifications/read-all`
- Worker ingest: `GET /v1/admin/worker` → `{processed, failed, last_job_at}` (statistik worker background yang menyatu di cilo-api)
- Dashboard: `GET /v1/admin/dashboard` → `{total_conversations, answered, unanswered, cache_hits, shortcut_answers, fallback_answers, active_documents, inactive_documents, total_faqs, active_faqs, total_users, recent_questions:[{id,question,category,time,answered}], daily_stats:[{date,total_conversations,total_messages}]}` (7 hari terakhir). Cache Redis 60 detik.

### Portal (UserAuth)
- `POST /v1/chat` `{conversation_id?, message}` → membuat/melanjutkan conversation (title = 40 karakter pertama pesan pertama; category diisi hasil klasifikasi bebas/kosong), simpan message user, jalankan RAG (bagian 4), balas:
  `{conversation_id, message_id, answer, answered, citations:[{source_type,title,snippet,url,score}]}`
- `GET /v1/chat/conversations` → riwayat user (id,title,last_message_at,message_count)
- `GET /v1/chat/conversations/:id` → `{conversation, messages:[{...message, citations:[], feedback:null|up|down}]}`
- `POST /v1/chat/feedback` `{message_id, rating}` (up/down)
- `GET /v1/portal/welcome` → `{greeting, intro, quick_chats}` — pesan pembuka percakapan baru (DROID.md): teks sapaan/intro dari settings `welcome_greeting`/`welcome_intro` dengan placeholder `{first_name}`/`{name}` dirender dari user login, plus daftar quick chat aktif (urut sort_order)
- `GET /v1/portal/quick-chats` → aktif, urut sort_order (tanpa auth, untuk layar login)
- `GET /v1/portal/contacts` → kategori status=active (id,name,description,phone) (tanpa auth)
- `GET /v1/portal/config` → `{app_name, app_description}` (tanpa auth)

CORS allow origins dari `CORS_ORIGINS`.

### Mobile (MobileAuth — path untuk aplikasi Flutter, DROID.md)
Middleware `MobileAuth` mengikuti pola coffice-chatbot (smart JWT):
1. **Token eksternal C-Office didahulukan, TANPA verifikasi signature** — payload body `{fullname, email, nik, userRole}` (juga menerima bentuk nested `{"data": {...}}` ala coffice-chatbot); `nik` wajib tidak kosong. Identitas dipetakan ke baris `cilo.users`: cari by `nik` → by `email` → buat baru saat pertama kali (sso_id `c-office:<nik>`), lalu refresh nama/email bila berubah.
2. **Fallback token internal** (HS256 terverifikasi, role `user`) — token hasil `POST /v1/auth/sso`, sehingga portal web bisa memanggil endpoint yang sama.

Endpoint (handler sama dengan portal, identitas dari `resolveRequester`):
- `GET /v1/mobile/welcome` — **endpoint pertama** saat percakapan baru dimulai (DROID.md): `{greeting, intro, quick_chats}`. Nama disapa dari `fullname` token: nama depan title-case ("ARIF RACHMAN" → "Halo, Arif! 👋"), teks dari settings `welcome_greeting`/`welcome_intro`, disediakan oleh BE (bukan perintah `/salam`). Urutan tampil di klien: greeting → loading sedikit → intro → loading → quick chats.
- `POST /v1/mobile/chat` `{conversation_id?, message}` → sama dengan `POST /v1/chat` (alur RAG bagian 4)
- `GET /v1/mobile/conversations` / `GET /v1/mobile/conversations/:id` → riwayat + transkrip user
- `POST /v1/mobile/feedback` `{message_id, rating}` (up/down)

### Dokumentasi API (Swagger & Postman, DROID.md)
- `GET /swagger` — Swagger UI (HTML ringan, asset dari CDN unpkg)
- `GET /swagger.json` — spesifikasi OpenAPI 3.0.3 lengkap (semua endpoint + schemas), di-serve dari `cilo-api/docs/openapi.json` via `//go:embed`
- `cilo-api/docs/postman_collection.json` — koleksi Postman siap pakai: variabel `base_url`/`admin_token`/`user_token`/`admin_email`/`admin_password`; test script pada Login Admin & Login SSO otomatis menyimpan token ke variabel

---

## 4. Alur RAG (cilo-api `POST /v1/chat`)

1. **Pintasan chat cepat** (DROID.md flowchart A.2): bila pesan persis sama dengan `shortcut` quick chat aktif (mis. `/salam`) → balas INSTAN dengan `answer` (templat), tandai pesan `source=shortcut`, naikkan `usage_count`, selesai (tanpa cache/RAG/LLM).
2. Cek cache Redis `chat:ans:<sha256(message trim+lower)>` TTL 600s → jika ada, pakai jawaban cached (tetap simpan messages & citations; pesan assistant ditandai `source=cache`).
3. Embed pertanyaan via Gemini `text-embedding-004` taskType `RETRIEVAL_QUERY`.
3. Vector search (pgvector, operator `<=>`):
   ```sql
   SELECT c.id, c.document_id, c.chunk_index, c.content,
          1 - (e.embedding <=> $1) AS score
   FROM cilo.document_chunks c
   JOIN cilo.chunk_embeddings e ON e.chunk_id = c.id
   JOIN cilo.documents d ON d.id = c.document_id
   WHERE d.index_status = 'indexed'
   ORDER BY e.embedding <=> $1
   LIMIT 6
   ```
4. FAQ keyword match: `status='active' AND (question ILIKE %msg% OR answer ILIKE %msg%)` LIMIT 3 (score 0.9).
5. Threshold: baca setting `answer_threshold` (default 55). Jika tidak ada konteks ≥ threshold dan tidak ada FAQ: `answered=false`, pesan `source=fallback`. Respons membawa **payload fallback terstruktur** (DROID.md bubble): `fallback: {apology, quick_chat_hint, contact_hint, quick_chats, contact}` —
   - (1) `apology` mengutip pertanyaan user: `Mohon maaf ya, Bpk. 🙏 Data atau informasi mengenai "yaiya" saat ini belum tersedia di sistem basis data Cilo.`
   - (2) `quick_chat_hint` bertemplat `Kamu bisa coba tanyakan seputar {quick_chats}! 😊` — placeholder `{quick_chats}` diganti **data-data Quick Chat** (label aktual sebagai link), BUKAN tulisan literal "Quick Chat"
   - (3) bagian "Fitur Quick Chat" (header + chips) dirender DI LUAR bubble (seperti chip sitasi), data dari `quick_chats`
   - (4) `contact_hint`: `Jika informasi yang Anda cari memerlukan konfirmasi khusus dari bagian Human Capital, Anda dapat langsung mengajukan tiket ke tim SDM` + tombol Kontak; kategori HRD turut dilampirkan sebagai citation `source_type:"contact"`.
   Field `answer` memuat keempat bagian sebagai teks biasa (dipisah baris kosong, placeholder sudah diganti label) untuk klien sederhana/transkrip.
6. Prompt ke Gemini (`GEMINI_MODEL`): system instruction — asisten HR internal bernama Cilo, jawab ringkas & sopan dalam Bahasa Indonesia, gunakan HANYA konteks berikut, sebut nomor sumber `[1]`, jika tidak cukup katakan tidak yakin. Konteks: potongan dokumen `[Sumber 1] judul (hal/chunk) ...` + FAQ `[Sumber 2] FAQ: ...`. temperature 0.2, maxOutputTokens 1024. Timeout sesuai setting `response_timeout`. Pesan assistant ditandai `source=rag` bila ada chunk dokumen yang lolos threshold, atau `source=faq` bila hanya FAQ yang cocok.
7. Simpan assistant message (content jawaban, answered flag, source), insert citations (top hasil yang benar-benar dipakai / semua hasil ≥ threshold), update conversation (message_count, last_message_at, category), simpan cache Redis.
8. Jawaban Gemini dipanggil via REST `POST https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent?key=...` (net/http, struct request/response tidak dinamis). Embedding `POST .../models/text-embedding-004:embedContent` (response `embedding.values`, len 768) dan `:batchEmbedContents` untuk batch.

---

## 5. Worker Ingest (proses background di dalam cilo-api)

Berjalan sebagai goroutine di dalam cilo-api (DROID.md: cilo-worker digabung, tidak dipisah); dimatikan lewat `INGEST_WORKER_ENABLED=false`. Statistiknya: `GET /v1/admin/worker` (AdminAuth) → `{processed, failed, last_job_at}`. Shutdown: `SIGTERM` → HTTP server berhenti menerima → loop berhenti setelah job yang sedang berjalan selesai.

- Loop: `BRPOP queue:ingest 5s`; job `{"document_id","action"}` action `ingest`|`reindex`|`delete`.
- `ingest`: set document `processing` → unduh `file_url` via net/http (max 100MB) → parse per ekstensi/mime:
  - `pdf`: github.com/ledongthuc/pdf (gabung teks per halaman, catat nomor halaman)
  - `docx`: archive/zip + `word/document.xml`, ambil teks node `<w:t>`, pemisah paragraf `</w:p>`
  - `xlsx`/`xls`: github.com/xuri/excelize/v2, semua sheet, sel per baris digabung " | ", baris per "\n"
  - `txt`: langsung
- Chunking: pecah per paragraf, akumulasi ±1200 karakter, overlap 150 karakter dari ekor chunk sebelumnya.
- Notifikasi: setelah job indeks selesai/gagal, worker menulis baris `cilo.notifications` (`index_done`/`index_failed`) agar muncul di bel notifikasi web admin (kegagalan menulis notifikasi tidak menggagalkan job).
- Embedding batch (≤32 teks per request `batchEmbedContents`), simpan `document_chunks` + `chunk_embeddings` (pgvector.NewVector), lalu document `index_status=indexed`, `chunk_count`, `indexed_at`. Error → `failed` + log.
- `delete`: hapus chunks/embeddings (dan document bila ada).

---

## 6. Struktur Proyek

### cilo-api (Gaya c-access; worker ingest menyatu di dalamnya)
```
cilo-api/
├── app/
│   ├── auth/          auth.handler.go, auth.model.go, auth.repository.go, auth.usecase.go
│   ├── chat/          (RAG, feedback, riwayat)
│   ├── document/      (upload Cloudinary + CRUD + reindex + enqueue)
│   ├── faq/
│   ├── conversation/  (admin list/detail)
│   ├── category/
│   ├── quickchat/
│   ├── setting/
│   ├── audit/
│   ├── ingest/        ingest.go (pipeline), loop.go (BRPOP queue:ingest), ingest.handler.go (GET /v1/admin/worker)
│   ├── notification/
│   └── dashboard/
├── config/            app.go (Bootstrap DI), fiber.go, gorm.go, redis.go, viper.go, logrus.go, validator.go
├── entity/            satu file per tabel (admin.entity.go dst.), TableName() "cilo.xxx"
├── helper/            response.go, jwt.go, pagination.go, cloudinary.go, gemini.go (2 LLM + EmbedBatch), dsn.go (normalisasi DATABASE_URL), chunk.go, download.go, parser_{pdf,docx,xlsx,txt}.go (ingest)
├── middleware/        auth.middleware.go (AdminAuth/UserAuth), cors.go, error.go
├── route/route.go     RouteConfig.Setup() persis gaya c-access
├── docs/              openapi.json (spec OpenAPI 3.0.3, di-embed), docs.go (//go:embed + SwaggerUIPage), postman_collection.json
├── air/.air.toml → taruh .air.toml di root
├── main.go            NewViper→NewLogger→NewDatabase→NewRedis→(fiber)→Bootstrap(API+worker ingest)→Listen(:3081)→graceful shutdown (SIGTERM)
├── Dockerfile, .dockerignore, .env.example, go.mod/go.sum
```
Module: `github.com/cilo-chatbot/cilo-api`. Deps: fiber/v2 v2.52.x, gorm + driver/postgres, pgvector/pgvector-go, redis/go-redis/v9, viper, logrus, validator/v10, golang-jwt/v5, google/uuid, cloudinary/cloudinary-go/v2, ledongthuc/pdf + xuri/excelize/v2 (parser ingest). Go directive: 1.26.0.

### cilo-admin / cilo-portal (Gaya savings-goal-tracker, axios + zustand, TANPA Prisma)
```
src/
├── app/                      # HANYA routing/layout/page
│   ├── (auth)/login/page.tsx         # setipis mungkin → render section
│   ├── (panel)/.../page.tsx + section/   # admin: layout shell + tiap halaman punya folder section/
│   ├── layout.tsx, globals.css, favicon.ico
├── components/ui/            # primitif global: Button, Input, Modal, Table, Badge, Spinner, EmptyState, Pagination
├── features/
│   ├── auth/components/ui/LoginView
│   ├── web/                  # shell: components/layout (Sidebar, Header), hooks/useSession (zustand persist), utils/menu
│   ├── dashboard|knowledge|conversations|master|settings|chat|contacts/  # per app
│   │   └── components/ui/XxxView + XxxSection
├── lib/http.ts               # axios instance + interceptor (attach Bearer, unwrap data, redirect 401→/login)
├── services/                 # auth.ts, documents.ts, faqs.ts, ... (satu file per domain, return hasil .data.data)
├── types/                    # tipe lintas-feature (meniru kontrak API)
├── utils/config/variables.ts # env & konstanta (API_URL, APP_NAME)
│   └── helpers/index.ts      # formatTanggal, formatBytes, dll.
└── (portal) store/chat.ts    # zustand: percakapan aktif, pesan, loading
```
- Routing client: `useRouter` dari `next/navigation`. Gambar remote (Cloudinary) pakai `<img>` biasa, BUKAN `next/image`.
- State auth: zustand `persist` (localStorage `cilo-admin-auth` / `cilo-portal-auth`) — token + profil; guard di layout shell (redirect `/login` bila kosong).
- next.config.ts MINIMAL (tanpa `cacheComponents`, tanpa `reactCompiler`):
  ```ts
  import type { NextConfig } from "next";
  const nextConfig: NextConfig = {
    output: "standalone",
    turbopack: { rules: { "*.css": { loaders: ["@tailwindcss/turbopack"], as: "*.css" } } },
  };
  export default nextConfig;
  ```
- package.json scripts: `"dev": "next dev -p 3080"` (admin) / `-p 3082` (portal), `build`, `start: "next start -p %PORT%"`? — gunakan `next start` polos; port di Docker via `ENV PORT`.
- Desain: palet navy `#1E3A8A` + aksen indigo→violet (`indigo-500`→`violet-600`), latar `slate-50`, kartu `rounded-2xl border-slate-200 shadow-sm`, font Geist (sudah ada di layout). Tanpa antd.
- Deps tambahan: `axios`, `zustand`, `lucide-react`.
- Next 16: `params`/`searchParams` adalah Promise — hindari keduanya (pakai client hooks); TIDAK ada `middleware.ts` (tidak diperlukan di sini).

---

## 7. Docker (target: Dokploy 0.29.14)

### Go (cilo-api)
```dockerfile
FROM golang:1.26-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /cilo-api .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
WORKDIR /app
COPY --from=build /cilo-api /app/cilo-api
EXPOSE 3081
ENTRYPOINT ["/app/cilo-api"]
```

### Next.js (cilo-admin, cilo-portal)
```dockerfile
FROM node:22-alpine AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci

FROM node:22-alpine AS build
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY . .
ARG NEXT_PUBLIC_API_URL=http://localhost:3081/v1
ARG NEXT_PUBLIC_APP_NAME="Cilo Admin"
ENV NEXT_PUBLIC_API_URL=$NEXT_PUBLIC_API_URL NEXT_PUBLIC_APP_NAME=$NEXT_PUBLIC_APP_NAME
RUN npm run build

FROM node:22-alpine AS runner
WORKDIR /app
ENV NODE_ENV=production PORT=3080 HOSTNAME=0.0.0.0
COPY --from=build /app/.next/standalone ./
COPY --from=build /app/.next/static ./.next/static
COPY --from=build /app/public ./public
EXPOSE 3080
CMD ["node", "server.js"]
```
(portal: PORT=3082; admin EXPOSE 3080. `public/` wajib ada — buat `public/` berisi `.gitkeep` bila kosong.)

---

## 8. Verifikasi (WAJIB sebelum selesai)

- cilo-api: `go build ./...`, `go vet ./...`, dan `go test ./...` lolos tanpa error.
- cilo-admin & cilo-portal: `npm run build` lolos tanpa error (TypeScript & ESLast strict).
- Tidak ada import tak terpakai, tidak ada `any` liar di FE, tidak ada placeholder TODO pada jalur utama.
