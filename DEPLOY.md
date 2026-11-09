# Panduan Deploy Cilo ke Dokploy (v0.29.14)

Monorepo ini berisi 4 aplikasi yang masing-masing punya `Dockerfile` sendiri:

| Aplikasi | Build Path | Port container | Tipe |
|---|---|---|---|
| cilo-admin | `cilo-admin` | 3080 | Next.js (standalone) |
| cilo-api | `cilo-api` | 3081 | Golang binary |
| cilo-portal | `cilo-portal` | 3082 | Next.js (standalone) |
| cilo-worker | `cilo-worker` | 3083 | Golang binary (worker + health server) |

---

## 0. Prasyarat

- Akun Dokploy aktif di VPS (Sumopod) dengan akses admin.
- Monorepo ini sudah di-push ke Git (GitHub/GitLab/Gitea) dan terhubung ke Dokploy
  (Settings → Git Providers).
- Satu database **PostgreSQL dengan ekstensi pgvector** yang bisa diakses dari VPS
  (mis. database yang sudah kamu punya, atau lihat langkah 1a).
- Satu instance **Redis**.
- Akun Cloudinary (dapat `CLOUDINARY_URL`) dan API key Google AI Studio / Google Cloud
  untuk Gemini (dapat `GEMINI_API_KEY`).

> Catatan penting: `cilo-api` menjalankan migrasi (AutoMigrate) + seed otomatis saat
> boot: membuat schema `cilo`, 14 tabel, admin awal, settings, kategori, dan quick chat.
> Pastikan akun DB punya hak `CREATE` pada database.

---

## 1. Siapkan Database & Redis

### 1a. PostgreSQL + pgvector

Gunakan salah satu:

**Opsi A — Database yang sudah ada** (URL-mu berakhiran `/postgredevdb`):
pastikan ekstensi `vector` tersedia. cilo-api akan menjalankan
`CREATE EXTENSION IF NOT EXISTS vector` otomatis; jika gagal, jalankan manual:
```sql
CREATE EXTENSION IF NOT EXISTS vector;
```

**Opsi B — Buat baru di Dokploy**: template Postgres bawaan Dokploy TIDAK
menyertakan pgvector, jadi deploy sebagai **Docker service** dari image:
```
pgvector/pgvector:pg16
```
- Resources → My Services → Create (Docker Image) → image di atas.
- Environment: `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB=postgredevdb`.
- Mount volume persisten di `/var/lib/postgresql/data`.
- Expose internal only (tidak perlu domain publik).

### 1b. Redis

Resources → Databases → **Redis** (template bawaan cukup).
Simpan URL koneksi bentuk `redis://default:<password>@<host>:6379/0`.

---

## 2. Buat Project di Dokploy

Projects → Create Project → nama: `cilo`. Semua 4 aplikasi ditaruh di project ini
agar mudah dikelola dan saling terhubung via jaringan internal.

---

## 3. Deploy cilo-api (dilakukan lebih dulu)

1. Di project `cilo` → Create Service → **Application**.
2. Tipe build: **Dockerfile**, pilih repo Git.
3. **Build Path**: `cilo-api`
4. **Port**: `3081`
5. **Environment Variables** (sesuaikan nilainya):

```env
APP_PORT=3081
APP_ENV=production
DATABASE_URL=postgres://user:pass@host:5432/postgredevdb?schema=cilo&connection_limit=5
REDIS_URL=redis://default:password@host:6379/0
JWT_SECRET=<random-string-panjang>
JWT_TTL_HOURS=24
SSO_DEV_MODE=true
SSO_BASE_URL=
SSO_API_KEY=
CLOUDINARY_URL=cloudinary://<api_key>:<api_secret>@<cloud_name>
GEMINI_API_KEY=<api-key-google>              # LLM-1 (generatif, menjawab)
GEMINI_MODEL=gemini-2.0-flash
GEMINI_EMBEDDING_API_KEY=                    # LLM-2 (embedding, mencari); kosong = pakai GEMINI_API_KEY
GEMINI_EMBEDDING_MODEL=text-embedding-004
ADMIN_EMAIL=admin@cilo.id
ADMIN_PASSWORD=<password-admin-awal>
CORS_ORIGINS=https://admin.domainmu.com,https://portal.domainmu.com
```

