# Cilo — Chatbot HR berbasis RAG

Monorepo berisi 4 aplikasi:

| Aplikasi | Stack | Port | Keterangan |
|---|---|---|---|
| **cilo-admin** | Next.js 16 (UI murni) | 3080 | Panel admin: Dashboard, Knowledge (Dokumen & FAQ), Percakapan, Master (Kategori & Chat Cepat + pintasan instan), Pengaturan + Audit Log, Notifikasi. Semua data via REST API. |
| **cilo-api** | Golang (Fiber v2, Gorm, air) | 3081 | REST API: Auth/SSO, Chat/RAG (Gemini), manajemen admin, upload Cloudinary, cache + antrean Redis. Auto-migrate + seed saat boot. |
| **cilo-portal** | Next.js 16 | 3082 | Portal karyawan: Chat, Sitasi, Kartu Kontak, Chat Cepat. |
| **cilo-worker** | Golang | 3083 | Worker ingest: antrean Redis → unduh file Cloudinary → parse PDF/DOCX/XLSX/TXT → chunking → embedding (Gemini) → simpan ke Postgres + pgvector. |

Dokumen penting:
- **[docs/SPEC.md](docs/SPEC.md)** — spesifikasi teknis lengkap (skema 15 tabel, kontrak API, alur RAG, struktur folder).
- **[DEPLOY.md](DEPLOY.md)** — panduan deploy ke Dokploy.

## Arsitektur

```
cilo-portal (3082) ─┐
                    ├─ REST /v1 ─> cilo-api (3081) ─┬─ PostgreSQL + pgvector (schema "cilo")
cilo-admin  (3080) ─┘        │                      ├─ Redis (cache, rate-limit, antrean)
                             │                      ├─ Cloudinary (storage dokumen)
   cilo-worker (3083) <──────┘ antrean ingest       └─ Google Gemini (jawaban + embedding)
```

## Menjalankan lokal

1. Infrastruktur (Postgres pgvector + Redis):

   ```bash
   docker compose up -d
   ```

2. `cilo-api` (terminal 1):

   ```bash
   cd cilo-api
   cp .env.example .env    # sesuaikan DATABASE_URL/REDIS_URL/GEMINI_API_KEY/CLOUDINARY_URL
   go run .                # atau: air
   ```

3. `cilo-worker` (terminal 2):

   ```bash
   cd cilo-worker
   cp .env.example .env    # DATABASE_URL/REDIS_URL/GEMINI_API_KEY
   go run .
   ```

4. `cilo-admin` (terminal 3):

   ```bash
   cd cilo-admin
   cp .env.example .env.development.local
   npm install
   npm run dev             # http://localhost:3080
   ```

5. `cilo-portal` (terminal 4):

   ```bash
   cd cilo-portal
   cp .env.example .env.development.local
   npm install
   npm run dev             # http://localhost:3082
   ```

Admin awal di-seed dari `ADMIN_EMAIL`/`ADMIN_PASSWORD` (default `admin@cilo.id` /
`Admin#1234` — ganti di env). Login portal memakai mode dev SSO (nama + email).

## Mengisi knowledge base

1. Login ke cilo-admin → **Knowledge Base** → unggah dokumen (PDF/DOCX/XLSX/TXT, maks 25 MB)
   atau tambahkan FAQ.
2. Worker otomatis mengindeks: `pending → processing → indexed`.
3. Uji di portal — jawaban disertai chip **sumber/sitasi**.
