import { createHash, randomUUID } from "node:crypto";

import { Client } from "minio";

import { MINIO_ACCESS_KEY, MINIO_BUCKET, MINIO_ENDPOINT, MINIO_SECRET_KEY, MINIO_SSL } from "./env";

// MinIO wrapper mirroring helper.MinioClient in cilo-api (DROID.md fix-list
// minio): documents are uploaded to chatbot/documents as S3 objects. The row
// stores the DURABLE reference "minio://<bucket>/<key>" — the cilo-api
// worker presigns a fresh download URL per ingest job, so nothing in the
// database ever expires.

export const MINIO_SCHEME = "minio://";
// MinIO folder prefix (DROID.md fix-list minio): "chatbot/*" — the
// Cloudinary provider keeps its legacy "cilo/*" folders.
export const DOCUMENT_FOLDER = "chatbot/documents";

let client: Client | null = null;

export function minioConfigured(): boolean {
  return Boolean(MINIO_ENDPOINT && MINIO_ACCESS_KEY && MINIO_SECRET_KEY && MINIO_BUCKET);
}

/** "host:9000" → { endPoint: "host", port: 9000 } (port optional). */
function parseEndpoint(endpoint: string): { endPoint: string; port?: number } {
  const [host, port] = endpoint.split(":");
  return port ? { endPoint: host, port: Number(port) } : { endPoint: host };
}

function ensureClient(): Client {
  if (!minioConfigured()) {
    throw new Error("MinIO belum dikonfigurasi");
  }
  if (!client) {
    const { endPoint, port } = parseEndpoint(MINIO_ENDPOINT);
    client = new Client({
      endPoint,
      port,
      useSSL: MINIO_SSL,
      accessKey: MINIO_ACCESS_KEY,
      secretKey: MINIO_SECRET_KEY,
    });
  }
  return client;
}

export interface UploadResult {
  /** S3 object key (the row's s3_key). */
  publicId: string;
  /** Durable reference "minio://<bucket>/<key>" (the row's file_url). */
  secureUrl: string;
  /** sha256 of the file bytes (uploadChecksum in Go). */
  checksum: string;
}

/** Collapse anything unsafe out of the stored file name. */
function sanitizeFileName(fileName: string): string {
  const cleaned = fileName.trim().replace(/[^a-zA-Z0-9._-]+/g, "-");
  return cleaned || "file";
}

/** Upload a document buffer to the configured bucket. */
export async function uploadDocument(
  fileName: string,
  buffer: Buffer,
  contentType?: string
): Promise<UploadResult> {
  const s3 = ensureClient();
  const objectKey = `${DOCUMENT_FOLDER}/${randomUUID()}-${sanitizeFileName(fileName)}`;
  await s3.putObject(MINIO_BUCKET, objectKey, buffer, buffer.length, {
    ...(contentType ? { "Content-Type": contentType } : {}),
  });
  return {
    publicId: objectKey,
    secureUrl: `${MINIO_SCHEME}${MINIO_BUCKET}/${objectKey}`,
    checksum: createHash("sha256").update(buffer).digest("hex"),
  };
}

/** Split "minio://<bucket>/<key>" (falls back to the configured bucket). */
function parseObjectRef(ref: string): { bucket: string | null; key: string } {
  if (!ref.startsWith(MINIO_SCHEME)) return { bucket: null, key: ref };
  const rest = ref.slice(MINIO_SCHEME.length);
  const [bucket, ...keyParts] = rest.split("/");
  const key = keyParts.join("/").trim();
  return { bucket: bucket || null, key };
}

/** Remove a stored object; S3 removes are idempotent (missing = ok). */
export async function destroyAsset(ref: string): Promise<void> {
  const s3 = ensureClient();
  const { bucket, key } = parseObjectRef(ref);
  if (!key) throw new Error("Referensi objek MinIO tidak valid");
  await s3.removeObject(bucket ?? MINIO_BUCKET, key);
}
