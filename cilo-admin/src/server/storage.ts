import * as cloudinaryStorage from "./cloudinary";
import * as minioStorage from "./minio";
import { CLOUDINARY_URL } from "./env";

// Storage facade (DROID.md fix-list minio): "jika ada cloudinary url maka
// pakai cloudinary, jika ada minio data maka menggunakan minio". Uploads
// follow the ACTIVE provider; deletions follow the ROW — old Cloudinary
// rows keep their destroy semantics when the deployment switches to MinIO,
// so a provider migration never orphans existing files.

export type StorageProvider = "cloudinary" | "minio" | null;

/** The provider used for NEW uploads (cloudinary wins when configured). */
export function storageProvider(): StorageProvider {
  if (CLOUDINARY_URL) return "cloudinary";
  if (minioStorage.minioConfigured()) return "minio";
  return null;
}

export type UploadResult = cloudinaryStorage.UploadResult;

/** Upload a document via the active provider. */
export async function uploadDocument(
  fileName: string,
  buffer: Buffer,
  contentType?: string
): Promise<UploadResult> {
  if (storageProvider() === "cloudinary") {
    return cloudinaryStorage.uploadDocument(fileName, buffer);
  }
  if (minioStorage.minioConfigured()) {
    return minioStorage.uploadDocument(fileName, buffer, contentType);
  }
  throw new Error("Penyimpanan belum dikonfigurasi");
}

/** Human label of the active provider (error messages, audit detail). */
export function storageLabel(): string {
  return storageProvider() ?? "belum dikonfigurasi";
}

/** Folder prefix of the active provider's document uploads (audit detail). */
export function documentFolder(): string {
  return storageProvider() === "minio"
    ? minioStorage.DOCUMENT_FOLDER
    : cloudinaryStorage.DOCUMENT_FOLDER;
}

/**
 * Delete a document's stored asset BY ITS ROW: a file_url starting with
 * minio:// removes the S3 object, anything else destroys the Cloudinary
 * asset (resourceType follows how it was uploaded — pdf lands as "image").
 */
export async function destroyDocumentAsset(fileUrl: string, s3Key: string, extension: string): Promise<void> {
  if (fileUrl.startsWith(minioStorage.MINIO_SCHEME)) {
    await minioStorage.destroyAsset(fileUrl);
    return;
  }
  await cloudinaryStorage.destroyAsset(s3Key, cloudinaryStorage.cloudinaryResourceType(extension));
}

/** Map a file extension to the Cloudinary resource type used at upload. */
export { cloudinaryResourceType } from "./cloudinary";

/** Default lease of a presigned URL served to the admin browser (seconds).
 *  Mirrors helper.citationPresignTTL in cilo-api — links are re-signed on
 *  every response, so this only bounds a single page load. */
const FILE_URL_TTL_SECONDS = 24 * 3600;

/**
 * Resolve a stored row URL (documents.file_url, messages.image_url) into a
 * client-renderable URL (DROID.md fix-list minio bucket private: links
 * without a token are denied). minio:// references and bare object keys
 * presign against the configured bucket; an UNSIGNED endpoint URL
 * ("http://<endpoint>/<bucket>/<key>" written by the Laravel admin,
 * docs/document.php) presigns too; everything else (Cloudinary secure URLs)
 * passes through unchanged. An unresolvable minio reference returns "" so
 * the UI hides the link instead of rendering a dead one. Mirrors
 * helper.Storage.ResolveCitationURL in cilo-api.
 */
export async function resolveFileUrl(fileUrl: string | null | undefined): Promise<string> {
  const raw = (fileUrl ?? "").trim();
  if (!raw) return "";

  const isObjectRef = raw.startsWith(minioStorage.MINIO_SCHEME) || minioStorage.isBareObjectKey(raw);
  if (!isObjectRef) {
    if (!minioStorage.minioConfigured()) return raw;
    const key = minioStorage.endpointObjectKey(raw);
    if (key === null) return raw;
    try {
      return await minioStorage.presignObjectUrl(key, FILE_URL_TTL_SECONDS);
    } catch (err) {
      console.error("[storage] presign endpoint url failed:", err);
      return "";
    }
  }

  if (!minioStorage.minioConfigured()) return "";
  try {
    return await minioStorage.presignObjectUrl(raw, FILE_URL_TTL_SECONDS);
  } catch (err) {
    console.error("[storage] presign object url failed:", err);
    return "";
  }
}
