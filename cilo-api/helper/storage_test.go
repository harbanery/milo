package helper

import (
	"context"
	"strings"
	"testing"
	"time"
)

// DROID.md fix-list (minio): "jika ada cloudinary url maka pakai cloudinary,
// jika ada minio data maka menggunakan minio" — provider selection and the
// broken-config/no-config errors.
func TestNewStorageProviderSelection(t *testing.T) {
	cloudinaryURL := "cloudinary://key:secret@cloud"

	t.Run("cloudinary wins when both providers are configured", func(t *testing.T) {
		storage, err := NewStorage(cloudinaryURL, "host:9000", "access", "secret", "bucket", false, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if storage.Provider() != "cloudinary" {
			t.Fatalf("cloudinary must take precedence, got %q", storage.Provider())
		}
	})

	t.Run("minio is the fallback provider", func(t *testing.T) {
		storage, err := NewStorage("", "host:9000", "access", "secret", "bucket", false, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if storage.Provider() != "minio" {
			t.Fatalf("expected minio provider, got %q", storage.Provider())
		}
	})

	t.Run("cloudinary only", func(t *testing.T) {
		storage, err := NewStorage(cloudinaryURL, "", "", "", "", false, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if storage.Provider() != "cloudinary" || storage.Minio != nil {
			t.Fatalf("expected cloudinary-only storage, got %q", storage.Provider())
		}
	})

	t.Run("no provider configured fails", func(t *testing.T) {
		if _, err := NewStorage("", "", "", "", "", false, ""); err == nil {
			t.Fatal("empty storage config must be an error")
		}
	})

	t.Run("broken cloudinary url fails at boot", func(t *testing.T) {
		// Syntactically invalid URL ("invalid port :secret after host") —
		// the SDK accepts almost anything else, including scheme-less
		// strings, so only true parse errors surface here.
		if _, err := NewStorage("cloudinary://key:secret", "", "", "", "", false, ""); err == nil {
			t.Fatal("a set-but-invalid CLOUDINARY_URL must surface at boot, not per upload")
		}
	})

	t.Run("partial minio config fails at boot", func(t *testing.T) {
		if _, err := NewStorage("", "host:9000", "access", "", "bucket", false, ""); err == nil {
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

// DROID.md fix-list (worker minio download "unsupported protocol scheme"):
// rows whose file_url is a BARE object key ("chatbot/documents/...", stored
// by builds that saved the key instead of the minio:// reference) must be
// presigned against the configured bucket — never passed to http.Get.
func TestStoragePresignsBareObjectKeyRows(t *testing.T) {
	ctx := context.Background()

	t.Run("bare key without a minio client is an explicit error", func(t *testing.T) {
		if _, err := (&Storage{}).ResolveDocumentURL(ctx, "chatbot/documents/uuid/MAKLUMAT.pdf"); err == nil {
			t.Fatal("bare object key without the minio provider must fail loudly, not passthrough")
		}
	})

	t.Run("bare key presigns against the configured bucket", func(t *testing.T) {
		client, err := NewMinioClient("s3-dev.kci.id:9000", "access", "secret", "campion", false, "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		storage := &Storage{Minio: client}
		resolved, err := storage.ResolveDocumentURL(ctx, "chatbot/documents/uuid/MAKLUMAT.pdf")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// Presigning is local (no network): the result is a signed GET URL
		// on the configured endpoint, bucket and object key.
		if !strings.HasPrefix(resolved, "http://s3-dev.kci.id:9000/campion/chatbot/documents/uuid/MAKLUMAT.pdf") {
			t.Fatalf("bare key must presign against the configured bucket, got %q", resolved)
		}
		if !strings.Contains(resolved, "X-Amz-Signature") {
			t.Fatalf("presigned url must carry a signature, got %q", resolved)
		}
	})

	t.Run("plain file names are not bare object keys", func(t *testing.T) {
		if IsBareObjectKey("MAKLUMAT.pdf") || IsBareObjectKey("") || IsBareObjectKey("https://x/y.pdf") {
			t.Fatal("bare key detection must require a slash and no scheme")
		}
		if !IsBareObjectKey("chatbot/documents/a.pdf") {
			t.Fatal("chatbot/documents/a.pdf must be detected as a bare object key")
		}
	})
}

// DROID.md fix-list (minio bucket private): the admin stores
// documents.file_url as an UNSIGNED Storage::url()
// ("http://<endpoint>/<bucket>/<key>", docs/document.php
// resolveStorageFileUrl) — such URLs must presign instead of denying the
// mobile "Buka dokumen" link, while URLs on other hosts (Cloudinary) pass
// through untouched.
func TestStoragePresignsEndpointURLs(t *testing.T) {
	ctx := context.Background()
	client, err := NewMinioClient("s3-dev.kci.id:9000", "access", "secret", "campion", false, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	storage := &Storage{Minio: client}
	unsigned := "http://s3-dev.kci.id:9000/campion/chatbot/documents/uuid/MAKLUMAT.pdf"

	t.Run("worker document url presigns with a signature", func(t *testing.T) {
		resolved, err := storage.ResolveDocumentURL(ctx, unsigned)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !strings.HasPrefix(resolved, "http://s3-dev.kci.id:9000/campion/chatbot/documents/uuid/MAKLUMAT.pdf") {
			t.Fatalf("endpoint url must presign on the same object, got %q", resolved)
		}
		if !strings.Contains(resolved, "X-Amz-Signature") {
			t.Fatalf("presigned url must carry a signature, got %q", resolved)
		}
	})

	t.Run("citation url presigns with a signature", func(t *testing.T) {
		resolved := storage.ResolveCitationURL(ctx, unsigned)
		if !strings.HasPrefix(resolved, "http://s3-dev.kci.id:9000/campion/chatbot/documents/uuid/MAKLUMAT.pdf") {
			t.Fatalf("citation url must presign on the same object, got %q", resolved)
		}
		if !strings.Contains(resolved, "X-Amz-Signature") {
			t.Fatalf("presigned citation url must carry a signature, got %q", resolved)
		}
	})

	t.Run("citation url presigns minio references and bare keys", func(t *testing.T) {
		resolved := storage.ResolveCitationURL(ctx, "minio://campion/chatbot/documents/uuid/MAKLUMAT.pdf")
		if !strings.Contains(resolved, "X-Amz-Signature") {
			t.Fatalf("minio reference citation must presign, got %q", resolved)
		}
		resolved = storage.ResolveCitationURL(ctx, "chatbot/documents/uuid/MAKLUMAT.pdf")
		if !strings.HasPrefix(resolved, "http://s3-dev.kci.id:9000/campion/chatbot/documents/uuid/MAKLUMAT.pdf") ||
			!strings.Contains(resolved, "X-Amz-Signature") {
			t.Fatalf("bare key citation must presign against the configured bucket, got %q", resolved)
		}
	})

	t.Run("other hosts pass through", func(t *testing.T) {
		cloudinary := "https://res.cloudinary.com/demo/raw/upload/v1/cilo/documents/a.pdf"
		if got := storage.ResolveCitationURL(ctx, cloudinary); got != cloudinary {
			t.Fatalf("cloudinary citation url must pass through, got %q", got)
		}
		resolved, err := storage.ResolveDocumentURL(ctx, cloudinary)
		if err != nil || resolved != cloudinary {
			t.Fatalf("cloudinary document url must pass through, got %q err=%v", resolved, err)
		}
	})

	t.Run("different host, bucket, or scheme never matches", func(t *testing.T) {
		for _, raw := range []string{
			"http://elsewhere.example.com/campion/chatbot/documents/a.pdf",   // other host
			"http://s3-dev.kci.id:9000/other-bucket/chatbot/documents/a.pdf", // other bucket
			"http://s3-dev.kci.id:9000/",                                     // no object key
			"minio://campion/chatbot/documents/a.pdf",                        // not an http url
		} {
			if _, matched, _ := client.PresignEndpointURL(ctx, raw, time.Minute); matched {
				t.Fatalf("%q must not match the configured endpoint", raw)
			}
		}
	})

	t.Run("citation url without a minio provider degrades safely", func(t *testing.T) {
		bare := &Storage{}
		if got := bare.ResolveCitationURL(ctx, "minio://campion/chatbot/documents/a.pdf"); got != "" {
			t.Fatalf("minio citation without the provider must hide the link, got %q", got)
		}
		if got := bare.ResolveCitationURL(ctx, ""); got != "" {
			t.Fatalf("empty citation url must stay empty, got %q", got)
		}
	})
}
