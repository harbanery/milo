package helper

import (
	"context"
	"strings"
	"testing"
	"time"
)

// DROID.md fix-list (minio): the durable object references stored in the
// database are "minio://<bucket>/<object-key>" — round-trip and edge cases.
func TestParseMinioObjectURL(t *testing.T) {
	cases := []struct {
		raw       string
		bucket    string
		objectKey string
		ok        bool
	}{
		{"minio://campion/chatbot/documents/abc-Panduan.pdf", "campion", "chatbot/documents/abc-Panduan.pdf", true},
		{"minio://milo/chatbot/chat-images/deadbeef-foto.jpg", "milo", "chatbot/chat-images/deadbeef-foto.jpg", true},
		{"minio://campion/plain-key.txt", "campion", "plain-key.txt", true},
		// Not a minio reference: Cloudinary secure URLs pass through.
		{"https://res.cloudinary.com/demo/raw/upload/v1/milo/documents/a.pdf", "", "", false},
		{"", "", "", false},
		// Malformed: no bucket, no key, or scheme only.
		{"minio:///no-bucket/file.pdf", "", "", false},
		{"minio://campion/", "", "", false},
		{"minio://campion", "", "", false},
		{"minio://", "", "", false},
		// Whitespace is trimmed, never part of the reference.
		{"  minio://campion/key.pdf  ", "campion", "key.pdf", true},
	}

	for _, tc := range cases {
		bucket, objectKey, ok := ParseMinioObjectURL(tc.raw)
		if ok != tc.ok || bucket != tc.bucket || objectKey != tc.objectKey {
			t.Fatalf("ParseMinioObjectURL(%q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.raw, bucket, objectKey, ok, tc.bucket, tc.objectKey, tc.ok)
		}
	}
}

func TestBuildMinioObjectURLRoundTrip(t *testing.T) {
	ref := BuildMinioObjectURL("campion", "chatbot/documents/abc-file.pdf")
	if ref != "minio://campion/chatbot/documents/abc-file.pdf" {
		t.Fatalf("unexpected reference %q", ref)
	}
	if !IsMinioObjectURL(ref) {
		t.Fatal("built reference must parse back as a minio object url")
	}
}

func TestNewMinioClientRequiresFullConfig(t *testing.T) {
	if _, err := NewMinioClient("", "access", "secret", "bucket", false, ""); err == nil {
		t.Fatal("missing endpoint must be rejected")
	}
	if _, err := NewMinioClient("host:9000", "", "secret", "bucket", false, ""); err == nil {
		t.Fatal("missing access key must be rejected")
	}
	if _, err := NewMinioClient("host:9000", "access", "", "bucket", false, ""); err == nil {
		t.Fatal("missing secret key must be rejected")
	}
	if _, err := NewMinioClient("host:9000", "access", "secret", "", false, ""); err == nil {
		t.Fatal("missing bucket must be rejected")
	}
	if _, err := NewMinioClient("host:9000", "access", "secret", "bucket", false, ""); err != nil {
		t.Fatalf("complete config must build a client, got %v", err)
	}
}

// An empty region falls back to the pinned default so presigning never has
// to HEAD the bucket first — proven by a LOCAL presign on an endpoint that
// does not exist (a network round trip would fail the call).
func TestNewMinioClientDefaultsRegion(t *testing.T) {
	client, err := NewMinioClient("minio-does-not-exist.invalid:9000", "access", "secret", "bucket", false, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := client.ResolveObjectURL(context.Background(), BuildMinioObjectURL("bucket", "chatbot/documents/a.pdf"), time.Minute); err != nil {
		t.Fatalf("presigning must stay local with the default region, got %v", err)
	}
}

func TestObjectKeyForSanitizesFileName(t *testing.T) {
	key := objectKeyFor(minioChatImageFolder, "../..\\eteRNal  açăb pdf..PDF")
	if key == "" {
		t.Fatal("key must not be empty")
	}
	if !strings.HasPrefix(key, minioChatImageFolder+"/") {
		t.Fatalf("key must stay inside %s/, got %q", minioChatImageFolder, key)
	}
	name := key[strings.LastIndex(key, "-")+1:]
	if strings.ContainsAny(name, "/\\ ") {
		t.Fatalf("file name part must be sanitized, got %q", name)
	}
	// Two calls never collide (random prefix).
	if objectKeyFor(minioChatImageFolder, "a.pdf") == objectKeyFor(minioChatImageFolder, "a.pdf") {
		t.Fatal("keys for the same file name must differ")
	}
}

// DROID.md fix-list (minio): MinIO objects live under "chatbot/*" while the
// Cloudinary provider keeps its legacy "milo/*" folders.
func TestMinioFoldersUseChatbotPrefix(t *testing.T) {
	if minioDocumentFolder != "chatbot/documents" {
		t.Fatalf("minio document folder must be chatbot/documents, got %q", minioDocumentFolder)
	}
	if minioChatImageFolder != "chatbot/chat-images" {
		t.Fatalf("minio chat image folder must be chatbot/chat-images, got %q", minioChatImageFolder)
	}
	if documentFolder != "milo/documents" {
		t.Fatalf("cloudinary document folder must stay milo/documents, got %q", documentFolder)
	}
	if chatImageFolder != "milo/chat-images" {
		t.Fatalf("cloudinary chat image folder must stay milo/chat-images, got %q", chatImageFolder)
	}
}
