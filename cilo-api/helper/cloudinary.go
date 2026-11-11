package helper

import (
	"context"
	"fmt"
	"io"

	"github.com/cloudinary/cloudinary-go/v2"
	"github.com/cloudinary/cloudinary-go/v2/api/uploader"
)

const documentFolder = "cilo/documents"
const chatImageFolder = "cilo/chat-images"

// CloudinaryClient wraps the Cloudinary SDK for document assets.
type CloudinaryClient struct {
	SDK *cloudinary.Cloudinary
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

	return &CloudinaryClient{SDK: sdk}, nil
}

// UploadDocument uploads a file to the cilo/documents folder.
// Cloudinary rejections are surfaced as errors via result.Error (SDK convention).
func (c *CloudinaryClient) UploadDocument(ctx context.Context, fileName string, reader io.Reader) (*uploader.UploadResult, error) {
	if c == nil || c.SDK == nil {
		return nil, fmt.Errorf("cloudinary is not configured")
	}

	result, err := c.SDK.Upload.Upload(ctx, reader, uploader.UploadParams{
		Folder:       documentFolder,
		ResourceType: "auto",
		DisplayName:  fileName,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to upload to cloudinary: %w", err)
	}
	if result.Error.Message != "" {
		return nil, fmt.Errorf("cloudinary upload rejected: %s", result.Error.Message)
	}

	return result, nil
}

// UploadImage uploads a chat image (DROID.md chat upload image) to the
// cilo/chat-images folder and returns its secure URL.
func (c *CloudinaryClient) UploadImage(ctx context.Context, fileName string, reader io.Reader) (*uploader.UploadResult, error) {
	if c == nil || c.SDK == nil {
		return nil, fmt.Errorf("cloudinary is not configured")
	}

	result, err := c.SDK.Upload.Upload(ctx, reader, uploader.UploadParams{
		Folder:       chatImageFolder,
		ResourceType: "image",
		DisplayName:  fileName,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to upload to cloudinary: %w", err)
	}
	if result.Error.Message != "" {
		return nil, fmt.Errorf("cloudinary upload rejected: %s", result.Error.Message)
	}

	return result, nil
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
