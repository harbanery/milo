package helper

import (
	"context"
	"testing"
)

// DROID.md fix-list (minio): "jika ada cloudinary url maka pakai cloudinary,
// jika ada minio data maka menggunakan minio" — provider selection and the
// broken-config/no-config errors.
func TestNewStorageProviderSelection(t *testing.T) {
	cloudinaryURL := "cloudinary://key:secret@cloud"

	t.Run("cloudinary wins when both providers are configured", func(t *testing.T) {
		storage, err := NewStorage(cloudinaryURL, "host:9000", "access", "secret", "bucket", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if storage.Provider() != "cloudinary" {
			t.Fatalf("cloudinary must take precedence, got %q", storage.Provider())
		}
	})

	t.Run("minio is the fallback provider", func(t *testing.T) {
		storage, err := NewStorage("", "host:9000", "access", "secret", "bucket", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if storage.Provider() != "minio" {
			t.Fatalf("expected minio provider, got %q", storage.Provider())
		}
	})

	t.Run("cloudinary only", func(t *testing.T) {
		storage, err := NewStorage(cloudinaryURL, "", "", "", "", false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if storage.Provider() != "cloudinary" || storage.Minio != nil {
			t.Fatalf("expected cloudinary-only storage, got %q", storage.Provider())
		}
	})

	t.Run("no provider configured fails", func(t *testing.T) {
		if _, err := NewStorage("", "", "", "", "", false); err == nil {
			t.Fatal("empty storage config must be an error")
		}
	})

	t.Run("broken cloudinary url fails at boot", func(t *testing.T) {
		// Syntactically invalid URL ("invalid port :secret after host") —
		// the SDK accepts almost anything else, including scheme-less
		// strings, so only true parse errors surface here.
		if _, err := NewStorage("cloudinary://key:secret", "", "", "", "", false); err == nil {
			t.Fatal("a set-but-invalid CLOUDINARY_URL must surface at boot, not per upload")
		}
	})

	t.Run("partial minio config fails at boot", func(t *testing.T) {
		if _, err := NewStorage("", "host:9000", "access", "", "bucket", false); err == nil {
			t.Fatal("a set-but-incomplete MINIO_* config must surface at boot")
		}
	})
}

// Stored references decide their own resolution (rows outlive provider
// switches): Cloudinary URLs pass through, minio:// references presign, and
// a missing minio provider degrades to an empty image URL instead of a dead
// link.
func TestStorageResolveURLs(t *testing.T) {
	ctx := context.Background()
	cloudinaryURL := "https://res.cloudinary.com/demo/image/upload/cilo/chat-images/a.jpg"

	storage := &Storage{}
	if got := storage.ResolveImageURL(ctx, cloudinaryURL); got != cloudinaryURL {
		t.Fatalf("cloudinary url must pass through, got %q", got)
	}
	if got := storage.ResolveImageURL(ctx, ""); got != "" {
		t.Fatalf("empty reference must stay empty, got %q", got)
	}
	if got := storage.ResolveImageURL(ctx, "minio://campion/chatbot/chat-images/a.jpg"); got != "" {
		t.Fatalf("minio reference without a minio client must hide the image, got %q", got)
	}

	resolved, err := storage.ResolveDocumentURL(ctx, cloudinaryURL)
	if err != nil || resolved != cloudinaryURL {
		t.Fatalf("non-minio document url must pass through, got %q err=%v", resolved, err)
	}
	if _, err := storage.ResolveDocumentURL(ctx, "minio://campion/chatbot/documents/a.pdf"); err == nil {
		t.Fatal("minio document url without a minio client must be an explicit error")
	}
}
