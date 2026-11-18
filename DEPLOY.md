# Panduan Deploy Cilo ke Dokploy (v0.29.14)

Monorepo ini berisi 3 aplikasi yang masing-masing punya `Dockerfile` sendiri
(worker ingest berjalan di dalam cilo-api sebagai proses background):

| Aplikasi    | Build Path    | Port container | Tipe                                |
| ----------- | ------------- | -------------- | ----------------------------------- |
| cilo-admin  | `cilo-admin`  | 3080           | Next.js (standalone)                |
| cilo-api    | `cilo-api`    | 3081           | Golang binary (API + worker ingest) |
| cilo-portal | `cilo-portal` | 3082           | Next.js (standalone)                |

---

## 0. Prasyarat

- Akun Dokploy aktif di VPS (Sumopod) dengan akses admin.
- Monorepo ini sudah di-push ke Git (GitHub/GitLab/Gitea) dan terhubung ke Dokploy
  (Settings → Git Providers).
- Satu database **PostgreSQL dengan ekstensi pgvector** yang bisa diakses dari VPS
  (mis. database yang sudah kamu punya, atau lihat langkah 1a).
- Satu instance **Redis**.
- Akun Cloudinary (dapat `CLOUDINARY_URL`) **atau** server MinIO/S3-compatible
  (mendapat `MINIO_ENDPOINT/ACCESS_KEY/SECRET_KEY/BUCKET` — fix-list DROID.md),
  dan API key Google AI Studio / Google Cloud untuk Gemini (dapat `GEMINI_API_KEY`).

> **Penyimpanan file (fix-list DROID.md "minio")**: Cloudinary dipakai bila
> `CLOUDINARY_URL` terisi (folder `cilo/*`); MinIO menjadi penyedia bila
> `CLOUDINARY_URL` kosong dan data `MINIO_*` terisi — folder `chatbot/documents`
> & `chatbot/chat-images` (keduanya kosong = upload dokumen/gambar dinonaktifkan).
> Baris lama tetap dihapus/diunduh sesuai URL-nya, jadi berpindah penyedia
> tidak mengorbankan file yang sudah ada. Objek MinIO disimpan sebagai referensi
> permanen `minio://<bucket>/<key>` di database; URL unduhan di-presign singkat
> saat dibutuhkan (worker ingest, riwayat chat).

> Catatan penting: `cilo-api` menjalankan migrasi (AutoMigrate) saat boot:
> membuat schema `cilo`, **14 tabel** sesuai DROID.md, lalu memastikan baris
> admin di `users` (role ADMIN) dan satu baris `system_settings` ada
> (insert-only). **Seed knowledge base sudah di-takeout (fix-list DROID.md)**
> — data yang sudah ada di DB tidak pernah diubah/dihapus; kategori/quick
> chat/FAQ/dokumen dikelola lewat admin UI (PDF panduan siap-unggah ada di
> `docs/knowledge/`).
> Proses background worker ingest (konsumen antrean `chatbot:worker:ingest`) juga hidup di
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
  ke-14 tabel `cilo`.
- **Database di VM Debian/Ubuntu (repo PGDG)**: pasang paketnya lalu boot ulang
  cilo-api (tanpa restart Postgres):
  ```bash
  sudo apt-get install -y postgresql-17-pgvector   # sesuaikan major version
  ```

