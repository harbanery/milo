FROM node:22-alpine AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci

FROM node:22-alpine AS build
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY . .
# Sumber env NEXT_PUBLIC_* (DROID.md): nilai diambil dari .env aplikasi ini —
# `next build` memuat .env/.env.production secara otomatis dari build context
# (pastikan .dockerignore tidak mengecualikannya). Dokploy menulis env
# aplikasinya ke file .env di direktori proyek sebelum build, sehingga nilai
# yang diubah di UI ikut terpakai. Build-arg di bawah HANYA override bila
# diisi eksplisit non-kosong (--build-arg NEXT_PUBLIC_API_URL=...); ARG
# dibiarkan kosong supaya tidak menimpa .env — pola ARG+ENV dengan default
# inilah yang dulu memaksa nilai lama ikut tertanam di bundle.
# Urutan: build-arg non-kosong > .env > fallback default di variables.ts.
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
# DROID.md fix-list: timezone kontainer Asia/Jakarta (respons terhadap error
# Gemini "User location is not supported" — identitas wilayah konsisten WIB).
RUN apk add --no-cache tzdata
ENV NODE_ENV=production PORT=3080 HOSTNAME=0.0.0.0 TZ=Asia/Jakarta
COPY --from=build /app/.next/standalone ./
COPY --from=build /app/.next/static ./.next/static
COPY --from=build /app/public ./public
EXPOSE 3080
CMD ["node", "server.js"]
