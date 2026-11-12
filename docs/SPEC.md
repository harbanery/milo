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
GEMINI_MODEL=gemini-flash-lite-latest  # LLM-1 (generatif)
GEMINI_EMBEDDING_API_KEY=      # LLM-2 (embedding); kosong = pakai GEMINI_API_KEY
GEMINI_EMBEDDING_MODEL=gemini-embedding-001   # LLM-2; output 768 dimensi
ADMIN_EMAIL=admin@cilo.id      # seed admin awal (users.sso_id)
ADMIN_PASSWORD=Admin#1234      # password admin (plain); kosong bila pakai hash
ADMIN_PASSWORD_HASH=           # opsional, bcrypt; bila diisi MENANG atas ADMIN_PASSWORD
CORS_ORIGINS=http://localhost:3080,http://localhost:3082
```

Admin bukan tabel tersendiri: baris `cilo.users` dengan `role=ADMIN` dan `sso_id=ADMIN_EMAIL`. Login divalidasi terhadap `ADMIN_PASSWORD_HASH` (bcrypt) bila diisi, jika tidak terhadap `ADMIN_PASSWORD`.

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

## 2. Skema Database — PostgreSQL + pgvector, schema `cilo`, **14 tabel**

Nama tabel memakai prefix schema eksplisit di Gorm `TableName()` → `cilo.xxx`. Semua PK `id uuid` (di-generate aplikasi via `BeforeCreate`). Timestamps timestamptz. Enum disimpan sebagai varchar dengan nilai enum Indonesia/upper-case sesuai DROID.md.

**Kelompok 1 — Pengguna dan Master**

1. **cilo.users** — `id` uuid PK, `sso_id` varchar unik, `nik` varchar unik (partial unique index, boleh kosong), `name` varchar, `unit` varchar, `role` (`EMPLOYEE`|`ADMIN`), `is_active` bool, `created_at`, `updated_at`. Identitas penanya dari SSO C-Office; admin = baris dengan `role=ADMIN`.
2. **cilo.categories** — `id`, `code` varchar unik format `KAT-001`, `name` varchar unik, `contact_name` varchar, `phone` varchar (`08xx-xxxx-xxxx`), `service_hours` varchar, `description` text, `status` (`AKTIF`|`NONAKTIF`), `color` varchar, `icon` varchar, `is_default` bool, `created_at`, `updated_at`. Kontak yang tampil di kartu kontak bila AI tidak bisa menjawab.
3. **cilo.quick_chat_categories** — `id`, `name` varchar unik, `sort_order` int, `created_at`. Tag filter Master Chat Cepat.
4. **cilo.quick_chats** — `id`, `category_id` FK quick_chat_categories (SET NULL), `shortcut` varchar unik diawali `/`, `title` varchar (label chip), `message` text (pertanyaan/balasan instan), `usage_count` int, `status` (`AKTIF`|`NONAKTIF`), `created_at`, `updated_at`.
5. **cilo.system_settings** — `id` smallint PK (selalu 1), `threshold` int default 50 (skala kemiripan cosine 0–100; lihat langkah alur RAG 5), `timeout_seconds` int default 5, `page_size` int default 10, `updated_by` FK users, `updated_at`. **Baris tunggal.**

**Kelompok 2 — Percakapan**

6. **cilo.conversations** — `id`, `code` varchar unik format `CB-00001`, `user_id` FK users, `category_id` FK categories (boleh kosong), `status` (`TERJAWAB`|`SEBAGIAN`|`TIDAK_TERJAWAB`), `total_messages` int, `started_at`, `ended_at`, `created_at`.
7. **cilo.messages** — `id`, `conversation_id` FK conversations (CASCADE), `sender` (`USER`|`BOT`), `text` text, `image_url` varchar(512) (URL Cloudinary lampiran gambar pesan USER — kolom tambahan untuk chat upload image DROID.md), `source` (`SHORTCUT`|`CACHE`|`FAQ`|`RAG`|`FALLBACK`; kosong untuk pesan USER), `quick_chat_id` FK (nullable), `faq_id` FK (nullable), `confidence` numeric(5,2), `unanswered` bool, `cache_hit` bool, `api_call` bool, `error` bool, `error_message` text, `latency_ms` int, `tokens_in` int, `tokens_out` int, `created_at`.
8. **cilo.message_citations** — `id`, `message_id` FK messages (CASCADE), `chunk_id` FK document_chunks (nullable), `faq_id` FK faqs (nullable), `document_title` varchar, `document_version` varchar, `page_number` int, `bab` varchar, `pasal` varchar, `snippet` text, `position` smallint. Metadata sitasi dibekukan saat menjawab agar tetap terbaca meski sumber dihapus.

**Kelompok 3 — Knowledge Base**

9. **cilo.documents** — `id`, `title` varchar, `category_id` FK categories, `version` varchar default `v1.0`, `description` text, `file_name` varchar, `s3_key` varchar (Cloudinary public_id), `file_url` text (secure_url Cloudinary — kolom tambahan, disetujui), `mime_type` varchar, `size_bytes` bigint, `checksum_sha256` char(64), `status` (`PERLU_DIPROSES`|`DIPROSES`|`AKTIF`|`NONAKTIF`|`GAGAL`), `uploaded_by` FK users, `created_at`, `updated_at`, `deleted_at` (soft delete).
10. **cilo.document_chunks** — `id`, `document_id` FK documents (CASCADE), `chunk_index` int, `page_number` int, `bab` varchar, `pasal` varchar, `content` text, `token_count` int, `embedding` vector(768). Embedding menyatu di baris chunk (tanpa tabel terpisah), index HNSW cosine.
11. **cilo.ingest_jobs** — `id`, `document_id` FK documents (CASCADE), `status` (`ANTRE`|`BERJALAN`|`SELESAI`|`GAGAL`), `attempt` smallint, `error_message` text, `started_at`, `finished_at`, `created_at`.
12. **cilo.faqs** — `id`, `question` text, `answer` text, `category_id` FK categories, `status` (`AKTIF`|`PERLU_TINJAUAN`|`NONAKTIF`), `embedding` vector(768), `embedded_at`, `reviewed_at`, `created_by`, `updated_by` FK users, `created_at`, `updated_at`. Embedding menyatu di baris FAQ, index HNSW cosine.

**Kelompok 4 — Sistem**

13. **cilo.audit_logs** — `id` **bigint** PK autoincrement, `user_id` FK users, `action` varchar, `module` (`PERCAKAPAN`|`KNOWLEDGE_BASE`|`PENGATURAN`|`SISTEM`), `entity_type` varchar, `entity_id` varchar, `detail` jsonb, `result` (`BERHASIL`|`GAGAL`), `ip` inet, `created_at`.
14. **cilo.notifications** — `id`, `user_id` FK users (kosong = semua admin), `type` (`INDEKS_SELESAI`|`INDEKS_GAGAL`|`FAQ_PERLU_TINJAUAN`|`SISTEM`), `title` varchar, `body` text, `entity_type`, `entity_id` uuid (nullable), `is_read` bool, `created_at`, `read_at`.

**Migrasi & index** (`config/gorm.go`): tabel lama (`chunk_embeddings`, `citations`, `feedbacks`, `settings`, `admins`) di-drop; bila layout lama terdeteksi (`messages` tanpa kolom `sender`) schema di-reset lalu ke-14 tabel dibuat ulang via AutoMigrate. Index tambahan: HNSW cosine `document_chunks_embedding_hnsw` & `faqs_embedding_hnsw`, partial unique `quick_chats_shortcut_unique`, `users_nik_unique`, `categories_code_unique`, `conversations_code_unique`. **pgvector wajib** — bila ekstensi `vector` tidak tersedia, boot berhenti (`log.Fatal`), bukan lanjut tanpa vektor.

Seed awal (idempoten saat boot cilo-api; DROID.md — seed kategori **Time Management**, **Peraturan Perusahaan**, dan **CTOD**): **pembersihan dulu** — semua baris quick chat, tag chat cepat, dokumen, FAQ, dan kategori di luar set seed (3 kategori di atas) dihapus saat boot (users, settings, percakapan/pesan, audit log, dan notifikasi tidak disentuh; dokumen dihapus hard-delete + cascade chunks). Lalu baris seed dibuat: admin di `users` (sso_id = `ADMIN_EMAIL`, role `ADMIN`), satu baris `system_settings` (threshold 50 — kalibrasi ulang dari 85 lama yang tak terjangkau pada skala cosine sehingga semua pertanyaan in-context turun ke fallback tanpa sitasi; baris lama bernilai persis 85 dimigrasi sekali saat boot, nilai kustom admin tidak disentuh; timeout 5, page_size 10), **tiga kategori**: `KAT-005` Time Management [is_default, Bagian Pengembangan SDM, 0812-3456-7895], `KAT-006` Peraturan Perusahaan [Bagian Hukum & Hubungan Industrial, 0812-3456-7896], `KAT-007` CTOD [Pusat Pengendalian Operasi, 0812-3456-7897]; 3 tag chat cepat (Time Management, Peraturan Perusahaan, CTOD); 7 quick chat (`/tm-ringkas`, `/tm-eisenhower`, `/tm-pomodoro`, `/tm-dua-menit`) + 3 CTOD (`/ctod-apa`, `/ctod-data`, `/ctod-akses`); **Peraturan Perusahaan TIDAK punya quick chat dan FAQ** (hanya kategori quick chat, DROID.md item 4) sehingga memilih kategorinya langsung membuka ajakan chat bebas dan pertanyaan pengguna dijawab dengan sitasi dokumen; 8 FAQ: 5 time management (apa itu time management; prinsip utama; matriks Eisenhower; teknik Pomodoro; aturan dua menit — jawaban mengutip dokumen seed) + 3 CTOD (apa itu CTOD; data apa saja yang dikelola; cara pegawai mengakses data CTOD — FAQ "Bagaimana cara pegawai mengakses data CTOD?" sengaja di-seed **PERLU_TINJAUAN** (DROID.md item 3): tetap dicari vector search namun menunggu tinjauan admin; jawaban mengutip dokumen seed), dan 3 dokumen: PDF **"Panduan Time Management"** — 1 halaman A4 teks vektor (±4 KB) yang **dibuat khusus** (pengertian, prinsip utama, teknik yang dianjurkan, penerapan di tempat kerja, evaluasi mingguan), di-embed ke binary (`cilo-api/docs/knowledge/Panduan Time Management.pdf`, go:embed); dua PDF seed baru juga dibuat khusus dan di-embed: **"Peraturan Perusahaan: PKWT, Cuti, Lembur, dan Pesangon"** (`Peraturan Perusahaan.pdf`, **2 halaman** A4 teks vektor, disarikan dari `docs/knowledge/UU Nomor 27 Tahun 2026.pdf` — fokus PKWT, cuti, lembur, dan pesangon) dan **"Panduan CTOD KAI Commuter"** (`Panduan CTOD.pdf`, **1 halaman** A4 teks vektor — CTOD = Commuter Train Operation Data, sistem data operasi KAI Commuter: pengertian, data yang dikelola, manfaat pegawai, akses); lalu semuanya didaftarkan lewat pipeline ingest sungguhan — upload Cloudinary (folder `cilo/documents`, checksum SHA-256 idempoten) → `documents` `PERLU_DIPROSES` → `ingest_jobs` `ANTRE` → `LPUSH queue:ingest` diproses worker setelah boot. FAQ di-embed via LLM-2 saat boot (question+answer, 768 dim) → `AKTIF`; bila `GEMINI_API_KEY` kosong/embedding gagal → `PERLU_TINJAUAN` (re-save via admin UI meng-embed ulang); rekonsiliasi boot mengisi ulang embedding NULL lalu meng-aktifkan FAQ, KECUALI FAQ yang memang di-seed PERLU_TINJAUAN (CTOD) yang statusnya dipertahankan. Seed dokumen/FAQ dilewati dengan warning bila `CLOUDINARY_URL`/Redis/Gemini tidak tersedia — boot tidak pernah gagal karenanya.

---

## 3. Kontrak API (cilo-api, prefix `/v1`)

Envelop respons (helper): `{ "success": true, "message": "ok", "data": <payload>, "meta": <optional> }`. Error: HTTP non-2xx dengan body sama, `data:null`. Pagination query hanya `page` (1-based) — **`page_size` bukan lagi param** (fix-list DROID.md): baris per halaman diambil dari `system_settings.page_size` (cache Redis, diubah lewat PUT /v1/admin/settings) → `meta: {page, page_size, total, total_pages}`.

### Health
- `GET /health` → `{status:"ok"}` ; `GET /version` → `{version:"1.0.0", service:"cilo-api"}`

### Auth
- `POST /v1/auth/admin/login` `{email,password}` → `{token, admin:{id,name,email,role}}` (`email` = `users.sso_id`, `role` = `admin`). Rate limit via Redis: 10 percobaan / 15 menit / IP. Gagal login → audit_logs module `SISTEM` result `GAGAL`.
- `GET /v1/auth/admin/me` (Bearer, role admin) → `{admin}`
- `POST /v1/auth/sso` (portal) body `{sso_token}` atau dev-mode `{email,name,nik,unit}`. Jika `SSO_DEV_MODE=true`: upsert user by `sso_id`(=email), issue token. Jika false: validasi `sso_token` dengan GET `SSO_BASE_URL` + header `Authorization: Bearer SSO_API_KEY`; gagal → 401. → `{token, user:{id,sso_id,nik,name,unit,role,is_active}}`
- `GET /v1/auth/me` (Bearer, role user) → `{user}`

JWT HS256 claims: `sub` (uuid), `role` (`admin`/`user`), `sso_id`, `name`, `exp`. Middleware: `AdminAuth` & `UserAuth` (cek role), `MobileAuth` (lihat Mobile) di `middleware/auth.middleware.go`.

### Admin (semua butuh AdminAuth, aksi tulis mencatat audit_logs dengan module/result enum)
- Documents:
  - `GET /v1/admin/documents?search=&category_id=&status=&page=` → list + meta (status enum `PERLU_DIPROSES`|`DIPROSES`|`AKTIF`|`NONAKTIF`|`GAGAL`)
  - `POST /v1/admin/documents` **multipart**: `file` + fields `title,category_id,version,description` → upload Cloudinary folder dokumen (resource_type auto, max 25MB, ekstensi pdf/doc/docx/xls/xlsx/txt; **transfer di-chunk 5 MB** via `*io.SectionReader` — SDK cloudinary-go hanya men-chunk sumber berukuran diketahui, `io.Reader` polos dikirim satu request) → insert document `status=PERLU_DIPROSES` (s3_key = public_id, file_url = secure_url, checksum_sha256 dari etag) → insert `ingest_jobs` `ANTRE` → `LPUSH queue:ingest {"document_id":"<uuid>","action":"ingest"}` → 201 **objek dokumen langsung** (tanpa pembungkus `{document:...}`). **Penolakan Cloudinary** (mis. `File size too large. The maximum is 10485760 bytes`) dikembalikan 422 dengan **pesan asli penyedia** + catatan batas paket (paket Free Cloudinary = 10 MB), bukan 500 generik — batas 25 MB aplikasi tetap; berkas >10 MB memang ditolak paket Free sampai di-upgrade.
  - `GET/PUT/DELETE /v1/admin/documents/:id` (PUT tanpa file; DELETE soft delete + hapus aset Cloudinary `s3_key`)
  - `POST /v1/admin/documents/:id/reindex` → hapus chunks lama, status `PERLU_DIPROSES`, insert `ingest_jobs` baru, push job ulang → `{document_id, status}`
- FAQs: `GET/POST /v1/admin/faqs` (+`search`,`status`), `GET/PUT/DELETE /v1/admin/faqs/:id`. Create/update mengisi `embedding` via LLM-2 (`embedFaq`); status enum `AKTIF`|`PERLU_TINJAUAN`|`NONAKTIF`.
- Conversations: `GET /v1/admin/conversations?search=&page=` (search pada `code`/`users.name`/`users.nik`; respons menyertakan `user_name`,`user_nik`,`user_unit`), `GET /v1/admin/conversations/:id` → `{conversation, messages:[{...message, citations:[]}]}`
- Audit: `GET /v1/admin/audit-logs?module=&action=&result=&start=&end=&page=` (`result` juga menerima alias `status`)
- Categories: `GET/POST /v1/admin/categories`, `GET/PUT/DELETE /v1/admin/categories/:id` (kode otomatis `KAT-00x` bila kosong; kategori yang masih dipakai dokumen/FAQ → 409; status `AKTIF`|`NONAKTIF`)
- Quick chats: `GET/POST /v1/admin/quick-chats` (payload: `category_id`, `shortcut` opsional `/xxx` unik, `title`, `message`, `status`), `PUT/DELETE /v1/admin/quick-chats/:id`. `GET` mengembalikan array polos.
- Quick chat categories: `GET/POST /v1/admin/quick-chat-categories`, `PUT/DELETE /v1/admin/quick-chat-categories/:id` (payload `{name, sort_order}`; 409 bila masih dipakai chat cepat)
- Settings: `GET /v1/admin/settings` → `{threshold, timeout_seconds, page_size}` (baris tunggal); `PUT /v1/admin/settings` body parsial dengan kunci yang sama (threshold 0–100, timeout 1–300, page_size 1–100). Fix-list DROID.md: seluruh settings di-cache ke Redis (`cache:system_settings`, tanpa TTL) dan disuntikkan middleware ke setiap request — cache disegarkan saat boot dan setiap PUT; `page_size` menjadi satu-satunya sumber baris-per-halaman semua endpoint list, `threshold`/`timeout_seconds` dipakai alur chat tanpa membaca DB per request.
- Notifications (DROID.md menu 5): `GET /v1/admin/notifications?unread=1&page=` → `{notifications:[], meta}`, `GET /v1/admin/notifications/unread-count` → `{unread}`, `PUT /v1/admin/notifications/:id/read`, `PUT /v1/admin/notifications/read-all` (type enum `INDEKS_SELESAI`|`INDEKS_GAGAL`|`FAQ_PERLU_TINJAUAN`|`SISTEM`)
- Worker ingest: `GET /v1/admin/worker` → `{processed, failed, last_job_at}` (statistik worker background yang menyatu di cilo-api)
- Dashboard: `GET /v1/admin/dashboard` → `{total_conversations, answered, unanswered, cache_hits, shortcut_answers, fallback_answers, active_documents, inactive_documents, total_faqs, active_faqs, total_users, recent_questions:[{id,question,category,time,answered}], daily_stats:[{date,total_conversations,total_messages}]}` (7 hari terakhir; metrik source dari `messages.sender='BOT'`).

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
- `POST /v1/chat/` **multipart/form-data** (chat upload image, DROID.md): field `image` (jpg/png/webp, maks 5MB, wajib) + `message` opsional + `conversation_id` opsional. Gambar diunggah ke Cloudinary (folder `cilo/chat-images`), URL disimpan di `messages.image_url`. Bila ada teks → teks tetap menjalankan pencarian konteks (satu sumber terbaik: 1 FAQ atau 1 chunk dokumen, item 2 chat) dan konteks + gambar dikirim bersama ke LLM-1 (multimodal, inlineData base64); bila tanpa teks → jawaban murni dari gambar. Pesan bergambar tidak memakai cache Redis dan tidak memicu fallback kartu kontak ( gambarnya sendiri menjadi konteks jawaban).
- `GET /v1/chat/conversations?page=` → riwayat user terpaginasi untuk infinite scroll (DROID.md): `data` berisi `id,code,title,message,status,last_message_at,message_count` + `meta` `{page,page_size,total,total_pages}` (page_size dari `system_settings` via cache Redis — fix-list DROID.md, bukan lagi query param). **Item 11:** `title` = **kategori quick chat** percakapan — dari `quick_chat_id` pesan USER pembuka (join `quick_chats` → `quick_chat_categories`); bila bukan pintasan, dari kategori dokumen/FAQ percakapan yang cocok dengan tag chat cepat (pencocokan nama seperti blok quick chat sukses); fallback terakhir teks pembuka terpotong. `message` = nilai title lama: teks pesan pembuka, atau **nama quick chat** bila percakapan dimulai dari pintasan (tidak pernah `/tm-ringkas`).
- `GET /v1/chat/conversations/:id?last_message_id=` → `{conversation, messages:[{id,sender,text,image_url,source,confidence,unanswered,cache_hit,created_at,bubbles,citations}]}` + `meta`. **Kursor `last_message_id` (item 2): param `page`/`page_size` dihapus** — pesan selalu diurut naik (`created_at ASC`) dalam window tetap **10 pesan**; tanpa kursor respons = **10 pesan terbaru**, dan mengisi `last_message_id` (ID pesan acuan, opsional) mengembalikan 10 pesan yang **lebih tua dari pesan tersebut** — window stabil `(created_at, id)` sehingga pesan baru yang masuk saat pengguna menggulir tidak pernah menggeser urutan/menyebabkan duplikat seperti halnya offset `page`. `meta.page` selalu 1; klien mendeteksi awal riwayat dari window yang pendek (< 10 baris). Pesan acuan tidak ditemukan / bukan milik percakapan → 400. **Unduhan dokumen (item 3):** URL tidak dibekukan di `message_citations`, jadi setiap sitasi dokumen dipetakan ulang lewat `chunk_id` → `documents.file_url` yang masih hidup — tautan "Buka dokumen" di transkrip riwayat tetap berfungsi. **Bubble diputar ulang (`buildHistoryBubbles`):** transkrip memakai layout yang sama dengan chat langsung — balasan **fallback** direkonstruksi menjadi empat bagian (permintaan maaf, hint quick chat dengan label sebagai tautan, blok `quick_chat_groups`, lalu bubble `contact` **beserta `contact_card`**), dan sitasi FAQ tetap tampil karena pertanyaannya dibekukan di `document_title` (item 3). **Welcome di transkrip (item 2 conversations):** bila window yang dimuat menjangkau pesan TERSIMPAN pertama (window 10 terbaru dari percakapan pendek, atau halaman terakhir/tertua dari percakapan panjang), backend menyisipkan baris welcome sintetis di urutan paling awal: `{id: "00000000-0000-0000-0000-000000000000", sender: "BOT", is_welcome: true, bubbles: [greeting, intro], created_at: waktu percakapan dibuat}` — greeting memakai nama depan pemilik percakapan. Welcome TIDAK disimpan di DB (hanya disintesis saat baca); klien harus melewatkannya saat memilih kursor `last_message_id` dan menganggap awal riwayat tercapai (`has_older=false`) saat `is_welcome` ada.
- `DELETE /v1/chat/conversations/:id` → hapus percakapan milik user login beserta pesan & sitasinya (cascade; DROID.md). Bukan pemilik → 404.
- `GET /v1/portal/welcome` → `{greeting, intro, quick_chats, quick_chat_groups}` — pesan pembuka percakapan baru (DROID.md): sapaan memakai nama depan user login ("ARIF RACHMAN" → "Halo, Arif! 👋"), plus quick chat aktif. **Quick chat dua tingkat (item 9 + item 1):** `quick_chat_groups` berisi `[{id, name, quick_chats:[]}]` per tag Master Chat Cepat (urut `sort_order, name`; chip tanpa kategori masuk grup "Lainnya" di akhir — grup "Lainnya" yang kosong disembunyikan, tetapi **kategori nyata tetap tampil meski belum punya quick chat** (seed "Peraturan Perusahaan", DROID.md item 4: chip-nya tetap dipilih, membuka ajakan topik, lalu pengguna langsung bertanya dan dijawab dengan sitasi dokumen)) — klien **selalu** menampilkan chip **kategori** dulu (**termasuk saat hanya ada satu kategori**, item 1: welcome, fallback error, dan jawaban sukses); `quick_chats` flat tetap disertakan untuk klien teks sederhana. Memilih kategori mengirim NAMA kategori sebagai pesan teks lewat `POST /v1/chat` (item 1 conversations; bukan expand inline, bukan route terpisah).
- **Topik kategori via `POST /v1/chat` (item 1 conversations):** pesan yang sama persis dengan nama kategori quick chat (case-insensitive; "Lainnya" = bucket chat cepat tanpa kategori) dijawab dengan **bubble topik** dan **tersimpan di DB** (kecuali welcome): (bubble user) teks nama kategori → (bubble bot 1) `Halo, <Nama Depan>! Siap, seputar <Kategori> ya 😊🚆` → (bubble bot 2) **kategori punya quick chat:** bubble `quick_chats` `Kamu dapat menanyakan <A>, <B>, hingga <C>:` disertai chip quick chat kategori (gabungan judul gaya Indonesia: 2 item "A dan B", 3+ item "A, B, hingga C"); **kategori tanpa quick chat:** bubble teks ajakan terbuka saja (`Di KAI Commuter ada cukup banyak aturan dan dokumen kepegawaian nih. … Ceritain aja, biar Cilo bantu carikan ya!`). Pesan bot disimpan `source=SHORTCUT` (jawaban instan, tanpa RAG/cache), percakapan +2 pesan; replay riwayat memasang ulang chip dengan mencocokkan judul yang dibekukan di teks (chip terdegradasi jadi teks bila quick chat-nya dinonaktifkan). Deteksi kategori berjalan SETELAH cek pintasan `/xxx` dan SEBELUM cache Redis/vektor.
- `GET /v1/portal/quick-chats` → aktif, urut `created_at` (tanpa auth, untuk layar login)
- `GET /v1/portal/contacts` → kategori `AKTIF` sebagai `ContactCard` (`code,name,contact_name,description,phone,service_hours,color,icon,is_default`) (tanpa auth)
- `GET /v1/portal/config` → `{app_name, app_description}` (tanpa auth)

CORS allow origins dari `CORS_ORIGINS`.

### Mobile (MobileAuth — path untuk aplikasi Flutter, DROID.md)
Middleware `MobileAuth` mengikuti pola coffice-chatbot (smart JWT):
1. **Token eksternal C-Office didahulukan, TANPA verifikasi signature** — payload body `{fullname, email, nik, userRole}` (juga menerima bentuk nested `{"data": {...}}` ala coffice-chatbot); `nik` wajib tidak kosong. Identitas dipetakan ke baris `cilo.users`: cari by `nik` → by `sso_id`/`email` → buat baru saat pertama kali (sso_id `c-office:<nik>`), lalu refresh nama/unit bila berubah.
2. **Fallback token internal** (HS256 terverifikasi, role `user`) — token hasil `POST /v1/auth/sso`, sehingga portal web bisa memanggil endpoint yang sama.

Endpoint (handler sama dengan portal, identitas dari `resolveRequester`):
- `GET /v1/mobile/welcome` — **endpoint pertama** saat percakapan baru dimulai (DROID.md): `{greeting, intro, quick_chats, quick_chat_groups}`. Nama disapa dari `fullname` token: nama depan title-case ("ARIF RACHMAN" → "Halo, Arif! 👋"), disediakan oleh BE (bukan command pintasan). Urutan tampil di klien: greeting → loading sedikit → intro → loading → **chip kategori quick chat (item 9 + item 1, selalu termasuk saat satu kategori)**.
- `POST /v1/mobile/chat` dengan `message` = **nama kategori quick chat** → bubble topik (item 1 conversations) — alur, teks, dan persistensi sama dengan `POST /v1/chat` (bubble user nama kategori → bubble sapaan → bubble `Kamu dapat menanyakan …:` + chip, atau dua bubble teks saja bila kategori tanpa quick chat).
- `POST /v1/mobile/chat` `{conversation_id?, message}` atau multipart (`image` + `message` opsional) → sama dengan `POST /v1/chat/` (alur RAG bagian 4, respons `bubbles[]`)
- `GET /v1/mobile/conversations?page=` → riwayat terpaginasi + `meta` (infinite scroll, DROID.md); baris sama dengan portal (`title` kategori quick chat + `message`, item 11)
- `GET /v1/mobile/conversations/:id?last_message_id=` → transkrip terkursor (urut naik, window 10 pesan, item 2); kursor `last_message_id` sama dengan endpoint portal
- `DELETE /v1/mobile/conversations/:id` → hapus percakapan milik user (cascade pesan + sitasi; DROID.md)

### Dokumentasi API (Swagger & Postman, DROID.md)
- `GET /swagger` — Swagger UI (HTML ringan, asset dari CDN unpkg)
- `GET /swagger.json` — spesifikasi OpenAPI 3.0.3 lengkap (semua endpoint + schemas), di-serve dari `cilo-api/docs/openapi.json` via `//go:embed`
- `cilo-api/docs/postman_collection.json` — koleksi Postman siap pakai: variabel `base_url`/`admin_token`/`user_token`/`admin_email`/`admin_password`; test script pada Login Admin & Login SSO otomatis menyimpan token ke variabel