cilo-api memang menjalankan `CREATE EXTENSION IF NOT EXISTS vector` otomatis
saat boot; jika tetap gagal, boot cilo-api akan **berhenti dengan error**
(pgvector wajib — tanpa vektor pencarian semantik tidak jalan), jadi perbaiki
server DB-nya lebih dulu. Bila perlu jalankan manual sebagai superuser:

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
MINIO_ENDPOINT=                                # opsional: fallback S3-compatible bila CLOUDINARY_URL kosong
MINIO_ACCESS_KEY=
MINIO_SECRET_KEY=
MINIO_BUCKET=
MINIO_SSL=false                                # true bila endpoint MinIO menjawab HTTPS (mis. s3-dev.kci.id:9000)
MINIO_REGION=us-east-1                         # signing region MinIO (default self-hosted)
INGEST_VISION_FALLBACK=true                    # PDF scan/image-only diekstraksi via Gemini vision sebelum embedding
GEMINI_API_KEY=<api-key-google>              # LLM-1 (generatif, menjawab)
GEMINI_MODEL=gemini-flash-lite-latest        # LLM-1 (generatif); pakai alias -latest
GEMINI_EMBEDDING_API_KEY=                    # LLM-2 (embedding, mencari); kosong = pakai GEMINI_API_KEY
GEMINI_EMBEDDING_MODEL=gemini-embedding-001  # LLM-2; WAJIB 768 dimensi
GEMINI_BASE_URL=                             # kosong = endpoint resmi; isi host proxy (mis. https://gemini-bypass.vercel.app) bila wilayah diblokir
INGEST_WORKER_ENABLED=true                   # worker ingest background di dalam cilo-api
ADMIN_EMAIL=admin@cilo.id                    # identitas admin (harus sama dengan cilo-admin)
CORS_ORIGINS=https://portal.domainmu.com     # hanya portal; cilo-admin melayani API-nya sendiri
```

> **Model embedding harus 768 dimensi** karena kolom `document_chunks.embedding`
> dan `faqs.embedding` bertipe `vector(768)`. `gemini-embedding-001` memakai
> Matryoshka, dan cilo-api otomatis mengirim `outputDimensionality: 768`; model
> lain harus benar-benar 768-dim (hasilnya tetap divalidasi saat runtime).
>
> **Nama model generatif sebaiknya pakai alias `-latest`** (mis.
> `gemini-flash-lite-latest`). Versi bernomor seperti `gemini-2.0-flash` dan
> `gemini-2.5-flash-lite` bisa dihentikan Google sewaktu-waktu; bila itu terjadi
> chat gagal dengan `gemini error 404 NOT_FOUND`. Cek model aktif di
> https://ai.google.dev/gemini-api/docs/models
>
> **Blokir wilayah:** log `gemini error 400 FAILED_PRECONDITION: User location
is not supported for the API use` berarti IP/region server VPS berada di luar
> area yang dilayani generativelanguage.googleapis.com. Chat tidak error —
> Cilo menjawab dengan fallback khusus ("Layanan AI belum dapat diakses dari
> lokasi/jaringan Anda…", fix-list DROID.md) dan pintasan quick chat instan
> tetap hidup. **Langkah pertama (fix-list DROID.md): set timezone kontainer
> ke `Asia/Jakarta`** — Dockerfile cilo-api/cilo-admin/cilo-portal sudah
> membakar `ENV TZ=Asia/Jakarta` (+ paket `tzdata`), dan `docker-compose.yml`
> ikut mengeset `TZ` pada postgres/redis. Di Dokploy, pastikan juga lewat
> **Configuration → Environment Variables**: tambah `TZ=Asia/Jakarta` pada
> aplikasi cilo-api (dan kedua frontend), lalu **Redeploy** — verifikasi di
> log: timestamp kini WIB. Bila error lokasi masih muncul setelah TZ WIB,
> solusi permanennya beda lapisan: jalankan cilo-api dari region yang
> didukung (mis. Singapore/Japan/US), atau ganti ke API key/project Google
> Cloud yang mengizinkan wilayah Anda.

6. (Opsional) Healthcheck: path `/health`.
7. Deploy. Cek log: harus muncul migrasi + `ingest worker loop started`
   tanpa error (seed knowledge base sudah di-takeout — boot tidak
   mengubah data yang sudah ada).
8. **Domains**: tambahkan domain, mis. `api.domainmu.com` → port 3081.
   Catat URL ini (`https://api.domainmu.com`) — dipakai cilo-portal.

Login admin awal: cukup email `ADMIN_EMAIL` di `https://admin.domainmu.com`
(login admin tidak memakai password; dilayani server cilo-admin sendiri).

> Saat menambah replika cilo-api (autoscaling/replicas > 1), set
> `INGEST_WORKER_ENABLED=false` pada replika tambahan agar hanya satu proses
> memconsumsi antrean `chatbot:worker:ingest` (atau biarkan semua true — job tetap
> diproses tepat satu kali karena antrean Redis, hanya saja kompetitif).

---

## 4. Deploy cilo-admin

