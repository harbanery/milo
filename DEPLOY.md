# Panduan Deploy Cilo ke Dokploy (v0.29.14)

Monorepo ini berisi 3 aplikasi yang masing-masing punya `Dockerfile` sendiri
(worker ingest berjalan di dalam cilo-api sebagai proses background):

| Aplikasi | Build Path | Port container | Tipe |
|---|---|---|---|
| cilo-admin | `cilo-admin` | 3080 | Next.js (standalone) |
| cilo-api | `cilo-api` | 3081 | Golang binary (API + worker ingest) |
| cilo-portal | `cilo-portal` | 3082 | Next.js (standalone) |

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
> boot: membuat schema `cilo`, 15 tabel, admin awal, settings, kategori, dan quick chat.
> Proses background worker ingest (konsumen antrean `queue:ingest`) juga hidup di
> dalam cilo-api. Pastikan akun DB punya hak `CREATE` pada database.

---

## 1. Siapkan Database & Redis

### 1a. PostgreSQL + pgvector

Gunakan salah satu:

**Opsi A — Database yang sudah ada** (URL-mu berakhiran `/postgredevdb`):
pastikan ekstensi `vector` tersedia. Cek cepat dari repo:
```bash
cd cilo-api && go run ./tools/dbcheck
```
Jika keluar `PGVECTOR: NOT AVAILABLE`, berarti **biner pgvector belum terpasang di
server database (level OS)** — `CREATE EXTENSION` tidak akan bisa dijalankan
oleh siapa pun, termasuk superuser. Perbaiki sesuai jenis host database:

- **Database berupa kontainer Docker/Dokploy**: ganti image service Postgres ke
  `pgvector/pgvector:pg17` (**samakan major version** dengan Postgres yang
  berjalan — cek `SERVER_VERSION` dari dbcheck; ada tag pg16/pg17/pg18) dan
  pertahankan volume data lama, lalu redeploy. Setelah itu boot cilo-api: ia
  otomatis menjalankan `CREATE EXTENSION IF NOT EXISTS vector` dan membuat
  tabel `cilo.chunk_embeddings`.
- **Database di VM Debian/Ubuntu (repo PGDG)**: pasang paketnya lalu boot ulang
  cilo-api (tanpa restart Postgres):
  ```bash
  sudo apt-get install -y postgresql-17-pgvector   # sesuaikan major version
  ```

cilo-api memang menjalankan `CREATE EXTENSION IF NOT EXISTS vector` otomatis
saat boot; jika tetap gagal (mis. bukan superuser), jalankan manual sebagai
superuser:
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

Projects → Create Project → nama: `cilo`. Semua 3 aplikasi ditaruh di project ini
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
INGEST_WORKER_ENABLED=true                   # worker ingest background di dalam cilo-api
ADMIN_EMAIL=admin@cilo.id
ADMIN_PASSWORD=<password-admin-awal>
CORS_ORIGINS=https://admin.domainmu.com,https://portal.domainmu.com
```

6. (Opsional) Healthcheck: path `/health`.
7. Deploy. Cek log: harus muncul migrasi + seed + `ingest worker loop started`
   tanpa error.
8. **Domains**: tambahkan domain, mis. `api.domainmu.com` → port 3081.
   Catat URL ini (`https://api.domainmu.com`) — dipakai kedua frontend.

Login admin awal: email `ADMIN_EMAIL` + password `ADMIN_PASSWORD` di
`https://admin.domainmu.com` — **segera ganti password** lewat pengaturan database/env.

> Saat menambah replika cilo-api (autoscaling/replicas > 1), set
> `INGEST_WORKER_ENABLED=false` pada replika tambahan agar hanya satu proses
> memconsumsi antrean `queue:ingest` (atau biarkan semua true — job tetap
> diproses tepat satu kali karena antrean Redis, hanya saja kompetitif).

---

## 4. Deploy cilo-admin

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

## 5. Deploy cilo-portal

- Build Path: `cilo-portal`, Port `3082`, tipe Dockerfile.
- Environment:

```env
NEXT_PUBLIC_API_URL=https://api.domainmu.com/v1
NEXT_PUBLIC_APP_NAME=Cilo
```

- Domain: mis. `portal.domainmu.com` → port 3082.
- Setelah deploy, pastikan `CORS_ORIGINS` di cilo-api memuat kedua domain FE
  lalu **redeploy cilo-api**.

---

## 6. Uji End-to-End

1. Buka portal → login (mode dev SSO: nama + email kantor).
2. Percakapan baru menampilkan alur bertahap (DROID.md): "Halo, Arif! 👋" →
   loading singkat → intro "Aku Cilo, asisten kepegawaianmu..." → loading →
   chip quick chat. Semua teks disajikan backend via `GET /v1/portal/welcome`.
3. Kirim pesan "halo" → fallback/jawaban muncul. Coba juga pintasan `/salam`.
4. Buka admin → login → Knowledge → unggah dokumen PDF kecil
   → status berubah `pending` → `processing` → `indexed` (worker di dalam
   cilo-api memproses; keberhasilan/gagalnya muncul di bel Notifikasi).
5. Tanya isi dokumen di portal → jawaban muncul dengan chip **Sitasi**.
6. Cek Percakapan & Audit Log di admin terisi.
7. (Path mobile Flutter, DROID.md) Endpoint `/v1/mobile/*` menerima token
   eksternal C-Office (body `{fullname, email, nik, userRole}`, decode tanpa
   verifikasi) maupun token portal. Uji cepat dengan Postman: folder **Mobile**
   di `cilo-api/docs/postman_collection.json` — `GET /v1/mobile/welcome`
   mengembalikan sapaan dari nama depan fullname ("ARIF RACHMAN" →
   "Halo, Arif! 👋").
8. (Opsional) Dokumentasi API: buka `https://api.domainmu.com/swagger`, atau impor
   `cilo-api/docs/postman_collection.json` ke Postman (set variabel `base_url`).

## 7. Troubleshooting

| Gejala | Penyebab umum |
|---|---|
| cilo-api gagal start / log: `extension "vector" is not available` | Biner pgvector tidak ada di server DB (level OS) — lihat langkah 1a Opsi A: ganti image ke `pgvector/pgvector:pg17` (samakan major version, jaga volume data) atau `apt-get install postgresql-17-pgvector` di VM. Cek cepat: `cd cilo-api && go run ./tools/dbcheck`. Setelah pgvector aktif, boot cilo-api berikutnya otomatis membuat tabel `chunk_embeddings`. |
| Dokumen stuck `pending` | `INGEST_WORKER_ENABLED=false`, atau `REDIS_URL` salah. Cek log cilo-api baris `ingest worker loop started` dan `GET /v1/admin/worker` untuk statistik worker. |
| FE gagal panggil API (CORS) | `CORS_ORIGINS` belum memuat domain FE, atau FE masih memakai `localhost:3081` (perlu redeploy setelah ubah `NEXT_PUBLIC_API_URL`). |
| Chat error 500 pada pertanyaan pertama | `GEMINI_API_KEY` salah/kadaluarsa (lihat log cilo-api). |
| Upload dokumen gagal | `CLOUDINARY_URL` salah format `cloudinary://key:secret@name`. |
