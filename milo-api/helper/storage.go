package helper

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"
)

// Storage is the file-storage facade of milo-api (DROID.md fix-list minio:
// "jika ada cloudinary url maka pakai cloudinary, jika ada minio data maka
// menggunakan minio"). CLOUDINARY_URL wins when set; the MINIO_* values are
// the fallback provider. Both pointers stay nil when their config is absent,
// and callers treat a nil *Storage (or nil members) as "feature disabled".
type Storage struct {
	Cloudinary *CloudinaryClient
	Minio      *MinioClient
}

// imagePresignTTL is how long a presigned chat-image URL stays valid. The
// stored reference (minio://bucket/key) never expires — history endpoints
// presign a fresh URL on every read, so this only bounds a single response.
const imagePresignTTL = 24 * time.Hour

// documentPresignTTL bounds the worker's document download URL (the ingest
// job consumes it immediately, so a short lease is enough).
const documentPresignTTL = 15 * time.Minute

// citationPresignTTL is how long a presigned document link inside a chat
// response stays valid. Citations presign fresh on every read (live answer,
// proven replay, history detail), so like imagePresignTTL this only bounds
// a single response — the stored file_url itself never expires.
const citationPresignTTL = 24 * time.Hour

// NewStorage builds the provider pair from configuration. A provider is
// enabled only when its values are present; a BROKEN configuration (values
// set but invalid) is an error so misconfiguration is visible at boot
// instead of surfacing as per-upload 502s. Having neither provider errors
// too — chat image uploads would 503 and document downloads would fail.
func NewStorage(cloudinaryURL string, minioEndpoint string, minioAccessKey string, minioSecretKey string, minioBucket string, minioSSL bool, minioRegion string) (*Storage, error) {
	storage := &Storage{}

	if strings.TrimSpace(cloudinaryURL) != "" {
		client, err := NewCloudinaryClient(cloudinaryURL)
		if err != nil {
			return nil, err
		}
		storage.Cloudinary = client
	}
	minioConfigured := strings.TrimSpace(minioEndpoint) != "" || strings.TrimSpace(minioAccessKey) != "" ||
		strings.TrimSpace(minioSecretKey) != "" || strings.TrimSpace(minioBucket) != ""
	if minioConfigured {
		client, err := NewMinioClient(minioEndpoint, minioAccessKey, minioSecretKey, minioBucket, minioSSL, minioRegion)
		if err != nil {
			return nil, err
		}
		storage.Minio = client
	}

	if storage.Cloudinary == nil && storage.Minio == nil {
		return nil, fmt.Errorf("no storage provider configured: set CLOUDINARY_URL or MINIO_ENDPOINT/MINIO_ACCESS_KEY/MINIO_SECRET_KEY/MINIO_BUCKET")
	}
	return storage, nil
}

// Provider names the active provider for new uploads ("cloudinary",
// "minio"); empty means no provider at all.
func (s *Storage) Provider() string {
	if s == nil {
		return ""
	}
	if s.Cloudinary != nil {
		return "cloudinary"
	}
	if s.Minio != nil {
		return "minio"
	}
	return ""
}

// UploadImage stores a chat image and returns two URLs: storedRef is what
// lives in the database (a Cloudinary secure URL, or a durable minio://
// reference) and displayURL is what a client may render right away (the
// Cloudinary URL, or a presigned MinIO URL that expires after imagePresignTTL).
func (s *Storage) UploadImage(ctx context.Context, fileName string, contentType string, reader io.Reader, size int64) (storedRef string, displayURL string, err error) {
	if s == nil {
		return "", "", fmt.Errorf("storage is not configured")
	}
	if s.Cloudinary != nil {
		result, err := s.Cloudinary.UploadImage(ctx, fileName, reader, size)
		if err != nil {
			return "", "", err
		}
		return result.SecureURL, result.SecureURL, nil
	}
	if s.Minio != nil {
		storedRef, err := s.Minio.UploadImage(ctx, fileName, contentType, reader, size)
		if err != nil {
			return "", "", err
		}
		displayURL, err := s.Minio.ResolveObjectURL(ctx, storedRef, imagePresignTTL)
		if err != nil {
			return "", "", err
		}
		return storedRef, displayURL, nil
	}
	return "", "", fmt.Errorf("storage is not configured")
}

// ResolveImageURL turns a stored image reference into a renderable URL.
// Cloudinary references are permanent and pass through unchanged; minio://
// references are presigned fresh (imagePresignTTL) so chat history keeps
// working long after the upload; an UNSIGNED http(s) URL pointing at the
// configured MinIO endpoint is presigned too (DROID.md fix-list minio:
// private bucket URLs without a token are denied on mobile). An
// unresolvable reference returns "" — callers hide the image rather than
// render a dead URL.
func (s *Storage) ResolveImageURL(ctx context.Context, storedRef string) string {
	if storedRef == "" {
		return ""
	}
	if !IsMinioObjectURL(storedRef) {
		if s != nil && s.Minio != nil {
			if signed, matched, err := s.Minio.PresignEndpointURL(ctx, storedRef, imagePresignTTL); matched && err == nil {
				return signed
			}
		}
		return storedRef
	}
	if s == nil || s.Minio == nil {
		return ""
	}
	resolved, err := s.Minio.ResolveObjectURL(ctx, storedRef, imagePresignTTL)
	if err != nil {
		return ""
	}
	return resolved
}