- Build Path: `cilo-admin`, Port `3080`, tipe Dockerfile.
- **Fullstack (DROID.md)**: server Next.js cilo-admin melayani sendiri seluruh
  API admin di `/api/v1/*` dengan akses langsung ke PostgreSQL, Cloudinary,
  dan Redis — endpoint admin di cilo-api sudah dihapus, jadi tidak ada
  `NEXT_PUBLIC_API_URL` ke cilo-api lagi.
- **Environment** (variabel server dibaca runtime; `NEXT_PUBLIC_*` build-time):

```env
DATABASE_URL=postgresql://user:pass@host:5432/cilo    # sama dengan cilo-api
REDIS_URL=redis://default:pass@host:6379/0            # sama dengan cilo-api
CLOUDINARY_URL=cloudinary://<api_key>:<api_secret>@<cloud_name>
MINIO_ENDPOINT=                                # fallback S3-compatible bila CLOUDINARY_URL kosong
MINIO_ACCESS_KEY=
MINIO_SECRET_KEY=
MINIO_BUCKET=                                  # bucket-nya dibuat manual di server MinIO
MINIO_SSL=false                                # true bila endpoint MinIO menjawab HTTPS (mis. s3-dev.kci.id:9000)
MINIO_REGION=us-east-1                         # signing region MinIO (default self-hosted)
ADMIN_EMAIL=admin@cilo.id                            # sama dengan cilo-api
JWT_SECRET=<random-string-panjang>                   # WAJIB sama dengan cilo-api (HS256)
JWT_TTL_HOURS=24
NEXT_PUBLIC_API_URL=/api/v1                           # default origin-sendiri; opsional
NEXT_PUBLIC_APP_NAME=Cilo Admin
LOG_LEVEL=info                                        # debug|info|warn|error|off (log akses stdout)
NEXT_PUBLIC_CLIENT_LOGS=true                          # kirim log browser ke /api/v1/logs (build-time)
```

> **Sumber env build (DROID.md fix-list)**: `NEXT_PUBLIC_*` kini diambil dari
> **`.env` aplikasi** — `next build` membaca `.env`/`.env.production` yang ada
> di build context secara otomatis, dan Dokploy menulis environment variables
> UI ke file `.env` di direktori proyek sebelum build, jadi nilai yang kamu
> ubah di Dokploy ikut terpakai. Build-arg (`--build-arg NEXT_PUBLIC_API_URL=…`)
> hanya menimpa bila diisi eksplisit non-kosong. Urutan lengkap:
> **build-arg non-kosong > `.env` > default di `variables.ts`**.
> Setelah mengubah `NEXT_PUBLIC_*` tetap wajib **Redeploy** (build ulang);
> variabel server (`DATABASE_URL`, `REDIS_URL`, `CLOUDINARY_URL`, `JWT_SECRET`,
> `ADMIN_EMAIL`) dibaca runtime — cukup ubah lalu restart.

- Domain: mis. `admin.domainmu.com` → port 3080.
- Pastikan `JWT_SECRET` dan `ADMIN_EMAIL` **identik** dengan cilo-api, dan
  cilo-admin dapat menjangkau host PostgreSQL/Redis yang sama dengan cilo-api
  (container network Dokploy).

## 5. Deploy cilo-portal

- Build Path: `cilo-portal`, Port `3082`, tipe Dockerfile.
- **Environment** (`NEXT_PUBLIC_*` di-inject **saat build**, bukan runtime):

```env
NEXT_PUBLIC_API_URL=https://api.domainmu.com/v1   # domain publik cilo-api + /v1
NEXT_PUBLIC_APP_NAME=Cilo
NEXT_PUBLIC_CLIENT_LOGS=true                      # kirim log browser ke /api/v1/logs portal (opsional)
LOG_LEVEL=info                                    # runtime; level log stdout portal
```

