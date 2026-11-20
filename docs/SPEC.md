# Cilo — Spesifikasi Teknis Bersama (Single Source of Truth)

Chatbot HR berbasis RAG. Tiga aplikasi dalam monorepo ini (worker ingest berjalan di dalam cilo-api sebagai proses background — DROID.md: "cilo-worker digabung ke cilo-api"):

| App | Stack | Port (dev & container) | Peran |
|---|---|---|---|
| cilo-admin | Next.js 16 (**fullstack**) | 3080 | Admin panel: Dashboard, Knowledge (Dokumen & FAQ), Percakapan, Master (Kategori & Chat Cepat), Pengaturan + Audit Log, Notifikasi. Server Next.js-nya sendiri melayani API admin (`/api/v1/...`) dengan **akses langsung PostgreSQL/Cloudinary-MinIO/Redis** (upload dokumen, antre `chatbot:worker:ingest`, audit, JWT admin) — sejak fullstack split DROID.md, endpoint admin TIDAK lagi ada di cilo-api. |
| cilo-api | Golang (Fiber v2 + Gorm + air) | 3081 | REST API: Auth/SSO karyawan, Chat/RAG, endpoint portal/mobile, cache Redis + **worker ingest background** (konsumen antrean Redis: unduh file dari Cloudinary/MinIO, parse PDF/DOCX/XLSX/TXT, chunking, embedding dokumen **dan FAQ** — semua panggilan Gemini tetap di sini; statistik worker di-mirror ke Redis `chatbot:worker:*` untuk dashboard admin) |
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
INGEST_VISION_FALLBACK=true    # PDF scan/image-only diekstraksi teksnya via Gemini vision (LLM-1) sebelum chunk+embedding; false = GAGAL
JWT_SECRET=change-me
JWT_TTL_HOURS=24
SSO_DEV_MODE=true              # true = terima payload SSO tanpa validasi eksternal (dev)
SSO_BASE_URL=                  # jika diisi & SSO_DEV_MODE=false, validasi token ke endpoint ini
SSO_API_KEY=
CLOUDINARY_URL=cloudinary://api_key:api_secret@cloud_name
MINIO_ENDPOINT=host:9000                       # fallback S3-compatible bila CLOUDINARY_URL kosong
MINIO_ACCESS_KEY=akses-minio
MINIO_SECRET_KEY=secret-minio
MINIO_BUCKET=nama-bucket
MINIO_SSL=false                                # true bila endpoint MinIO memakai TLS
MINIO_REGION=us-east-1                         # signing region MinIO (presign lokal, tanpa HEAD bucket)
GEMINI_API_KEY=                # LLM-1 (generatif)
GEMINI_MODEL=gemini-flash-lite-latest  # LLM-1 (generatif)
GEMINI_EMBEDDING_API_KEY=      # LLM-2 (embedding); kosong = pakai GEMINI_API_KEY
GEMINI_EMBEDDING_MODEL=gemini-embedding-001   # LLM-2; output 768 dimensi
GEMINI_BASE_URL=               # opsional; kosong = https://generativelanguage.googleapis.com. Isi host proxy (mis. https://gemini-bypass.vercel.app) bila akses langsung diblokir wilayah — berlaku untuk LLM-1 & LLM-2
ADMIN_EMAIL=admin@cilo.id      # seed admin awal (users.sso_id); HARUS sama dengan ADMIN_EMAIL cilo-admin
CORS_ORIGINS=http://localhost:3082   # hanya portal yang masih memanggil cilo-api lintas-origin; cilo-admin melayani API-nya sendiri
```

Admin bukan tabel tersendiri: baris `cilo.users` dengan `role=ADMIN` dan `sso_id=ADMIN_EMAIL`. Login admin **tanpa password** (fix-list DROID.md) dilayani oleh **cilo-admin** (`POST /api/v1/auth/admin/login`): cukup email yang cocok dengan `ADMIN_EMAIL`; JWT ditandatangani `JWT_SECRET` yang sama.

Arsitektur **2 LLM** (DROID.md): LLM-2 (embedding) mengubah pertanyaan & chunk dokumen menjadi vektor dan **mencari** konteks relevan di pgvector; hasilnya menjadi konteks bagi LLM-1 (generatif Gemini Flash) yang **menjawab**. Kedua LLM dapat memakai model/kunci API berbeda (`GEMINI_API_KEY` vs `GEMINI_EMBEDDING_API_KEY`). Redis dipakai cilo-api (API + worker ingest) **dan server cilo-admin** (antrean job, cache settings/dashboard, baca mirror worker).

Catatan DSN: `DATABASE_URL` bergaya Prisma (`?schema=cilo&connection_limit=5`). **Wajib** dinormalisasi sebelum dipakai Gorm/pgx: hapus parameter `schema` dan `connection_limit`, ambil nilai `schema` (default `cilo`), lalu tambahkan parameter `options=-c search_path=<schema>,public` (URL-encoded: `options=-c%20search_path%3Dcilo%2Cpublic`). Saat boot: `CREATE SCHEMA IF NOT EXISTS <schema>` dan `CREATE EXTENSION IF NOT EXISTS vector` (log warning jelas bila pgvector tidak tersedia, lalu lanjut tanpa vektor).

### cilo-admin (Next.js fullstack)
```
DATABASE_URL=postgresql://postgres:postgres@localhost:5432/cilo   # sama dengan cilo-api
REDIS_URL=redis://localhost:6379/0                                # sama dengan cilo-api
CLOUDINARY_URL=cloud://api_key:api_secret@cloud                   # upload/destroy dokumen (Cloudinary aktif bila terisi)
MINIO_ENDPOINT=host:9000                                         # fallback MinIO bila CLOUDINARY_URL kosong (fix-list DROID.md)
MINIO_ACCESS_KEY=akses-minio
MINIO_SECRET_KEY=secret-minio
MINIO_BUCKET=nama-bucket
MINIO_SSL=false
MINIO_REGION=us-east-1
ADMIN_EMAIL=admin@cilo.id          # harus sama dengan cilo-api
JWT_SECRET=change-me               # HARUS sama dengan cilo-api (HS256)
JWT_TTL_HOURS=24
NEXT_PUBLIC_API_URL=/api/v1        # default origin-sendiri; isi bila API di-host terpisah
NEXT_PUBLIC_APP_NAME=Cilo Admin
LOG_LEVEL=info                     # debug|info|warn|error|off — level log akses stdout (runtime)
NEXT_PUBLIC_CLIENT_LOGS=true       # kirim log request/response browser ke /api/v1/logs (build-time)
PORT=3080
```

### cilo-portal (Next.js)
```
NEXT_PUBLIC_API_URL=http://localhost:3081/v1
NEXT_PUBLIC_APP_NAME=Cilo
LOG_LEVEL=info                     # debug|info|warn|error|off — level log stdout portal (runtime)
NEXT_PUBLIC_CLIENT_LOGS=true       # kirim log request/response browser ke /api/v1/logs portal (build-time)
PORT=3082
```

`NEXT_PUBLIC_*` diambil dari **`.env` aplikasi** saat build (DROID.md fix-list): `next build` memuat `.env`/`.env.production` dari build context otomatis — Dokploy menulis environment UI ke `.env` proyek sebelum build, dan build-arg non-kosong menimpa `.env`. Default di `src/utils/config/variables.ts`: cilo-admin `/api/v1` (origin-sendiri), cilo-portal `http://localhost:3081/v1` (klien cilo-api).

---

## 2. Skema Database — PostgreSQL + pgvector, schema `cilo`, **14 tabel**

Nama tabel memakai prefix schema eksplisit di Gorm `TableName()` → `cilo.xxx`. **Fix-list DROID.md (db campion): semua PK `id` bigint auto-increment (uuid di-ganti bigint; tanpa `BeforeCreate` — ID diberikan database)**, kecuali `cilo.system_settings` yang tetap `smallint` (selalu 1) dan `cilo.audit_logs` yang memang sudah bigint. Semua FK id mengikuti (`bigint`). Timestamps timestamptz. Enum disimpan sebagai varchar dengan nilai enum Indonesia/upper-case sesuai DROID.md. Layout lama ber-id uuid dideteksi saat boot (`hasUUIDIDs` di `config/gorm.go`) lalu schema di-reset dan dibuat ulang dengan bigint. **Fix-list DROID.md terbaru (soft delete): SEMUA tabel punya `deleted_at` timestamptz (index) seperti `documents` — tidak ada hard delete lagi.** GORM membaca `deleted_at IS NULL` otomatis di query builder; query raw SQL (chat repository, ragdiag, cilo-admin) memfilter eksplisit. Slot unik dibebaskan saat hapus agar bisa dipakai ulang (fix-list DROID.md terbaru): setiap field unik **tetap terisi** dan diberi suffix `_deleted_on_<epoch>` — `categories.name` & `categories.code`, `quick_chat_categories.name`, `quick_chats.shortcut`, dan `conversations.code` (`code` tidak pernah di-null/dikosongkan). Menghapus percakapan kini soft-delete (pesan & sitasi tetap terparkir, feedback tetap bertahan seperti sebelumnya).

**Kelompok 1 — Pengguna dan Master**

1. **cilo.users** — `id` bigint PK auto-increment, `sso_id` varchar unik, `nik` varchar(64) **NOT NULL unik** (index penuh `users_nik_unique` — fix-list DROID.md "untuk nik table users, not null dan unique"; admin bootstrap memakai `admin:<ADMIN_EMAIL>`), `name` varchar, `unit` varchar, `role` (default `ADMIN`), `is_active` bool, `created_at`, `updated_at`. **Fix-list DROID.md: tabel ini kini khusus admin (role ADMIN)** — role EMPLOYEE di-takeout; identitas pegawai TIDAK lagi disimpan ke tabel ini melainkan **bypass dari token JWT** (klaim `nik`, `email`, `name` — untuk token eksternal C-Office: lumen-jwt `sub`/`name`, atau `data:{fullname,email,nik}`). Baris EMPLOYEE lama dihapus saat migrasi boot.
2. **cilo.categories** — `id`, `code` varchar unik format `KAT-001`, `name` varchar unik, `contact_name` varchar, `phone` varchar (`08xx-xxxx-xxxx`), `service_hours` varchar, `description` text, `status` (`AKTIF`|`NONAKTIF`), `color` varchar, `icon` varchar, `is_default` bool, `created_at`, `updated_at`. Kontak yang tampil di kartu kontak bila AI tidak bisa menjawab.
3. **cilo.quick_chat_categories** — `id`, `name` varchar unik, `sort_order` int, `created_at`. Tag filter Master Chat Cepat.
4. **cilo.quick_chats** — `id`, `category_id` FK quick_chat_categories (SET NULL), `shortcut` varchar unik diawali `/`, `title` varchar (label chip), `message` text (pertanyaan/balasan instan), `usage_count` int, `status` (`AKTIF`|`NONAKTIF`), `created_at`, `updated_at`.
5. **cilo.system_settings** — `id` smallint PK (selalu 1), `threshold` int default 50 (skala kemiripan cosine 0–100; lihat langkah alur RAG 5), `timeout_seconds` int default 5, `page_size` int default 10, `updated_by` FK users, `updated_at`. **Baris tunggal.**

**Kelompok 2 — Percakapan**

