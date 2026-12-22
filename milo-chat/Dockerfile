FROM node:22-alpine AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci

FROM node:22-alpine AS build
WORKDIR /app
COPY --from=deps /app/node_modules ./node_modules
COPY . .
ARG NEXT_PUBLIC_API_URL=https://milo.nailoong.web.id/v1
ARG NEXT_PUBLIC_APP_NAME="Milo"
ARG NEXT_PUBLIC_CLIENT_LOGS=true
ENV NEXT_PUBLIC_API_URL=$NEXT_PUBLIC_API_URL NEXT_PUBLIC_APP_NAME=$NEXT_PUBLIC_APP_NAME NEXT_PUBLIC_CLIENT_LOGS=$NEXT_PUBLIC_CLIENT_LOGS
RUN npm run build

FROM node:22-alpine AS runner
WORKDIR /app
# DROID.md fix-list: timezone kontainer Asia/Jakarta (respons terhadap error
# Gemini "User location is not supported" — identitas wilayah konsisten WIB).
RUN apk add --no-cache tzdata
ENV NODE_ENV=production PORT=3082 HOSTNAME=0.0.0.0 TZ=Asia/Jakarta
COPY --from=build /app/.next/standalone ./
COPY --from=build /app/.next/static ./.next/static
COPY --from=build /app/public ./public
EXPOSE 3082
CMD ["node", "server.js"]
