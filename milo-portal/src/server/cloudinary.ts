import { v2 as cloudinary } from "cloudinary";
import { createHash } from "node:crypto";

import { CLOUDINARY_URL } from "./env";

// Cloudinary wrapper mirroring helper.CloudinaryClient in milo-api: documents
// are uploaded to the milo/documents folder with resource_type "auto"
// (PDFs land as "image" assets, everything else as "raw" — destroy must pass
// the matching resource type).

export const DOCUMENT_FOLDER = "milo/documents";

let configured = false;

function ensureConfigured(): boolean {
  if (!CLOUDINARY_URL) return false;
  if (!configured) {
    cloudinary.config(true); // parse CLOUDINARY_URL=cloud://key:secret@cloud
    configured = true;
  }
  return true;
}

export interface UploadResult {
  publicId: string;
  secureUrl: string;
  /** Cloudinary etag hashed to a 64-char sha256 (uploadChecksum in Go). */
  checksum: string;
}

/** Upload a document buffer; throws Error with the provider reason. */
export async function uploadDocument(
  fileName: string,
  buffer: Buffer
): Promise<UploadResult> {
  if (!ensureConfigured()) {
    throw new Error("Cloudinary belum dikonfigurasi");
  }

  const result = await new Promise<UploadResult>((resolve, reject) => {
    const stream = cloudinary.uploader.upload_stream(
      { folder: DOCUMENT_FOLDER, resource_type: "auto", display_name: fileName },
      (err, uploaded) => {
        if (err || !uploaded) {
          reject(new Error(err?.message ?? "Gagal mengunggah file"));
          return;
        }
        const checksum = uploaded.etag
          ? createHash("sha256").update(uploaded.etag).digest("hex")
          : "";
        resolve({ publicId: uploaded.public_id, secureUrl: uploaded.secure_url, checksum });
      }
    );
    stream.end(buffer);
  });

  return result;
}

/** Remove a stored asset; "not found" is success so delete stays idempotent. */
export async function destroyAsset(publicId: string, resourceType: "image" | "raw"): Promise<void> {
  if (!ensureConfigured()) throw new Error("Cloudinary belum dikonfigurasi");
  await new Promise<void>((resolve, reject) => {
    void cloudinary.uploader.destroy(
      publicId,
      { resource_type: resourceType },
      (err, result) => {
        if (err) {
          reject(new Error(err.message));
          return;
        }
        // result === 'not found' still resolves: the DB row is the source of
        // truth for deletion (DestroyAsset in Go treats it the same way).
        if (result?.result && result.result !== "ok" && result.result !== "not found") {
          reject(new Error(`Cloudinary destroy rejected: ${result.result}`));
          return;
        }
        resolve();
      }
    );
  });
}

/** Map a file extension to the Cloudinary resource type used at upload. */
export function cloudinaryResourceType(extension: string): "image" | "raw" {
  return extension.toLowerCase() === "pdf" ? "image" : "raw";
}