6. **cilo.conversations** — `id`, `code` varchar unik format `CB-00001`, `nik` varchar(64) NOT NULL (index; **fix-list DROID.md: pengganti `user_id`** — NIK dari bypass token JWT pegawai, bukan dari tabel users), `user_name` varchar(255) (snapshot nama pegawai saat percakapan dibuat, untuk tampilan admin & sapaan replay welcome), `category_id` FK categories (boleh kosong; diperbarui dari kategori sitasi jawaban terakhir — fix-list riwayat: title riwayat = kategori yang sedang dibahas), `status` (`TERJAWAB`|`SEBAGIAN`|`TIDAK_TERJAWAB`), `total_messages` int, `topic` varchar(120) (label pembahasan awal hasil LLM-1, dibuat sekali per percakapan — fix-list riwayat: message riwayat = pembahasan, bukan kategori), `started_at`, `ended_at`, `created_at`.
7. **cilo.messages** — `id`, `conversation_id` FK conversations (CASCADE), `sender` (`USER`|`BOT`), `text` text, `image_url` varchar(512) (URL Cloudinary **atau referensi permanen `minio://<bucket>/<key>`** lampiran gambar pesan USER — presign ulang tiap kali riwayat dibaca bila MinIO aktif; kolom tambahan untuk chat upload image DROID.md), `source` (`SHORTCUT`|`CACHE`|`FAQ`|`RAG`|`FALLBACK`; kosong untuk pesan USER), `quick_chat_id` FK (nullable), `faq_id` FK (nullable), `confidence` numeric(5,2), `unanswered` bool, `cache_hit` bool, `api_call` bool, `error` bool, `error_message` text, `latency_ms` int, `tokens_in` int, `tokens_out` int, `created_at`.
8. **cilo.message_citations** — `id`, `message_id` FK messages (CASCADE), `chunk_id` FK document_chunks (nullable), `faq_id` FK faqs (nullable), `document_title` varchar, `document_version` varchar, `page_number` int (halaman chunk sumber; dari chunker meta-aware yang membaca marker `[page N]` PDF), `bab` varchar (heading "BAB …" terakhir sebelum chunk), `pasal` varchar (heading "Pasal …" terakhir), `snippet` text (kutipan paragraf — chunk satu paragraf digabung **tanpa mengulang overlap 150 karakter** chunker, lalu dipotong 300 karakter **di batas kata + elipsis**, `helper.JoinChunkContents` + `helper.TruncateWords`), `position` smallint (**nomor tampil sitasi 1..N yang berurutan** — sama dengan penanda `[n]` di teks jawaban; baris yang tidak dipersist seperti sitasi kontak tidak meninggalkan lubang nomor). Metadata sitasi dibekukan saat menjawab agar tetap terbaca meski sumber dihapus.

**Kelompok 3 — Knowledge Base**

9. **cilo.documents** — `id`, `title` varchar, `category_id` FK categories, `version` varchar default `v1.0`, `description` text, `file_name` varchar, `s3_key` varchar (Cloudinary public_id **atau object key MinIO**), `file_url` text (secure_url Cloudinary **atau referensi permanen `minio://<bucket>/<key>`** yang di-presign singkat oleh worker saat ingest — kolom tambahan, disetujui), `mime_type` varchar, `size_bytes` bigint, `checksum_sha256` char(64), `status` (`PERLU_DIPROSES`|`DIPROSES`|`AKTIF`|`NONAKTIF`|`GAGAL`), `uploaded_by` FK users, `created_at`, `updated_at`, `deleted_at` (soft delete).
10. **cilo.document_chunks** — `id`, `document_id` FK documents (CASCADE), `chunk_index` int, `page_number` int (halaman pembuka chunk; diisi worker ingest dari marker `[page N]` PDF — 0 untuk docx/xlsx/txt, fix-list DROID.md), `bab` varchar (heading "BAB …" terakhir saat chunk dibuka), `pasal` varchar (heading "Pasal …" terakhir), `content` text, `token_count` int, `embedding` vector(768). Embedding menyatu di baris chunk (tanpa tabel terpisah), index HNSW cosine.
11. **cilo.ingest_jobs** — `id`, `document_id` FK documents (CASCADE), `status` (`ANTRE`|`BERJALAN`|`SELESAI`|`GAGAL`), `attempt` smallint, `error_message` text, `started_at`, `finished_at`, `created_at`.
12. **cilo.faqs** — `id`, `question` text, `answer` text, `category_id` FK categories, `status` (`AKTIF`|`PERLU_TINJAUAN`|`NONAKTIF`), `embedding` vector(768), `embedded_at`, `reviewed_at`, `created_by`, `updated_by` FK users, `created_at`, `updated_at`. Embedding menyatu di baris FAQ, index HNSW cosine.

**Kelompok 4 — Sistem**

13. **cilo.audit_logs** — `id` **bigint** PK autoincrement, `user_id` FK users, `action` varchar, `module` (`PERCAKAPAN`|`KNOWLEDGE_BASE`|`PENGATURAN`|`SISTEM`), `entity_type` varchar, `entity_id` varchar, `detail` jsonb, `result` (`BERHASIL`|`GAGAL`), `ip` inet, `created_at`.
14. **cilo.notifications** — `id`, `user_id` FK users (kosong = semua admin), `type` (`INDEKS_SELESAI`|`INDEKS_GAGAL`|`FAQ_PERLU_TINJAUAN`|`SISTEM`), `title` varchar, `body` text, `entity_type`, `entity_id` bigint (nullable), `is_read` bool, `created_at`, `read_at`.

**Migrasi & index** (`config/gorm.go`): tabel lama (`chunk_embeddings`, `citations`, `feedbacks`, `settings`, `admins`) di-drop; bila layout lama terdeteksi (`messages` tanpa kolom `sender`) schema di-reset lalu ke-14 tabel dibuat ulang via AutoMigrate. Index tambahan: HNSW cosine `document_chunks_embedding_hnsw` & `faqs_embedding_hnsw`, partial unique `quick_chats_shortcut_unique`, `users_nik_unique` (unik penuh), `categories_code_unique`, `conversations_code_unique`. Pasca-AutoMigrate, semua FK sisa di `cilo.feedbacks` di-drop (fix-list: `feedbacks.message_id` kolom polos tanpa FK — rating bertahan saat percakapan/pesan dihapus). Migrasi fix-list users-admin-only sebelum AutoMigrate: `conversations` & `feedbacks` dapat kolom `nik` (+ `user_name` di conversations), backfill `nik = COALESCE(NULLIF(u.nik,''),'sso:'||u.sso_id)` + `user_name = u.name` dari `users` lama, `SET NOT NULL`, lalu `DROP COLUMN user_id`; baris `users` role EMPLOYEE dihapus; `users.nik` kosong di-backfill `admin:<sso_id>` lalu `SET NOT NULL` dan partial index diganti index unik penuh. **pgvector wajib** — bila ekstensi `vector` tidak tersedia, boot berhenti (`log.Fatal`), bukan lanjut tanpa vektor.

**Seed knowledge base DI-TAKEOUT (fix-list DROID.md terbaru: "tolong takeout seed-nya (tanpa menghapus datanya)")**: boot **tidak lagi menjalankan seed apa pun** — tidak ada kategori/dokumen/FAQ/quick chat yang dibuat oleh boot (`config/seed_knowledge.go` dan embed `docs/knowledge.go` dihapus). **Data yang sudah ada di database tidak pernah disentuh/dihapus** oleh perubahan ini dan tetap melayani trafik; konten knowledge base baru dikelola sepenuhnya dari UI admin (upload dokumen, FAQ, quick chat). Bootstrap core tetap INSERT-ONLY: baris admin `users` (sso_id = `ADMIN_EMAIL`, role `ADMIN`) dan satu baris `system_settings` (id 1, threshold 50, timeout 5, page_size 10). **Pemrosesan lokal di boot tetap ada** — `ingest.ProcessPending` (`app/ingest/pending.go`) berjalan sekali setelah worker loop menyala, murni RECOVERY (tidak pernah membuat baris): mengindeks dokumen `PERLU_DIPROSES`/`DIPROSES` (stuck) hasil upload admin dan meng-embed FAQ AKTIF/PERLU_TINJAUAN yang embedding-nya NULL (NONAKTIF tidak pernah dicari → tidak di-embed), lewat jalur `Process()` yang sama dengan job antrean (update status, notifikasi, counter, bump kb_version). Alasan: Redis bersama bisa dikosongkan konsumen lain (deployment lama di VPS yang mem-pop job berisi id dokumen yang tak dikenalnya) dan BRPOP bersifat destruktif (job yang hilang saat crash tidak pernah kembali) — recovery DB-based ini menutup keduanya. Dokumen `GAGAL` sengaja tidak diulang otomatis (admin menekan "Indeks Ulang") agar file rusak tidak men-spam notifikasi tiap boot. Arsip konten seed lama (kategori KAT-005/006/007, 7 PDF CTOD/PP/TM, FAQ 8, quick chat 4+3) tersimpan di riwayat git (commit `da0216e`) dan salinan PDF tetap ada di repo; data tersebut kini hidup di database dev dan dikelola via admin.

---

## 3. Kontrak API (cilo-api, prefix `/v1`)

Envelop respons (helper, api-mobile.md): `{ "status": "success", "message": "ok", "data": <payload> }`; error: HTTP non-2xx dengan `{ "status": "error", "message": <pesan>, "data": [] }`. Endpoint terpaginasi menyarangkan meta DI DALAM `data`: `{"meta": {page, page_size, total, total_pages}}` (fix-list DROID.md: kembali ke penamaan semula). Pagination query hanya `page` (1-based) — **`page_size` bukan param**: baris per halaman diambil dari `system_settings.page_size` (cache Redis, diubah lewat PUT /v1/admin/settings).

### Health
- `GET /health` → `{status:"ok"}` ; `GET /version` → `{version:"1.0.0", service:"cilo-api"}`

### Auth
- `POST /api/v1/auth/admin/login` **(dilayani cilo-admin, fullstack)** `{email}` (tanpa password) → `{token, admin:{id,name,email,role}}` (`email` = `ADMIN_EMAIL`, baris `users.sso_id` role `ADMIN`). Rate limit via Redis: 10 percobaan / 15 menit / IP. Gagal login → audit_logs module `SISTEM` result `GAGAL`.
- `POST /v1/auth/sso` (portal) body `{sso_token}` atau dev-mode `{email,name,nik,unit}`. **Fix-list DROID.md: users ADMIN-only → SSO TIDAK lagi upsert baris user.** Jika `SSO_DEV_MODE=true`: `nik` **wajib** (selain email & nama — error bila kosong), token dibuat langsung dari payload (`sub=nik`). Jika false: validasi `sso_token` dengan GET `SSO_BASE_URL` + header `Authorization: Bearer SSO_API_KEY`; gagal → 401; identitas (nik/email/name) diambil dari respons SSO. → `{token, user:{sso_id,nik,name,email,unit,role}}` — user di sini **identitas token**, bukan baris DB.
- `GET /v1/auth/me` (Bearer, role user) → `{user}` — dibaca dari klaim JWT (tanpa query DB); token lama tanpa klaim `nik` ditolak 401 (login ulang).

JWT HS256 claims: `sub` (= NIK untuk token user / id bigint admin sebagai string), `role` (`admin`/`user`), `sso_id`, `name`, `email`, `nik`, `exp`. Middleware: `AdminAuth` & `UserAuth` (cek role), `MobileAuth` (lihat Mobile) di `middleware/auth.middleware.go`.

### Admin (semua dilayani **cilo-admin** di prefix `/api/v1`, envelope `{success,message,data,meta}` sama; aksi tulis mencatat audit_logs dengan module/result enum; bearer JWT admin HS256 rahasia bersama cilo-api)
- Documents:
  - `GET /api/v1/admin/documents?search=&category_id=&status=&page=` → list + meta (status enum `PERLU_DIPROSES`|`DIPROSES`|`AKTIF`|`NONAKTIF`|`GAGAL`)
  - `POST /api/v1/admin/documents` **multipart**: `file` + fields `title,category_id,version,description` → upload ke penyimpanan aktif (Cloudinary bila `CLOUDINARY_URL` terisi → folder `cilo/documents`; selain itu MinIO bila `MINIO_*` terisi → folder `chatbot/documents` — fix-list DROID.md "minio") (resource_type auto, maks 10MB, ekstensi pdf/doc/docx/xls/xlsx/txt) → insert document `status=PERLU_DIPROSES` (s3_key = public_id/object key, file_url = secure_url Cloudinary atau referensi `minio://<bucket>/<key>`, checksum_sha256 dari etag Cloudinary/sha256 bytes MinIO) → insert `ingest_jobs` `ANTRE` → `LPUSH chatbot:worker:ingest {"document_id":"<bigint>","action":"ingest"}` → 201 **objek dokumen langsung** (tanpa pembungkus `{document:...}`). **Penolakan penyimpanan** (mis. `File size too large. The maximum is 10485760 bytes`) dikembalikan 422 dengan **pesan asli penyedia**, bukan 500 generik.
  - `GET/PUT/DELETE /api/v1/admin/documents/:id` (PUT tanpa file; DELETE soft delete + hapus aset sesuai barisnya — URL `minio://` menghapus objek MinIO, selain itu destroy Cloudinary `s3_key` — + hapus chunks)
  - `POST /api/v1/admin/documents/:id/reindex` → hapus chunks lama, status `PERLU_DIPROSES`, insert `ingest_jobs` baru, push job ulang → `{document_id, status}`
