package helper

import (
	"context"
	"fmt"
	"io"

	"github.com/cloudinary/cloudinary-go/v2"
	"github.com/cloudinary/cloudinary-go/v2/api"
	"github.com/cloudinary/cloudinary-go/v2/api/uploader"
	"github.com/cloudinary/cloudinary-go/v2/asset"
)

// Cloudinary folder prefixes stay "cilo/*" (DROID.md fix-list minio: only
// MinIO uses the new "chatbot/*" folders; existing Cloudinary assets and
// future Cloudinary uploads keep the cilo/* layout).
const documentFolder = "cilo/documents"
const chatImageFolder = "cilo/chat-images"

// uploadChunkSize (5 MB) keeps every request of a chunked upload small
// enough for the Cloudinary upload endpoint while staying at Cloudinary's
// documented 5 MB minimum chunk size.
const uploadChunkSize int64 = 5 * 1024 * 1024

// uploadTimeout seconds — chunks travel sequentially over one call, so the
// whole transfer (not each chunk) must fit the budget.
const uploadTimeout int64 = 300

// CloudinaryClient wraps the Cloudinary SDK for document assets.
type CloudinaryClient struct {
	SDK *cloudinary.Cloudinary
}

// RejectedError marks a Cloudinary-side rejection: the SDK reports it in
// result.Error.Message with err == nil, so it is rewrapped as a typed error
// for callers that want to surface the provider's reason (e.g. "File size
// too large") instead of a generic failure.
type RejectedError struct {
	Message string
}

func (e *RejectedError) Error() string {
	return e.Message
}

// NewCloudinaryClient builds a client from a CLOUDINARY_URL style URL
// (cloudinary://api_key:api_secret@cloud_name).
func NewCloudinaryClient(cloudinaryURL string) (*CloudinaryClient, error) {
	if cloudinaryURL == "" {
		return nil, fmt.Errorf("CLOUDINARY_URL is not configured")
	}

	sdk, err := cloudinary.NewFromURL(cloudinaryURL)
	if err != nil {
		return nil, fmt.Errorf("failed to parse CLOUDINARY_URL: %w", err)
	}
	// Chunk uploads above 5 MB instead of one single request: a plain
	// io.Reader is never chunked by the SDK (its size is unknown), which is
	// what made larger uploads fail outright.
	sdk.Config.API.ChunkSize = uploadChunkSize
	sdk.Config.API.UploadTimeout = uploadTimeout

	return &CloudinaryClient{SDK: sdk}, nil
}

// sizedSource adapts a reader of known size into an *io.SectionReader so the
// SDK can chunk the transfer above Config.API.ChunkSize (multipart.File,
// *bytes.Reader and *os.File all support random access). A plain io.Reader
// falls through and is streamed in a single request.
func sizedSource(reader io.Reader, size int64) any {
	if ra, ok := reader.(io.ReaderAt); ok && size > 0 {
		return io.NewSectionReader(ra, 0, size)
	}
	return reader
}

// UploadDocument uploads a file to the cilo/documents folder.
// Cloudinary rejections are surfaced as errors via result.Error (SDK
// convention); pass the exact byte size so the SDK can chunk large files.
func (c *CloudinaryClient) UploadDocument(ctx context.Context, fileName string, reader io.Reader, size int64) (*uploader.UploadResult, error) {
	if c == nil || c.SDK == nil {
		return nil, fmt.Errorf("cloudinary is not configured")
	}

	result, err := c.SDK.Upload.Upload(ctx, sizedSource(reader, size), uploader.UploadParams{
		Folder:       documentFolder,
		ResourceType: "auto",
		DisplayName:  fileName,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to upload to cloudinary: %w", err)
	}
	if result.Error.Message != "" {
		return nil, &RejectedError{Message: result.Error.Message}
	}

	return result, nil
}

// UploadImage uploads a chat image (DROID.md chat upload image) to the
// cilo/chat-images folder and returns its secure URL.
func (c *CloudinaryClient) UploadImage(ctx context.Context, fileName string, reader io.Reader, size int64) (*uploader.UploadResult, error) {
	if c == nil || c.SDK == nil {
		return nil, fmt.Errorf("cloudinary is not configured")
	}

	result, err := c.SDK.Upload.Upload(ctx, sizedSource(reader, size), uploader.UploadParams{
		Folder:       chatImageFolder,
		ResourceType: "image",
		DisplayName:  fileName,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to upload to cloudinary: %w", err)
	}
	if result.Error.Message != "" {
		return nil, &RejectedError{Message: result.Error.Message}
	}

	return result, nil
}

// SignedDeliveryURL builds a signed Cloudinary delivery URL for a stored
// asset. Accounts configured to require signed delivery URLs (and
// authenticated assets) reject the plain secure_url with 401 Unauthorized —
// the signature (built from the API secret) makes the URL acceptable again.
// resourceType follows the storage convention ("image" for pdf/images,
// "raw" for other documents); publicID must carry the file extension for
// image assets (Cloudinary keeps it out of their public id); deliveryType
// is "upload" for public assets or "authenticated" for restricted ones.
func (c *CloudinaryClient) SignedDeliveryURL(publicID string, resourceType string, deliveryType string) (string, error) {
	if c == nil || c.SDK == nil {
		return "", fmt.Errorf("cloudinary is not configured")
	}

	var stored *asset.Asset
	var err error
	if resourceType == "raw" {
		stored, err = c.SDK.File(publicID)
	} else {
		stored, err = c.SDK.Image(publicID)
	}
	if err != nil {
		return "", fmt.Errorf("failed to build cloudinary asset %s: %w", publicID, err)
	}

	stored.DeliveryType = api.DeliveryType(deliveryType)
	stored.Config.URL.SignURL = true
	stored.Config.URL.Analytics = false

	return stored.String()
}

// DestroyAsset removes a stored asset by its public id. resourceType must match
// how the asset was stored ("image" for pdf, "raw" for other document types).
// A "not found" result is treated as success so delete stays idempotent.
func (c *CloudinaryClient) DestroyAsset(ctx context.Context, publicID string, resourceType string) error {
	if c == nil || c.SDK == nil {
		return fmt.Errorf("cloudinary is not configured")
	}

	result, err := c.SDK.Upload.Destroy(ctx, uploader.DestroyParams{
		PublicID:     publicID,
		ResourceType: resourceType,
	})
	if err != nil {
		return fmt.Errorf("failed to destroy cloudinary asset %s: %w", publicID, err)
	}
	if result.Error.Message != "" {
		return fmt.Errorf("cloudinary destroy rejected for %s: %s", publicID, result.Error.Message)
	}

	return nil
}