---

## 4. Alur RAG (cilo-api `POST /v1/chat/`)

1. **Pintasan chat cepat** (DROID.md flowchart A.2): bila pesan persis sama dengan `shortcut` quick chat aktif (mis. `/tm-ringkas`) → balas INSTAN dengan `message` (templat), tandai pesan `source=SHORTCUT`, naikkan `usage_count`, selesai (tanpa cache/RAG/LLM). **Item 3:** portal & mobile mengirim **`title` quick chat (pertanyaan yang ditanyakan), bukan `message` ataupun `/shortcut`**, saat pengguna memilih kategori quick chat / chip quick chat — bubble pengguna menampilkan apa yang ditanyakan dan balasan bot mengikuti alur RAG/fallback yang sama (solved atau fallback error); `message` (teks pertanyaan) maupun `shortcut` tetap berjalan bila diketik manual oleh user sebagai teks biasa. **Item 11:** setiap pesan USER dicocokkan ke quick chat aktif lewat `title` **atau** `message` **atau** `shortcut` (case-insensitive); bila cocok, `messages.quick_chat_id` pesan itu diisi — inilah tautan yang dipakai riwayat untuk menamai percakapan dengan **kategori** quick chat.
2. Cek cache Redis `chat:ans:<sha256(message trim+lower)>` TTL 600s → jika ada, pakai jawaban cached (tetap simpan messages & citations; pesan BOT ditandai `source=CACHE`).
3. Embed pertanyaan via LLM-2 (Gemini embedding, output 768 dimensi).
4. Pencarian vektor (pgvector, operator `<=>`, cosine) di `cilo.document_chunks.embedding` (join `documents` status `AKTIF`, limit 6) dan `cilo.faqs.embedding` (limit 3; **status `AKTIF` + `PERLU_TINJAUAN`** — FAQ `NONAKTIF` tidak pernah dicari, item 1 chat). Bila embedding gagal, fallback ke pencarian FAQ keyword.
5. Ambang skor: baca `system_settings.threshold` (default 50). Kandidat dengan `score*100 >= threshold` dianggap cocok. **Skala skor = kemiripan cosine (1 − jarak pgvector) dalam persen**: pasangan pertanyaan↔konteks relevan umumnya 45–80, pertanyaan di luar konteks < 40 — itulah sebabnya 85 (default lama) mustahil tercapai dan dikalibrasi ulang ke 50 (chat fix: pertanyaan in-context wajib menghasilkan sitasi FAQ/dokumen; hanya di luar konteks yang fallback). **Komposisi sitasi (item 1+2 chat):** dari semua kandidat lolos threshold dipilih **tepat SATU sitasi — 1 FAQ atau 1 chunk dokumen, yang kecocokannya lebih tinggi** (`selectRetrieval`; skor seri → FAQ menang). FAQ yang dicari berstatus **AKTIF atau PERLU_TINJAUAN** (item 1: FAQ perlu tinjauan menghasilkan sitasi FAQ **atau** dokumen — bukan campuran keduanya), sedangkan FAQ `NONAKTIF` tidak pernah dicari sehingga sitasi murni berasal dari dokumen. Konteks yang dikirim ke LLM-1 (fix-list DROID.md — citation dokumen akurat): bila pemenangnya FAQ, konteks = FAQ itu saja (jawabannya self-contained); bila pemenangnya chunk dokumen, konteks = hingga 4 chunk yang lolos threshold (terbaik dulu) agar jawaban utuh, sementara **sitasi respons tetap tepat satu** — chunk terbaik. **Rescue keyword:** bila tidak ada kandidat yang lolos threshold namun pertanyaan memuat istilah khas (≥4 karakter, di luar stopwords Indonesia; butuh ≥2 istilah berbeda yang kena, atau satu istilah ≥6 karakter) yang harfiah muncul di isi/judul chunk dokumen AKTIF, chunk itu tetap dipakai sebagai konteks+sitasi — skor vektor asli dipertahankan bila chunk juga muncul di hasil vektor, selain itu skor nominal 0,5.
6. **Tidak ada kandidat cocok → fallback** (`answered=false`, `source=FALLBACK`; fix-list DROID.md: fallback TIDAK membawa citation — `citations` kosong, dan riwayat ikut menyaring citation balasan unanswered lama). **Item 3 chat (revisi):** bila percakapan ini SUDAH pernah menampilkan balasan dengan sitasi dan pesan sekarang adalah tindak lanjut ringan di luar konteks namun **tidak sangat acak** — basa-basi/apresiasi/pertanyaan lanjutan seperti "terima kasih", "oke", "ada lagi selain time management?" — pesan tetap **DIJAWAB** (`answered=true`, `source=RAG`, confidence 0): LLM-1 membalas singkat & hangat tanpa konteks retrieval dan **tanpa sitasi** (tidak ada kartu kontak; system instruction khusus + daftar topik quick chat aktif sebagai konteks ringan; cache Redis dilewati). Deteksinya `isConversationalFollowUp`: pesan ternormalisasi (huruf kecil, tanpa tanda baca/angka) ≤ 60 karakter dan (≤ 4 kata yang memuat token basa-basi — "terima kasih", "oke", "halo", "sudah", "selesai", … — atau ≤ 10 kata yang memuat frasa lanjutan — "ada lagi", "topik lain", "selain itu", "bisa tanya apa", …). Pertanyaan pengetahuan ("bagaimana dengan cuti" tanpa bahasan cuti di knowledge base) atau yang sangat acak ("tau nama saya?") tidak pernah cocok dan tetap jatuh ke fallback di bawah. Pemeriksaan ini berjalan SEBELUM cache Redis. Respons fallback membawa **`bubbles[]` berurutan** (DROID.md):
   - bubble `text` (1): `Mohon maaf ya, Bpk/Ibu. 🙏 Data atau informasi mengenai "<pesan>" saat ini belum tersedia di sistem basis data Cilo.`
   - bubble `text` (2): `Kamu bisa coba tanyakan seputar {quick_chats}! 😊` — `{quick_chats}` diganti **judul Quick Chat aktual**, BUKAN tulisan literal "Quick Chat"
   - bubble `quick_chat_groups` (3): blok "Fitur Quick Chat" **dua tingkat (item 9 + item 1)** — chip kategori quick chat tampil dulu (`quick_chat_groups:[{id,name,quick_chats}]`, **selalu, termasuk saat hanya ada satu kategori**), quick chat anak muncul setelah kategori diklik
   - bubble `contact` (4): hint `Jika informasi yang Anda cari memerlukan konfirmasi khusus dari bagian Human Capital, Anda dapat langsung mengajukan tiket ke tim SDM.` + `contact_card` (kategori `is_default`, berisi `category_name/contact_name/phone/service_hours/description`)

   Field `answer` memuat bagian teks yang digabung (untuk transkrip/klien sederhana).