- FAQs: `GET/POST /api/v1/admin/faqs` (+`search`,`status`), `GET/PUT/DELETE /api/v1/admin/faqs/:id`. Create/update **tidak lagi memanggil Gemini dari aplikasi admin** (fullstack split): perubahan teks mendorong job `{"faq_id":"<bigint>","action":"faq_embed"}` ke `chatbot:worker:ingest` lalu menaikkan `chatbot:kb:version` (cache jawaban digugurkan); worker di cilo-api mengisi `faqs.embedding` + `embedded_at` via LLM-2. Gagal embedding tidak memblokir tersimpannya FAQ (baris tanpa vektor dilewati pencarian semantik). Status enum `AKTIF`|`PERLU_TINJAUAN`|`NONAKTIF`.
- Conversations: `GET /api/v1/admin/conversations?search=&page=` (search pada `code`/`user_name`/`nik` — snapshot di baris percakapan, tanpa JOIN users; respons menyertakan `nik`,`user_name`,`user_nik`), `GET /api/v1/admin/conversations/:id` → `{conversation, messages:[{...message, citations:[]}]}`
- Audit: `GET /api/v1/admin/audit-logs?module=&action=&result=&start=&end=&page=` (`result` juga menerima alias `status`)
- Categories: `GET/POST /api/v1/admin/categories`, `GET/PUT/DELETE /api/v1/admin/categories/:id` (kode otomatis `KAT-00x` bila kosong; kategori yang masih dipakai dokumen/FAQ → 409; status `AKTIF`|`NONAKTIF`). **Mirror kategori quick chat (fix-list terbaru: "apabila ada perubahan CRUD dari kategori master data, maka kategori quick chat juga (walaupun tidak related di DB)"):** tabel `categories` dan `quick_chat_categories` tidak berelasi — tautannya NAMA (case-insensitive, sama persis). CREATE kategori master → kategori quick chat bernama sama dibuat (`sort_order` lanjut); RENAME → pasangannya ikut di-rename (nama baru sudah dipakai tag lain → rename dilewati; tanpa pasangan → dibuat); DELETE → pasangannya dihapus (FK melepas chip quick chat-nya via SET NULL, chip bertahan di grup "Lainnya"). Perubahan STATUS tidak di-mirror — visibilitas chip chat difilter cilo-api secara live (lihat endpoint welcome), jadi mengaktifkan ulang kategori master langsung memunculkan kembali chip-nya.
- Quick chats: `GET/POST /api/v1/admin/quick-chats` (payload: `category_id`, `shortcut` opsional `/xxx` unik, `title`, `message`, `status`), `PUT/DELETE /api/v1/admin/quick-chats/:id`. `GET` mengembalikan array polos.
- Quick chat categories: `GET/POST /api/v1/admin/quick-chat-categories`, `PUT/DELETE /api/v1/admin/quick-chat-categories/:id` (payload `{name, sort_order}`)
- Settings: `GET /api/v1/admin/settings` → `{threshold, timeout_seconds, page_size}` (baris tunggal); `PUT /api/v1/admin/settings` body parsial dengan kunci yang sama (threshold 0–100, timeout 1–300, page_size 1–100). Fix-list DROID.md: seluruh settings di-cache ke Redis (`chatbot:cache:system_settings`, tanpa TTL) dan disuntikkan middleware cilo-api ke setiap request — cache ditulis ulang setiap PUT dari cilo-admin; `page_size` menjadi satu-satunya sumber baris-per-halaman semua endpoint list (admin TS membaca cache yang sama), `threshold`/`timeout_seconds` dipakai alur chat tanpa membaca DB per request.
- Notifications (DROID.md menu 5): `GET /api/v1/admin/notifications?unread=1&page=` → `{notifications:[], meta}`, `GET /api/v1/admin/notifications/unread-count` → `{unread}`, `PUT /api/v1/admin/notifications/:id/read`, `PUT /api/v1/admin/notifications/read-all` (type enum `INDEKS_SELESAI`|`INDEKS_GAGAL`|`FAQ_PERLU_TINJAUAN`|`SISTEM`)
- Worker ingest: `GET /api/v1/admin/worker` → `{processed, failed, last_job_at, instances:[...]}` — dibaca langsung dari mirror Redis yang ditulis worker cilo-api setelah setiap job (`chatbot:worker:processed`, `chatbot:worker:failed`, `chatbot:worker:last_job_at`; heartbeat `chatbot:worker:heartbeat` TTL 15s menandai loop hidup). `instances` = hasil SCAN `chatbot:worker:node:{instance_id}` (telemetry per POD: `instance_id`, `version` otomatis dari build info/VCS revision tanpa env, `active_job`, `cpu_percent`, `memory_mb`, `uptime_seconds`, `started_at`, `last_finished_at`, `heartbeat_at` — TTL 15s, refresh 5s, docs/backend_worker_telemetry_spec.md) yang ditampilkan sebagai tabel **Monitoring Worker** (Instance/POD, Status, Job Aktif, CPU, Memori, Uptime, Terakhir Selesai, Versi Worker).
- Dashboard: `GET /api/v1/admin/dashboard` → `{total_conversations, answered, unanswered, cache_hits, shortcut_answers, fallback_answers, active_documents, inactive_documents, total_faqs, active_faqs, total_users, feedback_helpful, feedback_not_helpful, feedback_total, feedback_rate, recent_questions:[{id,question,category,time,answered}], daily_stats:[{date,total_conversations,total_messages}]}` (7 hari terakhir; metrik source dari `messages.sender='BOT'`; **`total_users` = `COUNT(DISTINCT nik)` dari `cilo.conversations`** karena pegawai tidak lagi punya baris users; cache Redis `chatbot:cache:dashboard` 60 detik).

### Portal (UserAuth)
- `POST /v1/chat/` (alias `POST /v1/chat/messages`, kontrak DROID.md) `{conversation_id?, message}` → membuat/melanjutkan conversation (`code` = `CB-00001` berurutan, `started_at` diisi), simpan message USER, jalankan RAG (bagian 4), balas:
  ```
  {
    conversation_id, message_id, sender:"BOT", answer, answered, source,
    confidence, bubbles:[{type:"text",text}|{type:"quick_chats",quick_chats:[]}|{type:"quick_chat_groups",quick_chat_groups:[{id,name,quick_chats:[]}]}|{type:"contact",text,contact}],
    citations:[{source_type,document_title,document_version,page_number,bab,pasal,snippet,score}],
    contact_card, created_at
  }
  ```
