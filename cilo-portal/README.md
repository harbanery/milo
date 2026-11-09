# cilo-portal

Portal karyawan Cilo — chat UI untuk asisten HR berbasis RAG. Semua data diambil
melalui REST API `cilo-api` (tidak ada database di frontend).

## Stack

- Next.js 16 (App Router, `output: "standalone"`) + React 19
- Tailwind CSS 4 (`@tailwindcss/turbopack`)
- axios + zustand (persist) + lucide-react

## Environment

Salin `.env.example` lalu sesuaikan:

```
NEXT_PUBLIC_API_URL=http://localhost:3081/v1
NEXT_PUBLIC_APP_NAME=Cilo
```

## Menjalankan

```bash
npm install
npm run dev   # http://localhost:3082
```

Build produksi:

```bash
npm run build
npm start     # port 3082
```

## Fitur

- Login SSO dev-mode (`POST /v1/auth/sso` → nama + email kantor)
- Chat RAG dengan indikator mengetik, sitasi (dokumen/FAQ) yang dapat dibuka,
  dan tombol umpan balik 👍/👎
- Kartu Kontak (`GET /v1/portal/contacts`) via tombol "Kontak" atau chip sitasi
- Chat cepat (`GET /v1/portal/quick-chats`) di layar login & sambutan
- Riwayat percakapan (drawer kiri, `GET /v1/chat/conversations`)
