FROM golang:1.26-alpine AS build
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /cilo-api .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata
# DROID.md fix-list: timezone kontainer Asia/Jakarta (respons terhadap error
# Gemini "User location is not supported" — identitas wilayah konsisten WIB).
ENV TZ=Asia/Jakarta
WORKDIR /app
COPY --from=build /cilo-api /app/cilo-api
EXPOSE 3081
ENTRYPOINT ["/app/cilo-api"]