- `POST /v1/chat/` **multipart/form-data** (chat upload image, DROID.md): field `image` (jpg/png/webp, maks 5MB, wajib) + `message` opsional + `conversation_id` opsional. Gambar diunggah ke penyimpanan aktif (Cloudinary folder `cilo/chat-images`, atau MinIO folder `chatbot/chat-images` dengan referensi `minio://` di `messages.image_url` yang di-presign saat riwayat dibaca), URL/referensi disimpan di `messages.image_url`. Bila ada teks → teks tetap menjalankan pencarian konteks (multi-sumber: FAQ dan chunk dokumen yang lolos threshold dikutip bersama, fix-list sitasi multi-sumber) dan konteks + gambar dikirim bersama ke LLM-1 (multimodal, inlineData base64); bila tanpa teks → jawaban murni dari gambar. Pesan bergambar tidak memakai cache Redis dan tidak memicu fallback kartu kontak ( gambarnya sendiri menjadi konteks jawaban).
- `GET /v1/chat/conversations?page=&page_size=&search=` → riwayat user terpaginasi untuk infinite scroll (api-mobile.md): `data` = `{"conversations": [{id,code,title,message,status,last_message_at,message_count}], "meta": {page, page_size, total, total_pages}}` (**fix-list terbaru: param `page_size` opsional, default literal 10, clamp 1..100 — BUKAN dari `system_settings`**). **Fix-list terbaru (`search`):** pencarian case-insensitive atas **label topik** (`conversations.topic`), **kode percakapan** (`CB-#####`), atau **teks pesan apa pun** di dalam percakapan (EXISTS ke `messages.text`) — kosong = riwayat penuh; total di `meta` mengikuti hasil pencarian. **Fix-list riwayat (menggantikan item 11 lama):** `title` = **topik yang dipilih/dibahas** — percakapan yang DIBUKA dengan pilihan chip kategori quick chat ber-title **nama kategori yang dipilih** (mis. "Time Management"; pilihan eksplisit user menang atas kategori sitasi — fix-list DROID.md "user pilih 'Time Management' tapi title 'Umum' atau 'Peraturan Perusahaan'"; bucket sintetis "Lainnya" tetap turun ke rantai normal), selain itu kategori pengetahuan dari sitasi jawaban terakhir (`conversations.category_id`, diperbarui tiap jawaban bersitasi); bila percakapan di luar konteks pengetahuan (tanpa `category_id` — fallback, unanswered, atau baru sebatas pilih "Lainnya") title-nya **"Umum"** (fix-list DROID.md; tanpa fallback tag quick chat/pertanyaan lagi). `message` = **pembahasan awal, BUKAN nama kategori** — label topik buatan LLM-1 (`conversations.topic`, ≤8 kata, dibuat sekali dari pertanyaan pembuka + jawabannya), fallback pertanyaan quick chat pembuka (`quick_chats.message`), fallback teks pengguna pertama yang bukan pilihan kategori (pesan USER kedua dipakai bila pembuka adalah pilihan kategori chip/"Lainnya"), fallback terakhir "Percakapan layanan kepegawaian".
- `GET /v1/chat/conversations/:id?last_message_id=` → `{conversation, messages:[{id,sender,text,image_url,source,confidence,unanswered,cache_hit,created_at,bubbles,citations}]}` + `meta`. **Kursor `last_message_id` (item 2 + fix-list terbaru: "page sizenya default 10 & bukan dari system_settings (tanpa params page size)"):** pesan selalu diurut naik (`created_at ASC`) dalam window TETAP **10 pesan** — tanpa param page_size dan tanpa hubungan dengan `system_settings`; tanpa kursor respons = **10 pesan terbaru**, dan mengisi `last_message_id` (ID pesan acuan, opsional) mengembalikan 10 pesan yang **lebih tua dari pesan tersebut** — window stabil `(created_at, id)` sehingga pesan baru yang masuk saat pengguna menggulir tidak pernah menggeser urutan/menyebabkan duplikat seperti halnya offset `page`. `meta.page` selalu 1; klien mendeteksi awal riwayat dari window yang pendek (< 10 baris). Pesan acuan tidak ditemukan / bukan milik percakapan → 400. **Unduhan dokumen (item 3):** URL tidak dibekukan di `message_citations`, jadi setiap sitasi dokumen dipetakan ulang lewat `chunk_id` → `documents.file_url` yang masih hidup — tautan "Buka dokumen" di transkrip riwayat tetap berfungsi. **Bubble diputar ulang (`buildHistoryBubbles`):** transkrip memakai layout yang sama dengan chat langsung — balasan **fallback** direkonstruksi menjadi empat bagian (permintaan maaf, hint quick chat dengan label sebagai tautan, blok `quick_chat_groups`, lalu bubble `contact` **beserta `contact_card`**), penolakan ber-flag `no` pun direkonstruksi DENGAN bubble contact (fix-list terbaru: "flag no => contact card muncul"; baris penolakan lama yang tersimpan tanpa paragraf hint kontak tetap diputar ulang tanpa contact), dan sitasi FAQ tetap tampil karena pertanyaannya dibekukan di `document_title` (item 3). **Welcome di transkrip (item 2 conversations):** bila window yang dimuat menjangkau pesan TERSIMPAN pertama (window 10 terbaru dari percakapan pendek, atau halaman terakhir/tertua dari percakapan panjang), backend menyisipkan baris welcome sintetis di urutan paling awal: `{id: "00000000-0000-0000-0000-000000000000", sender: "BOT", is_welcome: true, bubbles: [greeting, intro], created_at: waktu percakapan dibuat}` — greeting memakai nama depan pemilik percakapan. Welcome TIDAK disimpan di DB (hanya disintesis saat baca); klien harus melewatkannya saat memilih kursor `last_message_id` dan menganggap awal riwayat tercapai (`has_older=false`) saat `is_welcome` ada.
- `DELETE /v1/chat/conversations/:id` → hapus percakapan milik user login beserta pesan & sitasinya (cascade; DROID.md). Bukan pemilik → 404. **Fix-list DROID.md (feedback tidak ikut terhapus): baris `cilo.feedbacks` TIDAK punya FK ke `messages` lagi — menghapus percakapan/pesan meninggalkan rating sebagai baris yatim yang tetap dihitung di agregat kepuasan dashboard admin.**
- `POST /v1/chat/feedback` `{message_id, rating, note?}` (fix-list DROID.md: rating puas/tidak puas **boolean**) → `{message_id, rating, note}`. `rating` = `true` (puas) | `false` (tidak puas) — **bukan string enum**; hanya jawaban BOT dari percakapan milik requester yang boleh dinilai — **terjawab MAUPUN tidak terjawab/fallback sama-sama bisa dinilai** (fix-list terbaru DROID.md: "untuk feedback, jika baik terjawab maupun tidak terjawab chatnya lebih baik ditampilkan saja" — pembatasan lama "Jawaban yang tidak terjawab tidak dapat dinilai" dihapus; sinyal tidak puas atas fallback justru berguna bagi tim HR), pesan/user lain → 404, bukan jawaban BOT → 400. Satu baris per pesan (`cilo.feedbacks`, unique `message_id`, kolom `rating` boolean) — vote kedua **memperbarui** rating (upsert). Riwayat percakapan mengembalikan rating tersimpan sebagai `messages[].feedback` (boolean; prompt tidak muncul lagi untuk jawaban yang sudah dinilai — termasuk `false`); agregat kepuasan (`feedback_helpful`/`feedback_not_helpful`/`feedback_rate`) tampil di dashboard admin. Data lama varchar `PUAS`/`TIDAK_PUAS` (dan `BERGUNA`/`TIDAK_BERGUNA`) dikonversi otomatis ke boolean saat migrasi boot.
- `GET /v1/portal/welcome` → `{greeting, intro, quick_chats, quick_chat_groups}` — pesan pembuka percakapan baru (DROID.md): sapaan memakai nama depan user login ("ARIF RACHMAN" → "Halo, Arif! 👋"), plus quick chat aktif. **Quick chat dua tingkat (item 9 + item 1):** `quick_chat_groups` berisi `[{id, name, quick_chats:[]}]` per tag Master Chat Cepat — chip tanpa kategori masuk grup "Lainnya" di akhir (grup "Lainnya" yang kosong disembunyikan, tetapi **kategori nyata tetap tampil meski belum punya quick chat** (seed "Peraturan Perusahaan", DROID.md item 4: chip-nya tetap dipilih, membuka ajakan topik, lalu pengguna langsung bertanya dan dijawab dengan sitasi dokumen)) — klien **selalu** menampilkan chip **kategori** dulu (**termasuk saat hanya ada satu kategori**, item 1: welcome, fallback error, dan jawaban sukses); `quick_chats` flat tetap disertakan untuk klien teks sederhana. **Ranking & limit chat (fix-list terbaru):** di permukaan CHAT hanya **5 grup kategori** dan **5 quick chat per grup / flat** yang dikirim ("hanya menampilkan 5 data saja (untuk admin sesuaikan)" — listing admin di cilo-admin tetap penuh & ter-paginasi). Urutan grup = **`sort_order, name`** kategori quick chat (fix-list terbaru: "diurutkan berdasarkan sort order di quick chat categories"). Urutan quick chat = **`usage_count` terbanyak** → termutur (usia). **Visibilitas kategori master (fix-list terbaru):** kategori quick chat yang bernama terkait (sama persis case-insensitive, atau saling-mengandung untuk nama ≥3 karakter — relasi yang sama dengan `tagNameMatchesCategory`) dengan kategori master berstatus **NONAKTIF** TIDAK muncul di chat, dan quick chat di bawahnya juga tidak (flat maupun dalam grup) — tag tanpa pasangan kategori master tetap tampil. Query: `ListRankedQuickChats` / `ListRankedQuickChatCategories` / `ListRankedQuickChatsByCategoryID`; ranking + filter yang sama dipakai bubble fallback, penolakan, follow-up, replay riwayat, dan bubble topik. Memilih kategori mengirim NAMA kategori sebagai pesan teks lewat `POST /v1/chat` (item 1 conversations; bukan expand inline, bukan route terpisah).
- **Topik kategori via `POST /v1/chat` (item 1 conversations):** pesan yang sama persis dengan nama kategori quick chat (case-insensitive; "Lainnya" = bucket chat cepat tanpa kategori) dijawab dengan **bubble topik** dan **tersimpan di DB** (kecuali welcome): (bubble user) teks nama kategori → (bubble bot 1) `Halo, <Nama Depan>! Siap, seputar <Kategori> ya 😊🚆` → (bubble bot 2) **kategori punya quick chat:** bubble `quick_chats` `Kamu dapat menanyakan <A>, <B>, hingga <C>:` disertai chip quick chat kategori (gabungan judul gaya Indonesia: 2 item "A dan B", 3+ item "A, B, hingga C"); **kategori tanpa quick chat:** bubble teks ajakan terbuka saja (`Di KAI Commuter ada cukup banyak aturan dan dokumen kepegawaian nih. … Ceritain aja, biar Cilo bantu carikan ya!`). Pesan bot disimpan `source=SHORTCUT` (jawaban instan, tanpa RAG/cache), percakapan +2 pesan; replay riwayat memasang ulang chip dengan mencocokkan judul yang dibekukan di teks (chip terdegradasi jadi teks bila quick chat-nya dinonaktifkan). Deteksi kategori berjalan SETELAH cek pintasan `/xxx` dan SEBELUM cache Redis/vektor.
- `GET /v1/portal/quick-chats` → aktif, urut `created_at` (tanpa auth, untuk layar login)
- `GET /v1/portal/contacts` → kategori `AKTIF` sebagai `ContactCard` (`code,name,contact_name,description,phone,service_hours,color,icon,is_default`) (tanpa auth)
- `GET /v1/portal/config` → `{app_name, app_description}` (tanpa auth)

CORS allow origins dari `CORS_ORIGINS`.

### Mobile (MobileAuth — path untuk aplikasi Flutter, DROID.md)
Middleware `MobileAuth` mengikuti pola coffice-chatbot (smart JWT):
1. **Token eksternal C-Office didahulukan, TANPA verifikasi signature** — dua bentuk payload diterima: **lumen-jwt (SSO C-Office asli)** `{iss:"lumen-jwt", sub:<nik>, name:<fullname>, iat, exp, menu, type, sts}` (identitas pada klaim standar: `sub` = NIK, `name` = fullname, tanpa email) dan **bentuk legacy** `{iat,jti,iss,nbf,exp,data:{fullname,email,nik,userRole}}` (juga menerima bentuk flat `{fullname,email,nik,userRole}`); NIK wajib tidak kosong (`nik` eksplisit menang atas `sub`, `fullname` menang atas `name`). **Fix-list DROID.md: identitas TIDAK lagi dipetakan/di-upsert ke `cilo.users`** — `{nik, name=fullname|name, email}` dipakai langsung sebagai identitas requester (bypass), percakapan & feedback berkunci `nik` tersebut.
2. **Fallback token internal** (HS256 terverifikasi, role `user`) — token hasil `POST /v1/auth/sso`, sehingga portal web bisa memanggil endpoint yang sama.

Endpoint (handler sama dengan portal, identitas dari `resolveRequester`). **Base URL kanonik (api-mobile.md): `/api/v1/mobile/chatbot`** — setiap endpoint di bawah juga terdaftar di path tersebut dan dikelompokkan pada kategori/tag **Mobile (Campion)** di Swagger & Postman; prefix legacy `/v1/mobile` (dan cermin `/api/v1/mobile`) tetap dilayani sebagai alias:
- `GET /api/v1/mobile/chatbot/welcome` — **endpoint pertama** saat percakapan baru dimulai (DROID.md): `{greeting, intro, quick_chats, quick_chat_groups}`. Nama disapa dari `fullname` token: nama depan title-case ("ARIF RACHMAN" → "Halo, Arif! 👋"), disediakan oleh BE (bukan command pintasan). Urutan tampil di klien: greeting → loading sedikit → intro → loading → **chip kategori quick chat (item 9 + item 1, selalu termasuk saat satu kategori)**. Payload memakai ranking & limit chat yang sama dengan portal (maks 5 grup / 5 chip; grup urut `sort_order`, chip urut `usage_count` terbanyak).
- `POST /api/v1/mobile/chatbot/chat` dengan `message` = **nama kategori quick chat** → bubble topik (item 1 conversations) — alur, teks, dan persistensi sama dengan `POST /v1/chat` (bubble user nama kategori → bubble sapaan → bubble `Kamu dapat menanyakan …:` + chip, atau dua bubble teks saja bila kategori tanpa quick chat).
- `POST /api/v1/mobile/chatbot/chat` `{conversation_id?, message}` atau multipart (`image` + `message` opsional) → sama dengan `POST /v1/chat/` (alur RAG bagian 4, respons `bubbles[]`)
- `GET /api/v1/mobile/chatbot/conversations?page=` → riwayat terpaginasi, `data` = `{"conversations": [...], "meta": {page, page_size, total, total_pages}}`; baris sama dengan portal (`title` kategori yang dibahas + `message` pembahasan awal — fix-list riwayat)
- `GET /api/v1/mobile/chatbot/conversations/:id?last_message_id=` → transkrip terkursor, `data` = `{conversation, messages, meta}` (urut naik, window 10 pesan, item 2); kursor `last_message_id` sama dengan endpoint portal
- `DELETE /api/v1/mobile/chatbot/conversations/:id` → hapus percakapan milik user (cascade pesan + sitasi; DROID.md)
- `POST /api/v1/mobile/chatbot/feedback` `{message_id, rating, note?}` → aturan sama dengan `POST /v1/chat/feedback` (fix-list DROID.md: feedback dari Flutter)

### Dokumentasi API (Swagger & Postman, DROID.md)
- `GET /swagger` — Swagger UI (HTML ringan, asset dari CDN unpkg)
- `GET /swagger.json` — spesifikasi OpenAPI 3.0.3 lengkap (semua endpoint + schemas), di-serve dari `cilo-api/docs/openapi.json` via `//go:embed`
- `cilo-api/docs/postman_collection.json` — koleksi Postman siap pakai: variabel `base_url`/`admin_token`/`user_token`/`admin_email`; test script pada Login Admin & Login SSO otomatis menyimpan token ke variabel