7. **Ada kandidat cocok → jawaban berhasil** (`answered=true`): prompt ke LLM-1 (`GEMINI_MODEL`) berisi system instruction (asisten HR internal Cilo, jawab ringkas & sopan Bahasa Indonesia, gunakan HANYA konteks, sebut nomor sumber `[1]`) + konteks potongan dokumen & FAQ. temperature 0.2, maxOutputTokens 1024, timeout dari `system_settings.timeout_seconds`. `source=RAG` bila ada chunk dokumen yang lolos threshold, `source=FAQ` bila hanya FAQ.
   - **Layout bubble sukses**: tiap **paragraf jawaban menjadi bubble `text` tersendiri** (dipisah baris kosong), lalu **opsional** bubble `quick_chat_groups` (dua tingkat, item 9 + item 1: chip kategori tampil dulu **selalu, termasuk saat hanya satu kategori** → klik → quick chat anak) — hanya ditambahkan bila kategori sumber jawaban diketahui dan ada quick chat aktif pada tag terkait (DROID.md: blok Quick Chat opsional tergantung kategori).
     **Catatan penghubung:** `quick_chats.category_id` mengarah ke `quick_chat_categories` (tag Master Chat Cepat), BUKAN ke `categories` yang dipakai dokumen/FAQ. Karena kedua tabel tidak punya relasi langsung, pencocokan dilakukan **berdasarkan nama**: tag dianggap terkait bila namanya sama (abaikan besar-kecil huruf/spasi) atau salah satu nama memuat nama lainnya — mis. tag `Kepegawaian` cocok dengan kategori `Kepegawaian & HR`. Nama tag < 3 karakter hanya cocok bila persis sama (agar `HR` tidak menarik kategori lain). Jadi mengubah nama tag/kategori di Master memengaruhi blok ini.
   - Sitasi diambil dari kandidat terpilih langkah 5 — **tepat satu: 1 FAQ atau 1 chunk dokumen dengan kecocokan tertinggi (item 2 chat)** (`document_title`, `document_version`, `page_number`, `bab`, `pasal`, `snippet`, `score`), disimpan ke `message_citations`. **Item 3:** sitasi FAQ tidak punya judul dokumen, sehingga **pertanyaan FAQ dibekukan pada kolom `document_title`** (dipotong 255 karakter) agar tetap tampil saat transkrip diputar ulang — di portal sitasi FAQ dirender sebagai **bubble tersendiri**, bukan chip sejajar dengan chip dokumen.
