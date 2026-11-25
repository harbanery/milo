# Cilo — Chatbot HR berbasis RAG

Monorepo berisi 3 aplikasi (worker ingest berjalan di dalam cilo-api sebagai proses background):

| Aplikasi        | Stack                        | Port | Keterangan                                                                                                                                                                                                                                                                                                                    |
| --------------- | ---------------------------- | ---- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **cilo-admin**  | Next.js 16 (**fullstack**)   | 3080 | Panel admin: Dashboard, Knowledge (Dokumen & FAQ), Percakapan, Master (Kategori & Chat Cepat + pintasan instan), Pengaturan + Audit Log, Notifikasi. Server Next.js-nya sendiri melayani API admin (`/api/v1`) dengan akses langsung PostgreSQL/Cloudinary/Redis.                                                             |
| **cilo-api**    | Golang (Fiber v2, Gorm, air) | 3081 | REST API: SSO karyawan, Chat/RAG (Gemini; reranker LLM-1 nyala default, replay jawaban terbukyi lintas user untuk pertanyaan yang sama), endpoint portal/mobile, cache + antrean Redis, **+ worker ingest background** (antrean Redis → unduh file Cloudinary → parse PPTX/PDF/TXT/DOCX/XLSX → chunking → embedding dokumen & FAQ → simpan ke Postgres + pgvector; statistik di-mirror ke Redis). Auto-migrate + seed saat boot. |
| **cilo-portal** | Next.js 16                   | 3082 | Portal karyawan: Chat, Sitasi, Kartu Kontak, Chat Cepat.                                                                                                                                                                                                                                                                      |

Dokumen penting:

- **[docs/SPEC.md](docs/SPEC.md)** — spesifikasi teknis lengkap (skema 14 tabel, kontrak API, alur RAG/bubbles, struktur folder).
- **[docs/REDIS.md](docs/REDIS.md)** — penjelasan teks kegunaan Redis di project ini (cache, antrean, status worker, rate-limit) dan perilaku saat Redis tidak tersedia.
- **[DEPLOY.md](DEPLOY.md)** — panduan deploy ke Dokploy (termasuk §7: melihat log aplikasi).
- **API docs** — Swagger UI di `http://localhost:3081/swagger` (spec: `GET /swagger.json`), koleksi Postman siap pakai di [cilo-api/docs/postman_collection.json](cilo-api/docs/postman_collection.json).

## Arsitektur

```
cilo-portal (3082) ── REST /v1 ──> cilo-api (3081) ─┬─ PostgreSQL + pgvector (schema "cilo")
        ▲                                 │         ├─ Redis (cache, rate-limit, antrean)
        │                                 │         ├─ Cloudinary (storage dokumen)
        │                                 ├─ Google Gemini (jawaban + embedding)
        │                                 └─ worker ingest (goroutine, antrean chatbot:worker:ingest)
        │
        └── chat/sitasi/kontak

cilo-admin (3080, fullstack Next.js)
   browser ── /api/v1 (route handlers) ─┬─ PostgreSQL (baca/tulis skema cilo)
                                        ├─ Cloudinary (upload/hapus dokumen)
                                        └─ Redis (LPUSH chatbot:worker:ingest, cache settings,
                                                  bump kb_version, baca mirror chatbot:worker:*)
```

## Menjalankan lokal

1. Infrastruktur (Postgres pgvector + Redis):

   ```bash
   docker compose up -d
   ```

2. `cilo-api` (terminal 1) — API + worker ingest dalam satu proses:

   ```bash
   cd cilo-api
   cp .env.example .env    # sesuaikan DATABASE_URL/REDIS_URL/GEMINI_API_KEY/CLOUDINARY_URL
   go run .                # atau: air
   ```

3. `cilo-admin` (terminal 2) — fullstack: server Next.js-nya sendiri melayani API admin:

   ```bash
   cd cilo-admin
   cp .env.example .env    # isi DATABASE_URL/REDIS_URL/CLOUDINARY_URL/JWT_SECRET/ADMIN_EMAIL
   npm install
   npm run dev             # http://localhost:3080
   ```

   `JWT_SECRET` dan `ADMIN_EMAIL` **harus sama** dengan cilo-api.

4. `cilo-portal` (terminal 3):

   ```bash
   cd cilo-portal
   cp .env.example .env.development.local
   npm install
   npm run dev             # http://localhost:3082
   ```

Admin awal di-seed dari `ADMIN_EMAIL` (default `admin@cilo.id`). Login admin
**tanpa password** dan dilayani cilo-admin sendiri (`POST /api/v1/auth/admin/login`)
— cukup email tersebut. Login portal memakai mode dev SSO (nama + email).

## Log & Monitoring (cilo-admin & cilo-portal)

Aktivitas kedua FE dicatat sebagai **satu baris JSON** ke stdout container
masing-masing — terlihat di tab **Logs** Dokploy (`docker logs` saat lokal):

- `"source":"client"` — panggilan axios dari browser (admin: `/api/v1/*`
  origin-sendiri; portal: semua panggilan ke cilo-api), dikirim berbatch ke
  `POST /api/v1/logs` lalu dicetak ulang di stdout; durasinya memuat
  round-trip jaringan.
- `"source":"server"` — cilo-admin: wrapper `guard()` di semua route `/api/v1/*`
  (method, path, status, durasi, `request_id`, IP, email admin; respons membawa
  header `x-request-id`). cilo-portal: hook `instrumentation.ts` →
  `onRequestError` untuk error server tak tertangani.

Kendali: `LOG_LEVEL` (`debug|info|warn|error|off`, default `info`, runtime) dan
`NEXT_PUBLIC_CLIENT_LOGS` (default `true`, build-time). Detail:
[docs/SPEC.md §8](docs/SPEC.md) dan [DEPLOY.md §7](DEPLOY.md).

## Mengisi knowledge base

1. Login ke cilo-admin → **Knowledge Base** → unggah dokumen (PPTX/PDF/TXT/DOCX/XLSX, maks 10 MB)
   atau tambahkan FAQ.
2. Worker (di dalam cilo-api) otomatis mengindeks: `PERLU_DIPROSES → DIPROSES → AKTIF` (atau `GAGAL`);
   progresnya terlihat di bel **Notifikasi** admin dan kartu "Worker Indeks" di dashboard.
3. Uji di portal — jawaban disertai chip **sumber/sitasi**.