### Dokumen pendamping (folder `docs/`)
- `docs/SPEC.md` (dokumen ini) — spesifikasi lengkap: arsitektur, 14 tabel, kontrak API, alur RAG, alur ingest.
- `docs/prompt.md` — semua instruction prompt LLM-1/LLM-2 + aturan paska-proses sitasi.
- `docs/status.md` — arti setiap status/enum di DB dan badge UI admin.
- `docs/REDIS.md` — daftar kunci Redis, TTL, dan pemakainya.
- **`docs/score.md` — skor & akurasi RAG:** cara skor cosine dihitung, mengapa target "85%" adalah target AKURASI JAWABAN (bukan angka threshold — threshold terkalibrasi di kisaran 45–65 pada skala yang dipakai), perbaikan sisi kode (taskType embedding FAQ, ukuran chunk, hybrid search, reranker, query enrichment), perbaikan sisi data/logic (FAQ berbahasa pegawai, kategori, judul, heading), serta prosedur pengukuran (`tools/ragdiag` + golden set 30–50 pertanyaan) dengan metrik hit-rate/recall/answer accuracy.

---

## 4. Alur RAG (cilo-api `POST /v1/chat/`)

1. **Pintasan chat cepat** (DROID.md flowchart A.2): bila pesan persis sama dengan `shortcut` quick chat aktif (mis. `/tm-ringkas`) → balas INSTAN dengan `message` (templat), tandai pesan `source=SHORTCUT`, naikkan `usage_count`, selesai (tanpa cache/RAG/LLM). **Item 3:** portal & mobile mengirim **`title` quick chat (pertanyaan yang ditanyakan), bukan `message` ataupun `/shortcut`**, saat pengguna memilih kategori quick chat / chip quick chat — bubble pengguna menampilkan apa yang ditanyakan dan balasan bot mengikuti alur RAG/fallback yang sama (solved atau fallback error); `message` (teks pertanyaan) maupun `shortcut` tetap berjalan bila diketik manual oleh user sebagai teks biasa. **Item 11:** setiap pesan USER dicocokkan ke quick chat aktif lewat `title` **atau** `message` **atau** `shortcut` (case-insensitive); bila cocok, `messages.quick_chat_id` pesan itu diisi — inilah tautan yang dipakai riwayat untuk menamai percakapan dengan **kategori** quick chat.
2. Cek cache Redis `chatbot:ans:<sha256(message trim+lower)>` TTL 600s → jika ada, pakai jawaban cached (tetap simpan messages & citations; pesan BOT ditandai `source=CACHE`).
2b. **Jawaban terbukti lintas user (fix-list DROID.md: "apabila ada chat yang sudah terjawab dan sesuai kategori & sitasi ... saat user lain mengirimkan keyword yang sama, maka akan terjawab setidaknya sama")**: cache Redis hanya hidup 600 detik — penyimpanan tahan lama adalah `messages` + `message_citations` itu sendiri. Saat cache meleset, `FindProvenAnswer` mencari pesan BOT `source=RAG`, answered (bukan unanswered/error), yang pesan USER tepat sebelumnya di percakapan yang sama ternormalisasi SAMA dengan pertanyaan masuk (lowercase + spasi beruntun diratakan; SQL `LOWER(BTRIM(REGEXP_REPLACE(q,'\s+',' ','g')))`), dan masih punya ≥1 sitasi dokumen yang chunk-nya menempel di dokumen **AKTIF** non-deleted (`deleted_at IS NULL`). Yang dipilih bukan sekadar yang terbaru — **"setidaknya sama atau lebih ditingkatkan akurasinya, bukan berdasarkan rating tapi confidence"**: di antara kandidat yang menang adalah **confidence tertinggi → terbaru** (rating feedback tidak berperan di sini; confidence adalah skor kecocokan retrieval jawaban aslinya). Balasan itu di-replay: teks jawaban sama, sitasi di-freeze ulang ke pesan BOT baru dengan URL dokumen live (`DocumentURLsByChunkIDs`), `source=CACHE`, `cache_hit=true`, tanpa token (tidak menyentuh LLM-2/LLM-1), lalu ditulis ke cache Redis agar hit berikutnya instan. Jawaban intent kontak TIDAK di-replay (teks penutupnya membeku per percakapan; saring via `trailingContactHint`), jalur gambar tetap digenerate per request, dan pertanyaan yang sama setelah dokumen sitasinya dinonaktifkan otomatis kembali ke alur RAG penuh.
3. Embed pertanyaan via LLM-2 (Gemini embedding, output 768 dimensi).
4. Pencarian vektor (pgvector, operator `<=>`, cosine) di `cilo.document_chunks.embedding` (join `documents` status `AKTIF`, limit 10 — docs/score.md §3.6: kandidat lebih banyak, seleksi yang memangkas) dan `cilo.faqs.embedding` (limit 3; **status `AKTIF` + `PERLU_TINJAUAN`** — FAQ `NONAKTIF` tidak pernah dicari, item 1 chat). Bila embedding gagal, fallback ke pencarian FAQ keyword. **Pencarian hybrid (docs/score.md §3.3):** pencarian leksikal kini SELALU berjalan paralel dengan vektor; skor chunk digabung `max(skor_vektor, 0.7*skor_vektor + 0.3*skor_leksikal)` dengan `skor_leksikal` = proporsi istilah khas pertanyaan yang harfiah ada di judul+isi chunk — kandidat dengan istilah persis (nomor pasal, singkatan internal) naik peringkat tanpa menghukum kandidat murni-vektor; chunk yang hanya ditemukan leksikal masuk pool di `0.3*skor_leksikal` dan tetap harus lolos threshold. **Reranker LLM-1 (docs/score.md §3.4, checklist §7):** rerank berjalan **secara default, tanpa env** (fix-list: "golden set & rerank bisa disediakan tanpa perlu env") — `RAG_RERANK_ENABLED=false`|`0` adalah opt-out eksplisit untuk kendali biaya. LLM-1 menilai ulang **top-8** kandidat pasca-hybrid dan mengurutkan yang benar-benar menjawab ke depan sebelum seleksi (`rerankCandidates` + `Gemini.Rerank`); best-effort (gagal/kosong → urutan retrieval asli dipertahankan), berlaku di jalur teks & gambar. **Query enrichment (docs/score.md §3.5):** teks yang di-embed adalah pertanyaan DENGAN prefiks 2 giliran percakapan terakhir (`buildEmbedQuery`, maks 600 karakter) sehingga pertanyaan lanjutan yang menggantung tetap menemukan konteksnya; LLM-1 dan jalur keyword tetap memakai pertanyaan asli, dan kunci cache Redis meng-hash query yang diperkaya tersebut.
5. Ambang skor: baca `system_settings.threshold` (default 50). Kandidat dengan `score*100 >= threshold` dianggap cocok. **Skala skor = kemiripan cosine (1 − jarak pgvector) dalam persen**: pasangan pertanyaan↔konteks relevan umumnya 45–80, pertanyaan di luar konteks < 40 — itulah sebabnya 85 (default lama) mustahil tercapai dan dikalibrasi ulang ke 50 (chat fix: pertanyaan in-context wajib menghasilkan sitasi FAQ/dokumen; hanya di luar konteks yang fallback). **Komposisi sitasi (fix-list DROID.md — sitasi DOKUMEN multi-sumber):** SEMUA chunk dokumen yang lolos threshold dikutip BERSAMA — hingga 4 chunk (`selectRetrieval`) — menggantikan aturan lama "tepat satu sitasi". **FAQ TIDAK PERNAH menjadi sitasi (fix-list DROID.md: "tampil di bubble teks chat saja bukan masuk ke sitasi")** — FAQ terpilih masuk prompt sebagai konteks teks berlabel `[FAQ]` TANPA nomor sumber (hanya dokumen yang dinomori `[n]` — fix-list: "nomor sitasi jadi [n] dan bukan [Sumber n]"; system instruction eksplisit), sehingga pengetahuan FAQ muncul lewat teks jawaban di bubble chat. **Aturan status FAQ (tetap berdasarkan kategori, tidak keluar konteks):** (1) **AKTIF** — "faq lebih utama & paling dicari jadi lebih muncul (teks di chat, bukan sitasi)": slot FAQ diisi AKTIF dulu (skor terbaik dulu), PERLU_TINJAUAN menyusul sisa slot; (2) **PERLU_TINJAUAN** — FAQ tinjauan hanya dipertahankan bila minimal satu chunk dokumen ikut terpilih (chunk menjadi pemeriksa silang di dalam prompt); (3) **NONAKTIF** — tidak pernah tampil, "dokumen paling dicari" jadi sumber utama. **Prioritas FAQ AKTIF + tanpa sitasi (fix-list terbaru: "prioritas dari jawaban faq yang statusnya aktif, baru jawaban dari rag" dan "jawaban sudah dari faq (menurut aturan faq status aktif) maka tidak perlu sitasi"):** begitu FAQ **AKTIF** lolos threshold, LLM-1 SAMA SEKALI tidak dipanggil — `bestActiveFaq` (skor terbaik) + `faqDirectAnswer` mengirim jawaban tersimpan admin apa adanya (`source=FAQ`, `messages.faq_id` terisi, tanpa sitasi, tanpa token, kategori FAQ jadi anchor riwayat). FAQ **PERLU_TINJAUAN** tetap konteks pendukung prompt, dan jawaban yang hanya ditopang FAQ tinjauan KINI TETAP membawa sitasi dokumen chunk pembandingnya (aturan tanpa-sitasi hanya status AKTIF; jalur gambar memakai aturan yang sama karena modelnya masih bisa menjawab dari konteks FAQ AKTIF di samping foto). Konteks yang dikirim ke LLM-1 = `[FAQ]` AKTIF terpilih → chunk terpilih bernomor `[n]` → `[FAQ]` PERLU_TINJAUAN. **Jawaban sitasi verbatim (fix-list terbaru: "jawaban dari sitasi dokumen harus sama dengan tulisan yang ada di dokumen, kecuali jika user menanyakan opini atau rangkuman atau kesimpulan"):** system instruction teks & gambar memerintahkan LLM-1 menyalin kalimat ketentuan dokumen PERSIS (angka/ayat/istilah); meringkas bebas hanya saat pengguna meminta opini/rangkuman/kesimpulan. **Akurasi lokasi sitasi (fix-list terbaru: "tolong sitasinya, baik bab, pasal, atau halaman, tolong akurat dengan jawabannya yang diterima juga"):** chunk menyimpan BAB/Pasal di titik chunk DIBUKA, namun satu chunk bisa melewati beberapa heading — `LatestHeadingInText` memindai heading paragraf-awal (BAB/Pasal) di dalam snippet yang dikutip dan men-stempel ulang bab/pasal sitasi dengan heading yang berlaku pada teks yang dibaca user (referensi inline seperti "sebagaimana dimaksud dalam Pasal 3" tidak dihitung). **Kecocokan di bawah threshold/nol tapi flag yes (fix-list DROID.md):** jawaban yang kecocokannya tidak meloloskan threshold (termasuk hasil rescue keyword) TIDAK membawa sitasi sama sekali — penanda `[n]` yang disalin LLM-1 di-strip (`stripCitationMarkers`), teks jawaban berdiri sendiri; sitasi hanya untuk kecocokan yang lolos threshold. **Penggabungan sitasi (`buildCitations`):** beberapa chunk dari SATU dokumen yang sama digabung menjadi SATU sitasi bila berasal dari **paragraf yang sama** (page/bab/pasal sama — snippet digabung), dan **dipisah** menjadi sitasi berbeda bila berasal dari **paragraf berbeda**; setiap FAQ tetap menjadi satu sitasi sendiri. **Filter FAQ (fix-list DROID.md):** sitasi FAQ yang kategorinya BERBEDA dari kategori konteks yang dibahas (kategori chunk terbaik, else FAQ terbaik) TIDAK ditampilkan — FAQ di luar konteks sudah tersaring threshold; FAQ tanpa kategori tetap tampil. **Nomor sitasi (fix-list DROID.md — "disesuaikan dari jumlah sitasinya"):** penanda `[n]`/`[1, 2]`/`[1-3]` di teks jawaban LLM-1 dinomori ulang oleh `renumberCitationMarkers` agar SELALU cocok dengan daftar sitasi final (`buildCitations` mengembalikan peta nomor sumber prompt → posisi sitasi): chunk yang tergabung menyimpang ke posisi sitasi gabungannya, sumber yang disembunyikan dihapus dari daftar (penanda yang seluruh sumbernya tak tampil dibuang beserta spasi awalnya), duplikat di-rungekan, dan rentang diekspansi — jawaban dengan 1 sitasi tidak lagi menampilkan `[1, 2, 4]`; ejaan verbose `[Sumber n]` dinormalkan dulu menjadi `[n]` (fix-list: "nomor sitasi jadi [n] dan bukan [Sumber n]"). Penanda dengan angka di luar jumlah sumber prompt (mis. tahun `[2026]`) dibiarkan apa adanya. **Takeout sitasi (fix-list terbaru: sitasi "muncul dari response bot", bahkan sitasi sekategori yang berbeda dari yang dibahas):** sitasi yang tampil diambil DARI respons bot — bila penanda `[n]` di jawaban hanya merujuk sebagian sitasi terpilih, sitasi yang tidak dirujuk TIDAK dikirim dan penanda dinomori ulang (`referencedCitationPositions` di `finalizeAnswerCitations`): jawaban `[1]` dari 2 sitasi hanya mengirim 1 sitasi, dan `[1, 3]` (sitasi ke-2 tidak dirujuk) menjadi `[1, 2]` dengan sitasi ke-2 takeout; jawaban TANPA penanda `[n]` sama sekali tetap membawa seluruh sitasi terpilih (model meringkas konteks tanpa penomoran — aturan multi-sumber tetap berlaku). **Rescue keyword:** bila tidak ada kandidat yang lolos threshold namun pertanyaan memuat istilah khas (≥4 karakter, di luar stopwords Indonesia; butuh ≥2 istilah berbeda yang kena, atau satu istilah ≥6 karakter) yang harfiah muncul di isi/judul chunk dokumen AKTIF, chunk itu tetap dipakai sebagai konteks — skor vektor asli dipertahankan bila chunk juga muncul di hasil vektor, selain itu skor nominal 0,5 — namun karena kecocokannya di bawah threshold, jawaban ber-flag yes TIDAK membawa sitasi/penanda nomor (aturan di atas).
6. **Tidak ada kandidat cocok → fallback** (`answered=false`, `source=FALLBACK`; fix-list DROID.md: fallback TIDAK membawa citation — `citations` kosong, dan riwayat ikut menyaring citation balasan unanswered lama). **Sapaan dijawab kapan pun (fix-list terbaru: "kalau sapaan atau hal yang berkaitan seperti selamat pagi, siang, sore, malam, sampai jumpa tolong dijawab"):** pesan sapaan/perpisahan — `isGreeting`: frasa "selamat pagi/siang/sore/malam", "sampai jumpa/bertemu", "assalamualaikum", dll., atau pesan ≤ 2 kata dari kata sapaan ("pagi", "malam ya") — langsung memakai jalur basa-basi TANPA syarat pernah ada sitasi, sehingga pembuka "selamat pagi" di percakapan baru tetap dijawab hangat (bukan fallback kartu kontak). **Item 3 chat (revisi):** bila percakapan ini SUDAH pernah menampilkan balasan dengan sitasi dan pesan sekarang adalah tindak lanjut ringan di luar konteks namun **tidak sangat acak** — basa-basi/apresiasi/pertanyaan lanjutan seperti "terima kasih", "oke", "ada lagi selain time management?" — pesan tetap **DIJAWAB** (`answered=true`, `source=RAG`, confidence 0): LLM-1 membalas singkat & hangat tanpa konteks retrieval dan **tanpa sitasi** (tidak ada kartu kontak; system instruction khusus + daftar topik quick chat aktif sebagai konteks ringan; cache Redis dilewati). Deteksinya `isConversationalFollowUp`: pesan ternormalisasi (huruf kecil, tanpa tanda baca/angka) ≤ 60 karakter dan (≤ 4 kata yang memuat token basa-basi — "terima kasih", "oke", "halo", "sudah", "selesai", … — atau ≤ 10 kata yang memuat frasa lanjutan — "ada lagi", "topik lain", "selain itu", "bisa tanya apa", …). Pertanyaan pengetahuan ("bagaimana dengan cuti" tanpa bahasan cuti di knowledge base, "selamat pagi, saya mau tanya cuti") atau yang sangat acak ("tau nama saya?") tidak pernah cocok dan tetap jatuh ke fallback di bawah. Pemeriksaan ini berjalan SEBELUM cache Redis. Respons fallback membawa **`bubbles[]` berurutan** (DROID.md):
   - bubble `text` (1): `Mohon maaf ya, Bpk/Ibu. ðŸ™ Data atau informasi mengenai "<pesan>" saat ini belum tersedia di sistem basis data Cilo.`
   - bubble `text` (2): `Kamu bisa coba tanyakan seputar {quick_chat_groups}! 😊` — keyword diganti **NAMA KATEGORI/GRUP quick chat** (bukan judul quick chat; fix-list DROID.md: "data yang diambil quick chat category/group bukan quick chat") di SISI SERVER (`renderQuickChatHint`; fallback kata "Quick Chat" bila kosong), BUKAN tulisan literal. **Fix-list DROID.md (placeholder tak bisa di-translate di mobile): teks bubble yang dikirim ke klien SELALU hasil render — placeholder tidak pernah keluar dari API, dan berlaku untuk KEDUA keyword: `{quick_chats}` (judul chat) maupun `{quick_chat_groups}` (nama kategori); bubble hint membawa DATA LANGSUNG `quick_chat_groups` saja (klik tautan nama kategori di portal memilih topik kategori seperti chip, `onPickGroup`).**
   - bubble `quick_chat_groups` (3): blok "Fitur Quick Chat" **dua tingkat (item 9 + item 1)** — chip kategori quick chat tampil dulu (`quick_chat_groups:[{id,name,quick_chats}]`, **selalu, termasuk saat hanya ada satu kategori**), quick chat anak muncul setelah kategori diklik
   - bubble `contact` (4): hint `Jika informasi yang Anda cari memerlukan konfirmasi khusus dari bagian Human Capital, Anda dapat langsung mengajukan tiket ke tim SDM.` + `contact_card` (fix-list DROID.md: kontak menyesuaikan kategori — kartu kontak **kategori yang sedang dibahas percakapan** (`conversations.category_id`) bila kategori itu punya kontak, selain itu kategori `is_default`; percakapan tanpa kategori/"Umum" → nomor default; berisi `category_name/contact_name/phone/service_hours/description`)

   Field `answer` memuat bagian teks yang digabung (untuk transkrip/klien sederhana).