8. Simpan pesan BOT (`sender=BOT`, `text` jawaban, `source`, `confidence`, `latency_ms`, `unanswered`), insert citations dengan `position` berurutan, update conversation (`total_messages`, `status`, `category_id`), simpan cache Redis.
9. **Pesan bergambar** (multipart, DROID.md chat upload image): alurnya paralel — langkah 1–2 dilewati (pintasan hanya untuk teks; cache Redis tidak dipakai). Bila ada teks, langkah 3–5 berjalan dengan teks tersebut (satu sumber terbaik: 1 FAQ atau 1 chunk dokumen), lalu LLM-1 dipanggil multimodal (`inlineData` base64 gambar + prompt konteks) memakai system instruction khusus gambar; bila tanpa teks atau tanpa kandidat cocok, LLM-1 menjawab murni dari gambar (`source=RAG`, `answered=true`, tanpa fallback kartu kontak). Gambar disimpan di Cloudinary `cilo/chat-images`, URL di `messages.image_url`.
10. Jawaban Gemini dipanggil via REST `POST https://generativelanguage.googleapis.com/v1beta/models/{model}:generateContent?key=...` (net/http). Embedding via `:embedContent` (response `embedding.values`, 768) dan `:batchEmbedContents` untuk batch. **Kegagalan LLM-1 (mis. 502/`context deadline exceeded`, fix-list DROID.md):** request TIDAK gagal — chat menjawab dengan **fallback error saja**: layout fallback yang sama namun permintaan maafnya khusus kegagalan ("Cilo sedang kesulitan menghubungi pusat pengetahuan…"), `answered=false`, `source=FALLBACK`, tanpa citation, pertukaran tetap tersimpan normal, dan fallback error TIDAK masuk cache Redis (kegagalannya transien). Berlaku untuk jalur teks, gambar, maupun balasan basa-basi (langkah 6).