// ResolveDocumentURL turns a stored document file URL into a downloadable
// URL for the ingest worker. minio:// references are presigned with a short
// lease (documentPresignTTL); BARE object keys (no scheme, DROID.md fix-list
// worker "unsupported protocol scheme") were stored by builds that saved the
// key itself — they are presigned against the configured bucket; an
// UNSIGNED http(s) URL pointing at the configured MinIO endpoint (the
// admin's Storage::url(), docs/document.php) is presigned too so the worker
// survives a private bucket; everything else (Cloudinary secure URLs) is
// returned as-is — the worker's signed-URL fallback keeps handling those.
func (s *Storage) ResolveDocumentURL(ctx context.Context, fileURL string) (string, error) {
	if IsBareObjectKey(fileURL) {
		if s == nil || s.Minio == nil {
			return "", fmt.Errorf("document file_url %q is a bare minio object key but the minio provider is not configured", fileURL)
		}
		fileURL = BuildMinioObjectURL(s.Minio.Bucket, fileURL)
	}
	if !IsMinioObjectURL(fileURL) {
		if s != nil && s.Minio != nil {
			if signed, matched, err := s.Minio.PresignEndpointURL(ctx, fileURL, documentPresignTTL); matched {
				if err != nil {
					return "", err
				}
				return signed, nil
			}
		}
		return fileURL, nil
	}
	if s == nil || s.Minio == nil {
		return "", fmt.Errorf("document is stored on minio but the minio provider is not configured")
	}
	return s.Minio.ResolveObjectURL(ctx, fileURL, documentPresignTTL)
}

// ResolveCitationURL turns a stored document file_url into the download URL
// placed on a chat citation (DROID.md fix-list minio: a PRIVATE bucket
// denies the unsigned "http://<endpoint>/<bucket>/<key>" the admin stores,
// so the mobile "Buka dokumen" link needs a signed token). minio://
// references and bare object keys presign against the configured bucket;
// unsigned http(s) URLs that point at the configured MinIO endpoint presign
// as well; everything else (Cloudinary secure URLs) passes through
// unchanged. An unresolvable minio reference returns "" so callers hide the
// link instead of rendering a dead URL. Presigning happens per read with
// citationPresignTTL — nothing long-lived is persisted or cached.
func (s *Storage) ResolveCitationURL(ctx context.Context, fileURL string) string {
	url, _ := s.ResolveCitationLink(ctx, fileURL)
	return url
}

// ResolveCitationLink is ResolveCitationURL with the link's liveness
// reported (docs/my_concern.md §3.7 P9/P10: "indikator URL gagal" +
// "url_expires_at"): the second return is the expiry instant of the
// presigned MinIO lease (now + citationPresignTTL), nil for permanent
// pass-through URLs (Cloudinary) and for URLs that failed to resolve. The
// caller decides how honest to be about a link that may go stale while the
// chat sits open on the user's screen.
func (s *Storage) ResolveCitationLink(ctx context.Context, fileURL string) (string, *time.Time) {
	fileURL = strings.TrimSpace(fileURL)
	if fileURL == "" {
		return "", nil
	}
	if s == nil || s.Minio == nil {
		// Without the minio provider only public URLs (Cloudinary) stay
		// usable; minio object references degrade to "" (hidden link).
		if IsMinioObjectURL(fileURL) || IsBareObjectKey(fileURL) {
			return "", nil
		}
		return fileURL, nil
	}
	if !IsMinioObjectURL(fileURL) && !IsBareObjectKey(fileURL) {
		signed, matched, err := s.Minio.PresignEndpointURL(ctx, fileURL, citationPresignTTL)
		if !matched {
			return fileURL, nil
		}
		if err != nil {
			return "", nil
		}
		return signed, expiryFromNow(citationPresignTTL)
	}
	ref := fileURL
	if IsBareObjectKey(fileURL) {
		ref = BuildMinioObjectURL(s.Minio.Bucket, fileURL)
	}
	resolved, err := s.Minio.ResolveObjectURL(ctx, ref, citationPresignTTL)
	if err != nil {
		return "", nil
	}
	return resolved, expiryFromNow(citationPresignTTL)
}

// expiryFromNow stamps a presign lease's end time (UTC).
func expiryFromNow(ttl time.Duration) *time.Time {
	expiry := time.Now().Add(ttl).UTC()
	return &expiry
}