> ⚠️ **WAJIB**: isi `NEXT_PUBLIC_API_URL` dengan domain publik cilo-api (mis.
> `https://cilo.nailoong.web.id/v1`). Sama seperti §4, nilai `NEXT_PUBLIC_*`
> kini dibaca dari **`.env` portal** saat build (Dokploy menulis environment
> UI ke `.env` proyek sebelum build; build-arg non-kosong tetap menimpa) —
> urutan: **build-arg > `.env` > default `variables.ts`**. Jika bundle ter-build
> dengan `http://localhost:3081/v1`, portal produksi memanggil `localhost` dari
> browser pengunjung dan Chrome memblokirnya:
> `Access to XMLHttpRequest at 'http://localhost:3081/v1/portal/config' ... blocked
by CORS policy: Permission was denied for this request to access the loopback
address space` — nilai lama tertanam di bundle JS; ubah env lalu **Redeploy**
> (restart tidak cukup). Console portal kini juga menampilkan peringatan
> konfigurasi ini secara otomatis bila terjadi.

- Domain: mis. `portal.domainmu.com` → port 3082.
- Setelah deploy, pastikan `CORS_ORIGINS` di cilo-api memuat kedua domain FE
  lalu **redeploy cilo-api**.

---

## 6. Uji End-to-End

1. Buka portal → login (mode dev SSO: nama + email kantor).
2. Percakapan baru menampilkan alur bertahap (DROID.md): "Halo, Arif! 👋" →
   loading singkat → intro "Aku Cilo, asisten kepegawaianmu..." → loading →
   chip quick chat. Semua teks disajikan backend via `GET /v1/portal/welcome`.
3. Kirim pesan "halo" → muncul gelembung terpisah: permintaan maaf → hint quick
   chat → blok **Fitur Quick Chat** → hint kontak SDM. (Seed knowledge base
   sudah di-takeout.) Unggah salah satu PDF panduan dari `docs/knowledge/`
   (mis. `Panduan Gaji.pdf`) lewat admin → Knowledge Base; setelah statusnya
   `AKTIF`, tanya misalnya "Berapa upah lembur jam pertama?" — jawaban
   menyertakan chip **Sitasi** ke dokumen tersebut.
4. Buka admin → login → Knowledge → unggah dokumen PDF kecil
   → status berubah `PERLU_DIPROSES` → `DIPROSES` → `AKTIF` (worker di dalam
   cilo-api memproses; keberhasilan/gagalnya muncul di bel Notifikasi dan
   dihitung di kartu "Worker Indeks" dashboard).
5. Tanya isi dokumen di portal → jawaban muncul sebagai beberapa bubble (satu per
   paragraf) + chip **Sitasi** bila ada sumber.
6. Cek Percakapan & Audit Log di admin terisi.
   6b. (Feedback, DROID.md fix-list) Diam di portal tanpa mengirim pesan >2 menit
   setelah jawaban terjawab → muncul prompt "Apakah jawaban ini bermanfaat?".
   Pilih Bermanfaat/Tidak → `POST /v1/chat/feedback`; kartu **Kepuasan
   Pengguna** (persentase + jumlah bermanfaat) dan **Ketidakpuasan** di
   dashboard admin ikut terisi (cache dashboard 60 detik).
7. (Path mobile Flutter, DROID.md) Endpoint `/v1/mobile/*` menerima token
   eksternal C-Office (body `{fullname, email, nik, userRole}`, decode tanpa
   verifikasi) maupun token portal. Uji cepat dengan Postman: folder **Mobile**
   di `cilo-api/docs/postman_collection.json` — `GET /v1/mobile/welcome`
   mengembalikan sapaan dari nama depan fullname ("ARIF RACHMAN" →
   "Halo, Arif! 👋").

   > Semua endpoint versi juga terdaftar under prefix `/api/v1` sesuai URL pada
   > spesifikasi DROID.md (mis. `POST /api/v1/chat/messages`), dengan handler
   > yang sama: `/api/v1/...` ≡ `/v1/...`. Klien Flutter boleh memakai salah
   > satunya. Cache jawaban chat berkunci `chat:ans:v<kb_version>:<hash>`; setiap
   > dokumen yang menjadi AKTIF (worker ingest) maupun mutasi FAQ menaikkan
   > `kb_version` dan menggugurkan cache lama seketika.

8. (Opsional) Dokumentasi API: buka `https://api.domainmu.com/swagger`, atau impor
   `cilo-api/docs/postman_collection.json` ke Postman (set variabel `base_url`).