7. **Ada kandidat cocok → jawaban berhasil** (`answered=true`): prompt ke LLM-1 (`GEMINI_MODEL`) berisi system instruction (asisten HR internal Cilo, jawab ringkas & sopan Bahasa Indonesia, **tebalkan kata-kata penting — istilah kunci, angka, ketentuan — memakai penanda `**tebal**` markdown seperlunya saja (fix-list DROID.md "di-bold untuk kata-kata penting"; klien merendernya sebagai teks tebal)**, gunakan HANYA konteks **dan tetap dalam kategori topik yang dibahas — sesuaikan dengan kategori pembahasan pada konteks, baik kategori master data (tabel `categories`) maupun kategori quick chat (tag Master Chat Cepat)**, sebut nomor sumber `[1]` **hanya bila menjawab dari konteks dokumen berlabel `[n]`** — fix-list "perlu perubahan untuk instruksi": jawaban bersumber FAQ dilarang menulis nomor sumber; label `[Sumber n]` usang tidak lagi disebut instruksi) + baris **`Kategori pembahasan: <kategori master data> (kategori quick chat: <tag>)`** (`discussedCategoryLine`, dicantumkan di antara pertanyaan dan konteks bila kandidat terpilih punya kategori; tag dihubungkan berdasarkan nama seperti blok quick chat) + konteks potongan dokumen & FAQ; instruksi yang sama berlaku pada system instruction khusus jalur gambar. temperature 0.2, maxOutputTokens 1024, timeout dari `system_settings.timeout_seconds`. `source=RAG` bila ada chunk dokumen yang lolos threshold, `source=FAQ` bila hanya FAQ. **Flag terjawab dari prompt (fix-list DROID.md):** system instruction memerintahkan LLM-1 mengakhiri jawabannya dengan baris terakhir `[[FLAG: yes]]` (berhasil menjawab dari konteks) atau `[[FLAG: no]]` (informasi tidak terdapat dalam konteks — teks penolakannya free-form hasil generate AI). Backend mem-parsing & membuang marker itu (`extractAnswerFlag`, termasuk marker yang tertulis inline di tengah kalimat); jawaban tanpa marker dianggap `yes` (kompatibel cache lama). **Bila `no`:** skor kemiripan boleh lolos threshold, tetapi giliran dihitung **TIDAK terjawab** — `answered=false`, `source=FALLBACK`, `citations` kosong (tidak ada `message_citations` tersimpan), bubble = teks penolakan AI (**bukan** template error — teks generate AI tetap dipakai, marker flag sudah dibuang sebelum respons dikirim) + hint quick chat + blok `quick_chat_groups` + **bubble `contact` beserta `contact_card`** (fix-list terbaru: "flag jawaban no maka muncul contact card ... hubungan kontaknya terkait kategori (fallbacknya default)" — kartu **kategori yang dibahas** dari kandidat terpilih (`firstCategoryID` → `contactCardFor`), bila tanpa kategori/kategori tanpa kontak maka kategori kontak default), jawaban tetap masuk cache Redis, dan feedback tetap tersedia (fix-list terbaru: jawaban terjawab maupun tidak terjawab sama-sama bisa dinilai — lihat bagian feedback). **Fix-list DROID.md (nomor sitasi saat no): karena jawaban `no` tanpa sitasi, SEMUA penanda `[n]` yang disalin LLM-1 dari prompt dihapus dari teks penolakan sebelum ditampilkan (`stripCitationMarkers`; bracket di luar rentang sumber prompt seperti `[2026]` dibiarkan).** Flag berlaku juga untuk jalur gambar (multimodal). Kondisi fitur mengikuti flag: sitasi hanya untuk jawaban `yes` (feedback tersedia untuk jawaban `yes` MAUPUN `no`/fallback — fix-list terbaru DROID.md); bubble `contact` hadir pada fallback di bawah threshold (langkah 6), fallback error (langkah 10), jawaban `no`, serta jawaban sukses yang menanyakan kontak (lihat layout bubble sukses).
   - **Layout bubble sukses**: tiap **paragraf jawaban menjadi bubble `text` tersendiri** (dipisah baris kosong). **Tanpa quick chats / quick chat groups** — fix-list flag terbaru: "jika response dari user adalah salah satu dari quick chat atau flag dari jawaban yes tanpa mengakhiri chat maka quick chat & quick chat group tidak muncul"; jawaban `yes` bersih paragraf saja, blok `quick_chat_groups` hanya hadir pada balasan follow-up, jawaban `no`, dan fallback di bawah threshold. **Bubble `contact` pada jawaban sukses (fix-list terbaru: "apabila ada response dari user untuk menghubungi ke siapa (untuk kategori terkait) maka muncul contact card"):** pesan user yang menanyakan cara menghubungi seseorang (`contactIntent`: menulis hubungi/kontak/telepon/telp/email/whatsapp/PIC/nomor hp) menutup jawaban dengan bubble `contact` + `contact_card` kategori yang dibahas (`contactCardFor`; fallback kategori kontak default) — paragraf hint kontak dibekukan di akhir teks jawaban sehingga replay riwayat memasang ulang kartu kategori percakapan; berlaku di jalur teks & gambar.
     **Catatan penghubung:** `quick_chats.category_id` mengarah ke `quick_chat_categories` (tag Master Chat Cepat), BUKAN ke `categories` yang dipakai dokumen/FAQ. Karena kedua tabel tidak punya relasi langsung, pencocokan dilakukan **berdasarkan nama**: tag dianggap terkait bila namanya sama (abaikan besar-kecil huruf/spasi) atau salah satu nama memuat nama lainnya — mis. tag `Kepegawaian` cocok dengan kategori `Kepegawaian & HR`. Nama tag < 3 karakter hanya cocok bila persis sama (agar `HR` tidak menarik kategori lain). Jadi mengubah nama tag/kategori di Master memengaruhi blok ini.
   - Sitasi diambil dari kandidat terpilih langkah 5 — **kecuali jawaban bersumber FAQ (fix-list DROID.md): bila FAQ ikut terpilih (AKTIF/PERLU_TINJAUAN) respons tanpa sitasi sama sekali** (lihat langkah 5). Selain itu **multi-sumber DOKUMEN (fix-list DROID.md): chunk dokumen yang lolos threshold dikutip bersama; chunk dari satu dokumen yang sama DIGABUNG bila satu paragraf (page/bab/pasal sama, snippet digabung) dan DIPISAH bila beda paragraf; FAQ tidak pernah menjadi sitasi (pengetahuannya tampil di bubble teks jawaban saja); sitasi harus SESUAI KATEGORI pembahasan (fix-list DROID.md "pembahasan CTOD tapi dapat sitasi Peraturan Perusahaan"): kandidat chunk/FAQ yang kategorinya beda dari konteks terbaik (kategori match terbaik) DIJATUHKAN di `selectRetrieval` SEBELUM masuk prompt LLM-1 sehingga jawaban pun tidak pernah dicampur kategori, dan `buildCitations` menyembunyikan sisanya (kandidat tanpa kategori tetap dipakai); penanda `[n]` di teks jawaban dinomori ulang agar cocok dengan jumlah sitasi final** (`document_title`, `document_version`, `page_number`, `bab`, `pasal`, `snippet` — digabung tanpa duplikasi overlap chunker & dipotong di batas kata, `score`), disimpan ke `message_citations` dengan `position` berurutan 1..N (nomor tampil yang sama dengan penanda `[n]`). **Legacy FAQ citations:** baris `message_citations` FAQ lama (sebelum fix-list ini) tetap diputar ulang di transkrip — pertanyaannya dibekukan pada kolom `document_title` dan portal merendernya sebagai bubble tersendiri; jawaban baru tidak lagi menghasilkan baris FAQ.