---

## 5. Worker Ingest (proses background di dalam cilo-api)

Berjalan sebagai goroutine di dalam cilo-api (DROID.md: cilo-worker digabung, tidak dipisah); dimatikan lewat `INGEST_WORKER_ENABLED=false`. Statistiknya: `GET /v1/admin/worker` (AdminAuth) → `{processed, failed, last_job_at}`. Shutdown: `SIGTERM` → HTTP server berhenti menerima → loop berhenti setelah job yang sedang berjalan selesai.

- Loop: `BRPOP queue:ingest 5s`; job `{"document_id","action"}` action `ingest`|`reindex`. Setiap job mencatat baris `cilo.ingest_jobs`: `ANTRE` (saat enqueue) → `BERJALAN` (saat diambil) → `SELESAI`/`GAGAL` (+`error_message`).
- `ingest`: set document `DIPROSES` → unduh `file_url` via net/http (max 100MB); **bila ditolak 401/403** (akun Cloudinary yang mensyaratkan URL pengiriman bertanda tangan, atau aset `authenticated` — log "unexpected status 401 Unauthorized"), unduh diulang memakai **URL pengiriman bertanda tangan** yang dibangun dari kredensial SDK (`SignedDeliveryURL`: coba delivery type `upload` lalu `authenticated`, pdf = aset `image`, lainnya `raw`) → parse per ekstensi/mime:
  - `pdf`: github.com/ledongthuc/pdf (gabung teks per halaman, catat nomor halaman)
  - `docx`: archive/zip + `word/document.xml`, ambil teks node `<w:t>`, pemisah paragraf `</w:p>`
  - `xlsx`/`xls`: github.com/xuri/excelize/v2, semua sheet, sel per baris digabung " | ", baris per "\n"
  - `txt`: langsung