## 7. Melihat Log Aplikasi di Dokploy (Monitoring)

cilo-admin **dan cilo-portal** mencatat aktivitas sebagai satu baris JSON di
stdout container masing-masing — buka aplikasi di Dokploy → tab **Logs**.

**cilo-admin** (setiap request/response API admin):

- `"source":"server"` — dicetak wrapper `guard()` di semua route `/api/v1/*`:
  method, path, status, durasi, `request_id`, IP, dan email admin (dari token).
  Setiap respons juga membawa header `x-request-id` bernilai sama.
- `"source":"client"` — request/response yang dilihat browser (axios), dikirim
  batch oleh `lib/clientLogger.ts` ke `POST /api/v1/logs` lalu dicetak ulang di
  stdout; durasinya memuat round-trip jaringan sehingga bisa dibandingkan
  dengan baris server untuk deteksi latensi jaringan.

**cilo-portal** (logger client & server, gaya yang sama dengan cilo-admin):

- `"source":"client"` — semua panggilan axios ke cilo-api (chat, config, quick
  chat, login, dsb.) dicatat di console browser dan dikirim batch ke
  `POST /api/v1/logs` di origin portal, lalu dicetak ulang di stdout portal.
- `"source":"server"` — error server yang tak tertangani (render halaman /
  route / server action) dicetak oleh hook `instrumentation.ts` →
  `onRequestError` dengan `route` dan pesan errornya.

Contoh baris:

```
{"ts":"2026-11-15T05:34:19.411Z","level":"info","source":"server","method":"GET","path":"/api/v1/admin/notifications/unread-count","status":200,"duration_ms":28,"request_id":"884bb2ad-…","ip":"::1","user":"admin@cilo.id"}
{"ts":"2026-11-15T06:27:49.535Z","level":"info","source":"client","method":"GET","path":"/v1/portal/quick-chats","status":200,"duration_ms":41.2,"page":"/login"}
```

Level otomatis: 5xx → `error`, 4xx/status 0 → `warn`, lainnya `info`. Filter
yang praktis di kolom pencarian Logs: `"source":"server"` / `"source":"client"`,
`"level":"error"` (kegagalan), atau salin `request_id` dari `x-request-id`
untuk menelusuri satu permintaan ujung-ke-ujung.

**Kendali**: `LOG_LEVEL` (runtime: `debug|info|warn|error|off`, default `info`)
mengatur seberapa banyak baris dicetak; `NEXT_PUBLIC_CLIENT_LOGS=false`
(build-time, Dockerfile ARG — ubah lalu **Redeploy**) mematikan pengiriman log
browser. Endpoint `/api/v1/logs` di kedua FE dibatasi (≤50 event/request,
≤64 KB, ≤300 event/menit/IP) agar tidak banjir.

## 8. Troubleshooting