8. Simpan pesan BOT (`sender=BOT`, `text` jawaban, `source`, `confidence`, `unanswered`) beserta **metrik performa (langkah 5 arsitektur: "backend mencatat riwayat pesan, metrik latensi, dan token ke database")**: `latency_ms` = durasi cache lookup → pencarian vektor → panggilan LLM (jalur pintasan/topik mengukur pembuatan template, nyaris 0 ms); `tokens_in`/`tokens_out` diisi dari `usageMetadata` Gemini (`promptTokenCount`/`candidatesTokenCount`) hanya pada pesan yang **benar-benar memanggil LLM** (`api_call=true`, jalur RAG/FAQ/gambar/basa-basi); **cache hit** (`cache_hit=true`) memutar ulang jawaban tersimpan → `api_call=false` dan token 0. Insert citations dengan `position` berurutan, update conversation (`total_messages`, `status`, dan `category_id` dari kategori sitasi — fix-list riwayat: title = kategori yang sedang dibahas), simpan cache Redis. Metrik ini tampil di transkrip percakapan cilo-admin (sumber, keyakinan, ms, token, badge cache). Saat jawaban pertama tersimpan dan `conversations.topic` masih kosong, LLM-1 diminta sekali membuat label pembahasan awal (≤8 kata, bukan nama kategori, best-effort — gagal hanya warning) dan disimpan ke `conversations.topic` (fix-list riwayat: message = pembahasan, bukan kategori).
9. **Pesan bergambar** (multipart, DROID.md chat upload image): alurnya paralel — langkah 1–2 dilewati (pintasan hanya untuk teks; cache Redis tidak dipakai). Bila ada teks, langkah 3–5 berjalan dengan teks tersebut (multi-sumber: FAQ dan chunk dokumen yang lolos threshold), lalu LLM-1 dipanggil multimodal (`inlineData` base64 gambar + prompt konteks) memakai system instruction khusus gambar; bila tanpa teks atau tanpa kandidat cocok, LLM-1 menjawab murni dari gambar (`source=RAG`, `answered=true`, tanpa fallback kartu kontak). Gambar disimpan di penyimpanan aktif (Cloudinary `cilo/chat-images` atau MinIO `chatbot/chat-images`); URL/referensi di `messages.image_url`.
10. Jawaban Gemini dipanggil via REST `POST {GEMINI_BASE_URL}/v1beta/models/{model}:generateContent?key=...` (net/http; default base `https://generativelanguage.googleapis.com`, bisa diganti host proxy lewat env `GEMINI_BASE_URL` — fix-list DROID.md). Embedding via `:embedContent` (response `embedding.values`, 768) — dipakai untuk query, FAQ, dan **tiap chunk dokumen satu-per-satu** (`EmbedBatch` tidak lagi memakai `:batchEmbedContents`: proxy gemini-bypass hanya mengimplementasikan `embedContent`/`generateContent`, sehingga batch 404 dan ingest dokumen gagal — fix-list "dokumen aktif tapi tidak ditemukan"; tiap chunk punya 1 retry). **Kegagalan LLM-1 (mis. 502/`context deadline exceeded`, fix-list DROID.md):** request TIDAK gagal — chat menjawab dengan **fallback error saja**: layout fallback yang sama namun permintaan maafnya khusus kegagalan ("Cilo sedang kesulitan menghubungi pusat pengetahuan…"), `answered=false`, `source=FALLBACK`, tanpa citation, pertukaran tetap tersimpan normal, dan fallback error TIDAK masuk cache Redis (kegagalannya transien). Berlaku untuk jalur teks, gambar, maupun balasan basa-basi (langkah 6). **Error lokasi tidak didukung (fix-list DROID.md):** penolakan `gemini error 400 FAILED_PRECONDITION: User location is not supported for the API use` dideteksi khusus (`helper.IsGeminiLocationUnsupported`) dan dijawab fallback dengan salinan berbeda — "Layanan AI Cilo belum dapat diakses dari lokasi/jaringan Anda saat ini — wilayahnya belum didukung oleh penyedia AI…" — karena mencoba ulang tidak akan menolong (blokir regional, bukan gangguan sesaat); pintasan quick chat instan dan bubble topik tetap berfungsi tanpa LLM.

---

## 5. Worker Ingest (proses background di dalam cilo-api)

Berjalan sebagai goroutine di dalam cilo-api (DROID.md: cilo-worker digabung, tidak dipisah); dimatikan lewat `INGEST_WORKER_ENABLED=false`. Statistiknya dibaca dashboard admin dari **mirror Redis** (`chatbot:worker:processed`/`chatbot:worker:failed`/`chatbot:worker:last_job_at`, heartbeat `chatbot:worker:heartbeat` TTL 15 detik) via `GET /api/v1/admin/worker` di cilo-admin. **Telemetry per-instance** (docs/backend_worker_telemetry_spec.md, **tanpa env baru**): goroutine ticker 5 detik menerbitkan heartbeat + payload JSON `chatbot:worker:node:{instance_id}` (TTL 15 detik) berisi `instance_id` (HOSTNAME/hostname POD), `version` (otomatis dari build info — VCS revision short sha, fallback `dev`), `active_job` (label thread-safe, mis. `ingest #DOK-12`), `cpu_percent` + `memory_mb` (stdlib `runtime/metrics` + `ReadMemStats`, tanpa dependency), `uptime_seconds`, `started_at`, `last_finished_at`, `heartbeat_at` — dipindai cilo-admin via SCAN untuk tabel **Monitoring Worker**. Ticker terpisah dari loop membuat job berat tidak pernah mematikan heartbeat (false-offline tertutup). Shutdown: `SIGTERM` → HTTP server berhenti menerima → loop berhenti setelah job yang sedang berjalan selesai.

- Loop: `BRPOP chatbot:worker:ingest 5s`; job `{"document_id","action"}` action `ingest`|`reindex`|`delete`, atau `{"faq_id","action":"faq_embed"}` (didorong cilo-admin saat FAQ dibuat/diubah). Setiap job mencatat baris `cilo.ingest_jobs` (dokumen): `ANTRE` (saat enqueue) → `BERJALAN` (saat diambil) → `SELESAI`/`GAGAL` (+`error_message`). Setelah job sukses: naikkan `chatbot:kb:version` + gugurkan cache `chatbot:ans:*`; counter processed/failed dan `last_job_at` di-mirror ke Redis. **Fix-list DROID.md (pdf berisi gambar)**: `ParsePDF` melaporkan halaman yang tidak menghasilkan teks (`EmptyPages`). Bila ada (PDF full-scan ATAU **campuran** — sebagian halaman teks, sebagian gambar berisi teks), halaman-halaman itu diserahkan ke **Gemini vision (LLM-1 multimodal, `INGEST_VISION_FALLBACK=true` default)** dengan instruksi ekstraksi verbatim terbatas pada halaman tersebut + penanda `[page N]`; hasil ekstraksi vision **di-merge per halaman** dengan teks lokal (`MergePDFPageTexts`) sehingga urutan & metadata halaman tetap benar, lalu masuk pipeline chunk+embedding seperti biasa. Total teks <40 karakter tetap dianggap gagal. Ekstraksi memakai HTTP client 5 menit (bukan budget 90 detik chat) dan output dibatasi ±8k token — dokumen scan sangat panjang tetap disarankan OCR manual.
- `ingest`: set document `DIPROSES` → unduh `file_url` via net/http (max 100MB); **bila ditolak 401/403** (akun Cloudinary yang mensyaratkan URL pengiriman bertanda tangan, atau aset `authenticated` — log "unexpected status 401 Unauthorized"), unduh diulang memakai **URL pengiriman bertanda tangan** yang dibangun dari kredensial SDK (`SignedDeliveryURL`: coba delivery type `upload` lalu `authenticated`, pdf = aset `image`, lainnya `raw`) → parse per ekstensi/mime:
  - `pdf`: github.com/ledongthuc/pdf (gabung teks per halaman, catat nomor halaman)
  - `docx`: archive/zip + `word/document.xml`, ambil teks node `<w:t>`, pemisah paragraf `</w:p>`
  - `xlsx`/`xls`: github.com/xuri/excelize/v2, semua sheet, sel per baris digabung " | ", baris per "\n"
  - `txt`: langsung