- Chunking: pecah per paragraf, akumulasi ±1200 karakter, overlap 150 karakter dari ekor chunk sebelumnya.
- Notifikasi: setelah job indeks selesai/gagal, worker menulis baris `cilo.notifications` (`INDEKS_SELESAI`/`INDEKS_GAGAL`) agar muncul di bel notifikasi web admin (kegagalan menulis notifikasi tidak menggagalkan job).
- Embedding batch (≤32 teks per request `batchEmbedContents`), simpan ke `cilo.document_chunks` (termasuk kolom `embedding` pgvector), lalu document `status=AKTIF`. Error → `GAGAL` + log.
- `reindex`: hapus `document_chunks` lama sebelum proses ulang (dijadwalkan oleh endpoint reindex).

---

## 6. Struktur Proyek

### cilo-api (Gaya c-access; worker ingest menyatu di dalamnya)
```
cilo-api/
├── app/
│   ├── auth/          auth.handler.go, auth.model.go, auth.repository.go, auth.usecase.go
│   ├── chat/          chat.usecase.go (RAG + bubbles), chat.model.go (Bubble/BubbleType), chat.code.go (CB-xxxxx), riwayat
│   ├── document/      (upload Cloudinary + CRUD + reindex + enqueue)
│   ├── faq/
│   ├── conversation/  (admin list/detail)
│   ├── category/      category.code.go (generator KAT-00x)
│   ├── quickchat/     (quick chats + quick chat categories)
│   ├── setting/       (baris tunggal system_settings)
│   ├── audit/         (module/result normalization helpers)
│   ├── ingest/        ingest.go (pipeline), loop.go (BRPOP queue:ingest), ingest.handler.go (GET /v1/admin/worker)
│   ├── notification/
│   └── dashboard/
├── config/            app.go (Bootstrap DI), fiber.go, gorm.go (migrasi 14 tabel + seed + index HNSW), redis.go, viper.go, logrus.go, validator.go
├── entity/            satu file per tabel DROID.md (user, category, quick_chat_category, quick_chat, system_setting, conversation, message, message_citation, document, document_chunk, ingest_job, faq, audit_log, notification), TableName() "cilo.xxx"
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
