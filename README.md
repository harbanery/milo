# Cilo — Chatbot HR berbasis RAG

Monorepo berisi 3 aplikasi (worker ingest berjalan di dalam cilo-api sebagai proses background):

| Aplikasi | Stack | Port | Keterangan |
|---|---|---|---|
| **cilo-admin** | Next.js 16 (**fullstack**) | 3080 | Panel admin: Dashboard, Knowledge (Dokumen & FAQ), Percakapan, Master (Kategori & Chat Cepat + pintasan instan), Pengaturan + Audit Log, Notifikasi. Server Next.js-nya sendiri melayani API admin (`/api/v1`) dengan akses langsung PostgreSQL/Cloudinary/Redis. |
| **cilo-api** | Golang (Fiber v2, Gorm, air) | 3081 | REST API: SSO karyawan, Chat/RAG (Gemini), endpoint portal/mobile, cache + antrean Redis, **+ worker ingest background** (antrean Redis → unduh file Cloudinary → parse PDF/DOCX/XLSX/TXT → chunking → embedding dokumen & FAQ → simpan ke Postgres + pgvector; statistik di-mirror ke Redis). Auto-migrate + seed saat boot. |
| **cilo-portal** | Next.js 16 | 3082 | Portal karyawan: Chat, Sitasi, Kartu Kontak, Chat Cepat. |

Dokumen penting:
- **[docs/SPEC.md](docs/SPEC.md)** — spesifikasi teknis lengkap (skema 14 tabel, kontrak API, alur RAG/bubbles, struktur folder).
- **[DEPLOY.md](DEPLOY.md)** — panduan deploy ke Dokploy.
- **API docs** — Swagger UI di `http://localhost:3081/swagger` (spec: `GET /swagger.json`), koleksi Postman siap pakai di [cilo-api/docs/postman_collection.json](cilo-api/docs/postman_collection.json).

## Arsitektur

```
cilo-portal (3082) ── REST /v1 ──> cilo-api (3081) ─┬─ PostgreSQL + pgvector (schema "cilo")
        ▲                                 │         ├─ Redis (cache, rate-limit, antrean)
        │                                 │         ├─ Cloudinary (storage dokumen)
        │                                 ├─ Google Gemini (jawaban + embedding)
        │                                 └─ worker ingest (goroutine, antrean queue:ingest)
        │
        └── chat/sitasi/kontak

cilo-admin (3080, fullstack Next.js)
   browser ── /api/v1 (route handlers) ─┬─ PostgreSQL (baca/tulis skema cilo)
                                        ├─ Cloudinary (upload/hapus dokumen)
                                        └─ Redis (LPUSH queue:ingest, cache settings,
                                                  bump kb_version, baca mirror cilo:worker:*)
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

## Mengisi knowledge base

1. Login ke cilo-admin → **Knowledge Base** → unggah dokumen (PDF/DOCX/XLSX/TXT, maks 10 MB)
   atau tambahkan FAQ.
2. Worker (di dalam cilo-api) otomatis mengindeks: `PERLU_DIPROSES → DIPROSES → AKTIF` (atau `GAGAL`);
   progresnya terlihat di bel **Notifikasi** admin dan kartu "Worker Indeks" di dashboard.
3. Uji di portal — jawaban disertai chip **sumber/sitasi**.