- Chunking: pecah per paragraf, akumulasi ±800 karakter (sweet spot 600–900 untuk dokumen kepegawaian ber-pasal, docs/score.md §3.2), overlap 150 karakter dari ekor chunk sebelumnya. **Metadata lokasi per chunk (fix-list DROID.md "untuk document chunking, dapatkan page number, bab, dan pasal karena untuk saat ini hanya content saja yang terisi"):** chunker meta-aware (`helper.ChunkTextWithMeta`) mengonsumsi marker `[page N]` parser PDF menjadi kolom `page_number` (marker DIBUANG dari `content`) dan melacak heading hukum — `page_number` = halaman tempat chunk DIBUKA, `bab`/`pasal` = heading `BAB <romawi|angka>` / `Pasal <angka>` terakhir (kanonis: "BAB II", "Pasal 12"; hanya yang memimpin paragraf, referensi inline seperti "dimaksud dalam Pasal 3" tidak menggeser state) yang berlaku saat chunk dibuka, carry-forward sampai heading berikutnya; docx/xlsx/txt tanpa konsep halaman → `page_number` 0. Nilai ini mengalir ke prompt LLM-1 (baris "halaman N"), merge sitasi sebagian (paragraphKey), dan `message_citations.page_number/bab/pasal`. Sebelum chunking, teks hasil ekstraksi **diperbaiki mojibake-nya lalu di-reflow** (`helper.RepairMojibake` + `helper.ReflowText`, fix-list DROID.md "symbol seperti â†’ diperbaiki jadi symbol" & "dokumen aktif tapi tidak ditemukan"): ekstraktor yang mendekode byte UTF-8 sebagai Windows-1252 menghasilkan "â†’"/"â€”"/"â€™" — diperbaiki kembali menjadi "→"/"—"/"’" secara konservatif (hanya bila round-trip rune→cp1252→UTF-8 valid; teks bersih dilewati), lalu PDF yang terekstrak satu kata per baris dirangkai ulang jadi kalimat mengalung (paragraf putus di akhir kalimat/`[page N]`/baris ≥80 karakter) — teks yang sudah rapi dilewati.
- Notifikasi: setelah job indeks selesai/gagal, worker menulis baris `cilo.notifications` (`INDEKS_SELESAI`/`INDEKS_GAGAL`) agar muncul di bel notifikasi web admin (kegagalan menulis notifikasi tidak menggagalkan job).
- Embedding per chunk via `:embedContent` (lihat langkah 10), simpan ke `cilo.document_chunks` (termasuk kolom `embedding` pgvector), lalu document `status=AKTIF`. Error → `GAGAL` + log. **Teks yang di-embed ≠ `content` yang disimpan (docs/score.md §3.7):** embedding menerima `chunkEmbedText` = prefiks `"Judul Dokumen — Bab, Pasal\n"` + isi chunk (identitas dokumen ikut ke dalam vektor sehingga pertanyaan menyebut judul/bab menemukan chunk-nya; kolom `content` tetap bersih untuk snippet/sitasi). **taskType embedding FAQ diperbaiki (docs/score.md §3.1):** embedding FAQ (jalur form admin & worker `processFaqEmbed`) memakai `EmbedDocument` → taskType `RETRIEVAL_DOCUMENT` (sebelumnya salah `RETRIEVAL_QUERY`); embedding pertanyaan chat tetap `RETRIEVAL_QUERY`. Karena taskType berubah, seluruh embedding FAQ & dokumen lama wajib dibuat ulang (unggah ulang dokumen + re-embed FAQ) dan `kb_version` dinaikkan agar cache jawaban lama tidak terbaca.
- `reindex`: chunk lama **diganti di dalam transaksi yang sama** dengan penyimpanan chunk baru — kegagalan download/parse/embed tidak pernah menyisakan dokumen aktif tanpa chunk (fix-list DROID.md).

---

## 6. Struktur Proyek

### cilo-api (Gaya c-access; worker ingest menyatu di dalamnya)
```
cilo-api/
â”œâ”€â”€ app/
â”‚   â”œâ”€â”€ auth/          auth.handler.go, auth.model.go, auth.usecase.go (SSO karyawan tanpa tabel users — identitas bypass dari token; login admin ada di cilo-admin)
â”‚   â”œâ”€â”€ chat/          chat.usecase.go (RAG + bubbles), chat.model.go (Bubble/BubbleType), chat.code.go (CB-xxxxx), riwayat
│   ├── category/      category.code.go (generator KAT-00x) — endpoint kontak portal
│   ├── quickchat/     (quick chats + quick chat categories) — endpoint portal
│   ├── setting/       (baris tunggal system_settings) — endpoint config portal
â”‚   â”œâ”€â”€ audit/         audit.usecase.go (Recorder untuk modul tersisa; list admin pindah ke cilo-admin)
â”‚   â””â”€â”€ ingest/        ingest.go (pipeline + faq_embed + mirror chatbot:worker:*), loop.go (BRPOP chatbot:worker:ingest)
â”œâ”€â”€ config/            app.go (Bootstrap DI), fiber.go, gorm.go (migrasi 14 tabel + bootstrap core + index HNSW), redis.go, viper.go, logrus.go, validator.go
â”œâ”€â”€ entity/            satu file per tabel DROID.md (user, category, quick_chat_category, quick_chat, system_setting, conversation, message, message_citation, document, document_chunk, ingest_job, faq, audit_log, notification), TableName() "cilo.xxx"
â”œâ”€â”€ helper/            response.go, jwt.go, pagination.go, cloudinary.go, gemini.go (2 LLM + EmbedBatch), dsn.go (normalisasi DATABASE_URL), chunk.go, download.go, parser_{pdf,docx,xlsx,txt}.go (ingest)
â”œâ”€â”€ middleware/        auth.middleware.go (AdminAuth/UserAuth), cors.go, error.go
â”œâ”€â”€ route/route.go     RouteConfig.Setup() persis gaya c-access
â”œâ”€â”€ docs/              openapi.json (spec OpenAPI 3.0.3, di-embed), docs.go (//go:embed + SwaggerUIPage), postman_collection.json
├── air/.air.toml → taruh .air.toml di root
├── main.go            NewViper→NewLogger→NewDatabase→NewRedis→(fiber)→Bootstrap(API+worker ingest)→Listen(:3081)→graceful shutdown (SIGTERM)
â”œâ”€â”€ Dockerfile, .dockerignore, .env.example, go.mod/go.sum
```
Module: `github.com/cilo-chatbot/cilo-api`. Deps: fiber/v2 v2.52.x, gorm + driver/postgres, pgvector/pgvector-go, redis/go-redis/v9, viper, logrus, validator/v10, golang-jwt/v5, google/uuid, cloudinary/cloudinary-go/v2, ledongthuc/pdf + xuri/excelize/v2 (parser ingest). Go directive: 1.26.0.

### cilo-admin / cilo-portal (Gaya savings-goal-tracker, axios + zustand, TANPA Prisma)
```
src/
â”œâ”€â”€ app/                      # HANYA routing/layout/page
│   ├── (auth)/login/page.tsx         # setipis mungkin → render section
â”‚   â”œâ”€â”€ (panel)/.../page.tsx + section/   # admin: layout shell + tiap halaman punya folder section/
â”‚   â”œâ”€â”€ api/v1/...            # (cilo-admin saja) route handlers API admin fullstack: auth/admin/login, admin/*
â”‚   â”œâ”€â”€ layout.tsx, globals.css, favicon.ico
â”œâ”€â”€ server/                   # (cilo-admin saja) infra fullstack: env.ts, pool.ts (pg), redis.ts (ioredis + bumpKBVersion),
â”‚                             # auth.ts (JWT + requireAdmin + rate limit), http.ts (envelope/meta/pagination),
â”‚                             # audit.ts, cloudinary.ts, db/ (documents, faqs, categories, quickchats,
â”‚                             # conversations, notifications, auditLogs, dashboard, settings, worker, adminUser)
â”œâ”€â”€ components/ui/            # primitif global: Button, Input, Modal, Table, Badge, Spinner, EmptyState, Pagination
â”œâ”€â”€ features/
â”‚   â”œâ”€â”€ auth/components/ui/LoginView
â”‚   â”œâ”€â”€ web/                  # shell: components/layout (Sidebar, Header), hooks/useSession (zustand persist), utils/menu
â”‚   â”œâ”€â”€ dashboard|knowledge|conversations|master|settings|chat|contacts/  # per app
â”‚   â”‚   â””â”€â”€ components/ui/XxxView + XxxSection
├── lib/http.ts               # axios instance + interceptor (attach Bearer, unwrap data, redirect 401→/login)
â”œâ”€â”€ services/                 # auth.ts, documents.ts, faqs.ts, ... (satu file per domain, return hasil .data.data)
â”œâ”€â”€ types/                    # tipe lintas-feature (meniru kontrak API)
â”œâ”€â”€ utils/config/variables.ts # env & konstanta (API_URL default /api/v1, APP_NAME)
â”‚   â””â”€â”€ helpers/index.ts      # formatTanggal, formatBytes, dll.
â””â”€â”€ (portal) store/chat.ts    # zustand: percakapan aktif, pesan, loading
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
# NEXT_PUBLIC_* dari .env aplikasi (DROID.md fix-list): next build memuat
# .env/.env.production di build context otomatis (Dokploy menulis env UI ke
# .env proyek sebelum build). ARG kosong + export bersyarat: build-arg
# non-kosong MENIMPA .env; tanpa build-arg, .env yang dipakai. Pola lama
# ARG<default>+ENV memaksa default menimpa nilai deployment (penyebab bundle
# produksi tetap localhost:3081).
ARG NEXT_PUBLIC_API_URL=""
ARG NEXT_PUBLIC_APP_NAME=""
ARG NEXT_PUBLIC_CLIENT_LOGS=""
RUN set -eu; \
    if [ -n "${NEXT_PUBLIC_API_URL:-}" ];    then export NEXT_PUBLIC_API_URL; fi; \
    if [ -n "${NEXT_PUBLIC_APP_NAME:-}" ];    then export NEXT_PUBLIC_APP_NAME; fi; \
    if [ -n "${NEXT_PUBLIC_CLIENT_LOGS:-}" ]; then export NEXT_PUBLIC_CLIENT_LOGS; fi; \
    npm run build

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

## 8. Observability — Log Request/Response cilo-admin (DROID.md)

Semua log akses dicetak sebagai **satu baris JSON per request** ke stdout
container (terlihat di tab Logs Dokploy; lihat [REDIS.md](REDIS.md) untuk peran
Redis dan DEPLOY.md §7 untuk panduan monitoring):

- **Server** (`"source":"server"`): wrapper `guard(req, fn)` di `server/http.ts`
  membungkus seluruh route `/api/v1/*` cilo-admin — mencatat `method`, `path`,
  `status`, `duration_ms`, `request_id`, `ip`, dan `user` (email/identitas dari
  payload Bearer JWT, best-effort tanpa verifikasi karena otorisasi sudah
  dilakukan `requireAdmin`). Respons menerima header `x-request-id` dengan nilai
  yang sama untuk korelasi lintas sisi. Level: 5xx `error`, 4xx `warn`, else
  `info`; exception tak tertangani tetap menjadi envelope 500 + baris `error`.
- **Client** (`"source":"client"`): interceptor axios di `lib/http.ts` mencatat
  tiap panggilan (termasuk status 0 untuk gagal jaringan/timeout) ke console
  browser dan mengirimnya berbatch (≤2 detik, ≤50 event/beacon, sendBeacon /
  keepalive fetch) ke `POST /api/v1/logs`. Endpoint ini — tanpa auth beacon,
  tanpa `guard()` agar tidak mencatat kedatangannya sendiri — memvalidasi &
  memotong string, menerapkan kuota per-IP `clientlog:<ip>` (≤300
  event/menit, fail-open) lalu mencetak ulang tiap event ber-label
  `source:"client"`; selalu menjawab 204 dan tidak pernah gagal.
- **Kendali**: `LOG_LEVEL` (runtime) menyaring level tercetak;
  `NEXT_PUBLIC_CLIENT_LOGS=false` (build-time) mematikan pengiriman log browser
  (console browser tetap aktif).

**cilo-portal** (logger client & server dengan format baris yang sama, DROID.md
fix-list): portal adalah klien murni cilo-api — tidak ada route admin yang
perlu dibungkus `guard()` — sehingga permintaan yang dilayani *origin portal*
sendiri hanya endpoint ingest:

- **Client** (`"source":"client"`): interceptor axios `lib/http.ts` (portal
  mengembalikan envelope di interceptor, logging disisipkan sebelum unwrap)
  mencatat tiap panggilan ke cilo-api — termasuk status 0 untuk gagal
  jaringan/CORS — ke console browser dan berbatch (sendBeacon/keepalive,
  ≤2 dtk, ≤50 event) ke `POST /api/v1/logs` di origin portal.
- **Server** (`"source":"server"`): `src/instrumentation.ts` mengekspor
  `onRequestError` (konvensi Next 16) — error tak tertangani dari render
  halaman/route/server-action dicetak satu baris JSON dengan `route` +
  pesan + digest sebagai `request_id`.
- **Endpoint ingest** `app/api/v1/logs/route.ts` identik cilo-admin kecuali
  kuota per-IP memakai counter **in-memory** (portal tidak punya dependensi
  Redis) — selalu 204, tanpa auth, sanitasi + truncation sama.

## 9. Verifikasi (WAJIB sebelum selesai)

- cilo-api: `go build ./...`, `go vet ./...`, dan `go test ./...` lolos tanpa error.
- cilo-admin & cilo-portal: `npm run build` lolos tanpa error (TypeScript & ESLast strict).
- Tidak ada import tak terpakai, tidak ada `any` liar di FE, tidak ada placeholder TODO pada jalur utama.