6. (Opsional) Healthcheck: path `/health`.
7. Deploy. Cek log: harus muncul migrasi + seed tanpa error.
8. **Domains**: tambahkan domain, mis. `api.domainmu.com` → port 3081.
   Catat URL ini (`https://api.domainmu.com`) — dipakai kedua frontend.

Login admin awal: email `ADMIN_EMAIL` + password `ADMIN_PASSWORD` di
`https://admin.domainmu.com` — **segera ganti password** lewat pengaturan database/env.

---

## 4. Deploy cilo-worker

Sama seperti di atas:
- Build Path: `cilo-worker`, Port `3083`, tipe Dockerfile.
- Environment: `APP_PORT=3083`, `APP_ENV=production`, `DATABASE_URL`, `REDIS_URL`,
  `GEMINI_API_KEY` (fallback), `GEMINI_EMBEDDING_API_KEY` (opsional, kunci khusus LLM-2),
  `GEMINI_EMBEDDING_MODEL=text-embedding-004`
  (worker tidak butuh JWT/Cloudinary/CORS).
- Healthcheck path `/health`.
- Worker tidak butuh domain publik.

Order start: jalankan setelah cilo-api pertama kali sukses boot (agar schema & seed ada).

---

## 5. Deploy cilo-admin

- Build Path: `cilo-admin`, Port `3080`, tipe Dockerfile.
- **Environment (build-time untuk Next.js)**:

```env
NEXT_PUBLIC_API_URL=https://api.domainmu.com/v1
NEXT_PUBLIC_APP_NAME=Cilo Admin
```

> `NEXT_PUBLIC_*` di-inject saat proses `npm run build` di dalam Dockerfile.
> Jadi isi nilainya **sebelum build pertama**; jika diubah setelahnya, klik
> **Redeploy** (bukan hanya restart) agar build ulang.

- Domain: mis. `admin.domainmu.com` → port 3080.

## 6. Deploy cilo-portal

- Build Path: `cilo-portal`, Port `3082`, tipe Dockerfile.
- Environment:

```env
NEXT_PUBLIC_API_URL=https://api.domainmu.com/v1
NEXT_PUBLIC_APP_NAME=Cilo
```

- Domain: mis. `portal.domainmu.com` → port 3082.
- Setelah deploy, pastikan `CORS_ORIGINS` di cilo-api memuat kedua domain FE
- lalu **redeploy cilo-api**.

---

## 7. Uji End-to-End

1. Buka portal → login (mode dev SSO: nama + email kantor).
2. Kirim pesan "halo" → fallback/jawaban muncul.
3. Buka admin → login → Knowledge → unggah dokumen PDF kecil
   → status berubah `pending` → `processing` → `indexed` (worker memproses).
4. Tanya isi dokumen di portal → jawaban muncul dengan chip **Sitasi**.
5. Cek Percakapan & Audit Log di admin terisi.

## 8. Troubleshooting

| Gejala | Penyebab umum |
|---|---|
| cilo-api gagal start: `extension "vector" is not available` | Postgres tidak punya pgvector — pakai image `pgvector/pgvector:pg16` (opsi 1a/B). Cek cepat dari repo: `cd cilo-api && go run ./tools/dbcheck` (daftar tabel schema cilo + status pgvector). Setelah pgvector aktif, boot cilo-api berikutnya otomatis membuat tabel `chunk_embeddings`. |
| Worker idle, dokumen stuck `pending` | `REDIS_URL` berbeda antara api & worker, atau worker belum jalan. Cek log worker. |
| FE gagal panggil API (CORS) | `CORS_ORIGINS` belum memuat domain FE, atau FE masih memakai `localhost:3081` (perlu redeploy setelah ubah `NEXT_PUBLIC_API_URL`). |
| Chat error 500 pada pertanyaan pertama | `GEMINI_API_KEY` salah/kadaluarsa (lihat log cilo-api). |
| Upload dokumen gagal | `CLOUDINARY_URL` salah format `cloudinary://key:secret@name`. |