| Gejala                                                                                                                                                    | Penyebab umum                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| --------------------------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| cilo-api gagal start / log: `extension "vector" is not available`                                                                                         | Biner pgvector tidak ada di server DB (level OS) — lihat langkah 1a Opsi A: ganti image ke `pgvector/pgvector:pg17` (samakan major version, jaga volume data) atau `apt-get install postgresql-17-pgvector` di VM. Cek cepat: `cd cilo-api && go run ./tools/dbcheck`. pgvector wajib: cilo-api berhenti bila tidak tersedia.                                                                                                                                                                         |
| Dokumen stuck `PERLU_DIPROSES`                                                                                                                            | `INGEST_WORKER_ENABLED=false`, atau `REDIS_URL` salah. Cek log cilo-api baris `ingest worker loop started` dan `GET /api/v1/admin/worker` di cilo-admin (atau kartu "Worker Indeks" di dashboard admin; counter dibaca dari mirror Redis `chatbot:worker:*`).                                                                                                                                                                                                                                         |
| Dokumen stuck `PERLU_DIPROSES` dan `ingest_jobs` tetap `ANTRE` walau worker jalan                                                                         | Ada **konsumen lain** di `chatbot:worker:ingest` yang sama, biasanya instance cilo-api lama/staging yang masih hidup dan menunjuk `REDIS_URL` produksi. `BRPOP` bersifat kompetitif: job diambil instance itu tetapi tidak diproses. Matikan instance tersebut, atau beri Redis/queue terpisah per environment (`REDIS_URL` berbeda), atau set `INGEST_WORKER_ENABLED=false` di instance yang tidak boleh memproses antrean. Verifikasi: `redis-cli client list` lalu lihat klien dengan `cmd=brpop`. |
| Dokumen `GAGAL` dengan error dimensi embedding                                                                                                            | `GEMINI_EMBEDDING_MODEL` tidak menghasilkan 768 dimensi. Pakai `gemini-embedding-001` (cilo-api memaksa `outputDimensionality: 768`) atau model lain yang benar-benar 768-dim.                                                                                                                                                                                                                                                                                                                        |
| Dokumen `GAGAL` dengan error `BatchEmbedContentsRequest...` / `failed to decode gemini response (status 404)` saat embedding                              | Proxy di `GEMINI_BASE_URL` (mis. gemini-bypass) tidak mengimplementasikan `:batchEmbedContents`. Sudah diperbaiki: embedding chunk kini per-teks lewat `:embedContent`. Update cilo-api ke versi terbaru, lalu **Indeks ulang** dokumen yang `GAGAL`.                                                                                                                                                                                                                                                 |
| Dokumen `AKTIF` tapi bot menjawab "tidak ditemukan" tanpa sitasi                                                                                          | Dua penyebab (sudah diperbaiki): (1) teks PDF terekstrak satu kata per baris sehingga embedding chunk tak bermakna — kini di-reflow jadi kalimat mengalung; (2) embedding gagal lewat proxy (lihat baris di atas) sehingga chunk kosong/rusak. Update cilo-api, lalu **Indeks ulang** semua dokumen agar chunk dibuat ulang. Cek cepat: `cd cilo-api && go run ./tools/ragdiag "pertanyaan uji"` — skor topik yang benar harus ±60-80, bukan ±10.                                                     |
| Chat gagal: `gemini error 404 NOT_FOUND: This model ... is no longer available`                                                                           | `GEMINI_MODEL` menunjuk model yang sudah dihentikan Google. Ganti ke alias `-latest` (mis. `gemini-flash-lite-latest`) di `.env` lalu restart cilo-api.                                                                                                                                                                                                                                                                                                                                               |
| Login admin selalu 401                                                                                                                                    | `ADMIN_EMAIL` di cilo-admin tidak sama dengan yang kamu ketik (login admin tanpa password, cukup email yang cocok); pastikan juga nilainya sama dengan cilo-api.                                                                                                                                                                                                                                                                                                                                      |
| FE gagal panggil API (CORS)                                                                                                                               | `CORS_ORIGINS` cilo-api belum memuat domain cilo-portal, atau portal masih memakai `localhost:3081` (perlu redeploy setelah ubah `NEXT_PUBLIC_API_URL` cilo-portal). cilo-admin TIDAK tergantung CORS ini lagi (API-nya same-origin `/api/v1`).                                                                                                                                                                                                                                                       |
| Portal: `blocked by CORS policy: Permission was denied for this request to access the loopback address space` / `http://localhost:3081/v1/...` ERR_FAILED | Bundle portal ter-build dengan default `NEXT_PUBLIC_API_URL=http://localhost:3081/v1`, lalu browser pengunjung produksi (Chrome Private Network Access) memblokir akses situs publik → localhost. Set `NEXT_PUBLIC_API_URL=https://<domain-cilo-api>/v1` di environment portal lalu **Redeploy** (build ulang) — nilai lama tertanam di bundle JS, restart tidak menggantinya. Lihat §5.                                                                                                              |
| Portal dev lokal: `net::ERR_CONNECTION_REFUSED localhost:3081/v1/...` (log client `status:0 ERR_NETWORK`)                                                 | cilo-api **lokal** belum berjalan tetapi `.env` portal masih menunjuk `http://localhost:3081/v1`. Jalankan `docker compose up -d` lalu `go run .` di `cilo-api`, atau arahkan `NEXT_PUBLIC_API_URL` ke API remote (mis. `https://cilo.nailoong.web.id/v1`) dan restart dev server. Console browser kini menampilkan hint ini otomatis.                                                                                                                                                                |
| Portal: `GET/POST /api/v1/logs 404` padahal log client jalan                                                                                              | Server yang melayani portal masih **proses/build lama** (route ingest log ditambahkan belakangan; kode terbaru sudah memilikinya). Lokal: restart `next dev` / `npm run build && npm start`. Dokploy: klik **Redeploy**. Pengiriman log bersifat best-effort sehingga 404 tidak mengganggu aplikasi.                                                                                                                                                                                                  |
| cilo-admin: `POST https://…/api/v1/logs 404 (Not Found)` di console browser                                                                               | Deployment cilo-admin masih versi lama (endpoint log client ditambahkan belakangan). Klik **Redeploy** di Dokploy agar image di-build ulang dengan route `/api/v1/logs`. Log console client tetap muncul walau 404 (pengiriman best-effort).                                                                                                                                                                                                                                                          |
| `GET https://static.cloudflareinsights.com/beacon.min.js … net::ERR_BLOCKED_BY_CLIENT`                                                                    | Bukan error aplikasi: skrip analitik Cloudflare (injected otomatis oleh jaringan/CDN) diblokir ekstensi pemblokir iklan di browser Anda. Aman diabaikan; tidak memengaruhi cilo-admin/portal.                                                                                                                                                                                                                                                                                                         |
| Chat error 500 pada pertanyaan pertama                                                                                                                    | `GEMINI_API_KEY` salah/kadaluarsa (lihat log cilo-api).                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| Upload dokumen gagal                                                                                                                                      | `CLOUDINARY_URL` salah format `cloudinary://key:secret@name`; bila memakai MinIO: cek `MINIO_ENDPOINT/ACCESS_KEY/SECRET_KEY/BUCKET` terisi lengkap, bucket ada, dan `MINIO_SSL` sesuai respons server — `s3-dev.kci.id:9000` menjawab HTTPS jadi harus `true` (gejala bila salah: `Client sent an HTTP request to an HTTPS server`). Ingat prioritas: `CLOUDINARY_URL` terisi = Cloudinary yang dipakai walau `MINIO_*` juga terisi.                                   |
| Worker ingest gagal: `download chatbot/documents/…: unsupported protocol scheme ""`                                                                      | Baris dokumen lama menyimpan **object key polos** (tanpa `minio://`) di `file_url` — cilo-api terbaru otomatis meng-presign key polos itu; **Redeploy cilo-api**. Pastikan juga `MINIO_*` terisi di env cilo-api (worker butuh kredensial yang sama dengan cilo-admin saat upload).                                   |
| Worker ingest gagal: `pdf: no extractable text found (scanned/image-only pdfs are not supported)`                                                        | PDF-nya **hasil scan / hanya gambar** (diverifikasi dengan `go run ./tools/pdfpeek <file.pdf>`: semua halaman kosong). cilo-api terbaru **otomatis mengekstraksi teksnya via Gemini vision** sebelum chunk + embedding (`INGEST_VISION_FALLBACK=true`, default) — **Redeploy cilo-api** lalu *Indeks ulang* dokumennya. Set `INGEST_VISION_FALLBACK=false` untuk perilaku lama (dokumen `GAGAL`, pesan tersimpan di `ingest_jobs.error_message`). Dokumen scan SANGAT panjang (>±20 halaman) sebaiknya tetap di-OCR manual: output ekstraksi dibatasi ±8k token.                                   |
| Worker ingest gagal: `dial tcp: lookup s3-dev.kci.id on 127.0.0.11:53: no such host`                                                                     | **DNS container** Dokploy tidak bisa resolve hostname MinIO (`127.0.0.11` = DNS internal Docker) — bukan bug kode; URL presigned sudah benar. Hostname itu kemungkinan hanya dikenal DNS internal jaringan kantor, sedangkan VPS tidak. Solusi: (1) buat/pakai record DNS publik untuk server MinIO, atau (2) tambah *extra host* di service cilo-api (Dokploy/deploy compose: `extra_hosts: ["s3-dev.kci.id:<IP-MinIO>"]`). Ingat host endpoint ikut tertanam di URL presigned: worker (dokumen) DAN browser portal (gambar chat) harus sama-sama bisa menjangkaunya.                                   |
