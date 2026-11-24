package helper

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// MinioScheme prefixes the durable object references stored by the MinIO
// provider (DROID.md fix-list minio): "minio://<bucket>/<object-key>". Rows
// tagged with the scheme are resolved to fresh presigned download URLs on
// demand, so a reference in the database never expires.
const MinioScheme = "minio://"

// MinIO object folders (DROID.md fix-list minio): documents live under
// "chatbot/documents" and chat images under "chatbot/chat-images" — the
// Cloudinary provider keeps its legacy "cilo/*" layout.
const minioDocumentFolder = "chatbot/documents"
const minioChatImageFolder = "chatbot/chat-images"

// MinioClient wraps the MinIO SDK — the S3-compatible storage fallback used
// when CLOUDINARY_URL is not configured (DROID.md fix-list: cloudinary first,
// minio as the alternative).
type MinioClient struct {
	SDK    *minio.Client
	Bucket string
}

// defaultMinioRegion pins the signing region when none is configured: with
// an unknown region the SDK HEADs the bucket first (a network round trip
// that breaks presigning when the endpoint is slow/unreachable or blocks
// HEAD). Self-hosted MinIO always signs with "us-east-1".
const defaultMinioRegion = "us-east-1"

// NewMinioClient builds a client from the MINIO_* environment values. No
// network call happens here (same contract as NewCloudinaryClient): a bad
// endpoint only surfaces on the first object operation. An empty region
// falls back to defaultMinioRegion.
func NewMinioClient(endpoint string, accessKey string, secretKey string, bucket string, useSSL bool, region string) (*MinioClient, error) {
	endpoint = strings.TrimSpace(endpoint)
	accessKey = strings.TrimSpace(accessKey)
	secretKey = strings.TrimSpace(secretKey)
	bucket = strings.TrimSpace(bucket)
	region = strings.TrimSpace(region)
	if endpoint == "" || accessKey == "" || secretKey == "" || bucket == "" {
		return nil, fmt.Errorf("MINIO_ENDPOINT/MINIO_ACCESS_KEY/MINIO_SECRET_KEY/MINIO_BUCKET is not configured")
	}
	if region == "" {
		region = defaultMinioRegion
	}

	sdk, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(accessKey, secretKey, ""),
		Secure: useSSL,
		Region: region,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create minio client for %s: %w", endpoint, err)
	}
	return &MinioClient{SDK: sdk, Bucket: bucket}, nil
}

// unsafeObjectNameChars is collapsed to "-" so an uploaded file name can
// never escape its folder prefix inside the object key.
var unsafeObjectNameChars = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

// objectKeyFor builds "<folder>/<random-hex>-<sanitized-name>" — the random
// prefix avoids collisions between re-uploads of the same file name.
func objectKeyFor(folder string, fileName string) string {
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		// crypto/rand never fails on supported platforms; fall back to a
		// timestamp so the key stays unique anyway.
		return fmt.Sprintf("%s/%d-%s", folder, time.Now().UnixNano(), sanitizeObjectName(fileName))
	}
	return fmt.Sprintf("%s/%s-%s", folder, hex.EncodeToString(random), sanitizeObjectName(fileName))
}

func sanitizeObjectName(fileName string) string {
	name := unsafeObjectNameChars.ReplaceAllString(strings.TrimSpace(fileName), "-")
	if name == "" {
		name = "file"
	}
	return path.Clean("/" + name)[1:]
}

// UploadImage stores a chat image under chatbot/chat-images and returns the
// durable object reference (minio://bucket/key). Display URLs are presigned
// per read via ResolveObjectURL — nothing long-lived is persisted.
func (m *MinioClient) UploadImage(ctx context.Context, fileName string, contentType string, reader io.Reader, size int64) (string, error) {
	if m == nil || m.SDK == nil {
		return "", fmt.Errorf("minio is not configured")
	}
	objectKey := objectKeyFor(minioChatImageFolder, fileName)
	if _, err := m.SDK.PutObject(ctx, m.Bucket, objectKey, reader, size, minio.PutObjectOptions{
		ContentType: contentType,
	}); err != nil {
		return "", fmt.Errorf("failed to upload to minio %s/%s: %w", m.Bucket, objectKey, err)
	}
	return BuildMinioObjectURL(m.Bucket, objectKey), nil
}

// ResolveObjectURL converts a stored minio:// reference into a presigned GET
// URL. Signing is local (no network round trip); expires must stay within
// the S3 presign maximum of 7 days.
func (m *MinioClient) ResolveObjectURL(ctx context.Context, objectURL string, expires time.Duration) (string, error) {
	if m == nil || m.SDK == nil {
		return "", fmt.Errorf("minio is not configured")
	}
	bucket, objectKey, ok := ParseMinioObjectURL(objectURL)
	if !ok {
		return "", fmt.Errorf("not a minio object url: %s", objectURL)
	}
	if bucket == "" {
		bucket = m.Bucket
	}
	signed, err := m.SDK.PresignedGetObject(ctx, bucket, objectKey, expires, nil)
	if err != nil {
		return "", fmt.Errorf("failed to presign minio object %s/%s: %w", bucket, objectKey, err)
	}
	return signed.String(), nil
}

// RemoveObject deletes a stored object by its minio:// reference (or bare
// object key). Removing a missing object is not an error in S3 semantics —
// deletion stays idempotent like CloudinaryClient.DestroyAsset.
func (m *MinioClient) RemoveObject(ctx context.Context, objectURL string) error {
	if m == nil || m.SDK == nil {
		return fmt.Errorf("minio is not configured")
	}
	bucket, objectKey, ok := ParseMinioObjectURL(objectURL)
	if !ok {
		bucket, objectKey = m.Bucket, strings.TrimSpace(objectURL)
	}
	if bucket == "" || objectKey == "" {
		return fmt.Errorf("invalid minio object reference: %s", objectURL)
	}
	if err := m.SDK.RemoveObject(ctx, bucket, objectKey, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("failed to remove minio object %s/%s: %w", bucket, objectKey, err)
	}
	return nil
}

// PresignEndpointURL rewrites an UNSIGNED http(s) URL that points at the
// configured MinIO endpoint into a presigned GET URL (DROID.md fix-list
// minio: the admin stores documents.file_url as Storage::url() —
// "http://<endpoint>/<bucket>/<key>" without a token — so a PRIVATE bucket
// denies the link on mobile; see docs/document.php resolveStorageFileUrl).
// Matching is host-based (scheme ignored, host[:port] must equal the
// configured endpoint) and path-style ("/<bucket>/<key>"): URLs on other
// hosts (Cloudinary secure URLs) report matched=false and stay untouched.
// Signing is local — no network round trip — like ResolveObjectURL.
func (m *MinioClient) PresignEndpointURL(ctx context.Context, raw string, expires time.Duration) (signed string, matched bool, err error) {
	if m == nil || m.SDK == nil {
		return "", false, nil
	}
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" {
		return "", false, nil
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", false, nil
	}
	endpoint := m.SDK.EndpointURL()
	if endpoint == nil || !strings.EqualFold(parsed.Host, endpoint.Host) {
		return "", false, nil
	}
	cleanPath := strings.Trim(path.Clean("/"+parsed.Path), "/")
	bucket, objectKey, found := strings.Cut(cleanPath, "/")
	if !found || bucket == "" || objectKey == "" || bucket != m.Bucket {
		return "", false, nil
	}
	signedURL, err := m.SDK.PresignedGetObject(ctx, bucket, objectKey, expires, nil)
	if err != nil {
		return "", true, fmt.Errorf("failed to presign minio endpoint url %s: %w", raw, err)
	}
	return signedURL.String(), true, nil
}

// IsBareObjectKey reports whether a stored file URL is a scheme-less MinIO
// object key ("chatbot/documents/...") — written by MinIO-uploading builds
// that stored the key itself instead of the minio:// reference. The worker
// presigns such rows against the configured bucket instead of handing them
// to http.Get (DROID.md fix-list: worker download error
// `unsupported protocol scheme ""`).
func IsBareObjectKey(raw string) bool {
	raw = strings.TrimSpace(raw)
	return raw != "" && !strings.Contains(raw, "://") && strings.Contains(raw, "/")
}

// ParseMinioObjectURL splits "minio://<bucket>/<object-key>" into its parts.
// The object key may itself contain slashes (chatbot/chat-images/...).
func ParseMinioObjectURL(raw string) (bucket string, objectKey string, ok bool) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, MinioScheme) {
		return "", "", false
	}
	rest := strings.TrimPrefix(raw, MinioScheme)
	bucket, objectKey, found := strings.Cut(rest, "/")
	bucket = strings.TrimSpace(bucket)
	objectKey = strings.TrimSpace(objectKey)
	if !found || bucket == "" || objectKey == "" {
		return "", "", false
	}
	return bucket, objectKey, true
}

// BuildMinioObjectURL assembles the durable minio:// reference of an object.
func BuildMinioObjectURL(bucket string, objectKey string) string {
	return MinioScheme + bucket + "/" + objectKey
}

// IsMinioObjectURL reports whether a stored URL references a MinIO object
// (used to branch row-level: old rows keep their Cloudinary semantics).
func IsMinioObjectURL(raw string) bool {
	_, _, ok := ParseMinioObjectURL(raw)
	return ok
}
