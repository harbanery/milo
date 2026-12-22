package helper

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"testing"
)

func md5HexOf(t *testing.T, data []byte) string {
	t.Helper()
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

func TestNormalizeSinglePartETag(t *testing.T) {
	digest := md5HexOf(t, []byte("payload"))

	cases := []struct {
		name string
		raw  string
		want string
		ok   bool
	}{
		{"quoted lowercase", `"` + digest + `"`, digest, true},
		{"quoted uppercase", `"` + bytesUpper(digest) + `"`, digest, true},
		{"whitespace padded", "  " + digest + "  ", digest, true},
		{"multi part upload", `"` + digest + `-3"`, "", false},
		{"not an etag", `"not-an-etag"`, "", false},
		{"empty", "", "", false},
		{"non hex digit", `"` + "0cbc6611f5540bd0809a388dc95a615z" + `"`, "", false},
		{"too short", `"0cbc6611"`, "", false},
	}
	for _, tc := range cases {
		got, ok := normalizeSinglePartETag(tc.raw)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%s: normalizeSinglePartETag(%q) = (%q, %v), want (%q, %v)", tc.name, tc.raw, got, ok, tc.want, tc.ok)
		}
	}
}

func bytesUpper(s string) string {
	b := []byte(s)
	for i := range b {
		if b[i] >= 'a' && b[i] <= 'f' {
			b[i] -= 'a' - 'A'
		}
	}
	return string(b)
}

func TestMd5Hex(t *testing.T) {
	if got := md5Hex([]byte("payload")); got != md5HexOf(t, []byte("payload")) {
		t.Fatalf("md5Hex mismatch: %q", got)
	}
}

// The plain proxy rewrite (every http:// became https://) must be reverted
// wholesale and verified against the ETag.
func TestRestoreProxyRewrittenObjectWithETag(t *testing.T) {
	original := []byte(`<doc xmlns="http://www.w3.org/2000/svg"><link href="http://internal.example/report.pdf"/></doc>`)
	etag := md5Hex(original)
	rewritten := bytes.ReplaceAll(original, []byte("http://"), []byte("https://"))

	restored, ok := restoreProxyRewrittenObjectWithETag(rewritten, etag)
	if !ok || !bytes.Equal(restored, original) {
		t.Fatalf("full rewrite must be restored and etag-verified, ok=%v", ok)
	}

	// No https:// at all: nothing to restore, bytes returned untouched.
	plain := []byte("tidak ada url apa pun di sini")
	if got, ok := restoreProxyRewrittenObjectWithETag(plain, md5Hex([]byte("lain"))); ok || !bytes.Equal(got, plain) {
		t.Fatalf("bytes without https:// must be returned untouched, ok=%v", ok)
	}

	// Genuine https:// content with a foreign etag: no strategy matches, the
	// downloaded bytes are kept as-is.
	genuine := []byte("lihat https://example.com/genuine untuk detail")
	if got, ok := restoreProxyRewrittenObjectWithETag(genuine, md5Hex([]byte("bukan objek ini"))); ok || !bytes.Equal(got, genuine) {
		t.Fatalf("unmatched etag must return the original bytes, ok=%v", ok)
	}
}

// When the document ALSO carries a genuine https:// link, the wholesale
// revert fails the ETag; only the namespace-scoped revert (known
// http-scheme schemas) matches the stored object.
func TestRestoreProxyRewrittenObjectNamespaceScoped(t *testing.T) {
	original := []byte(`xmlns="http://www.w3.org/2000/svg" asli="https://cdn.example.com/berkas.pdf"`)
	etag := md5Hex(original)
	rewritten := bytes.ReplaceAll(original, []byte("http://"), []byte("https://"))

	restored, ok := restoreProxyRewrittenObjectWithETag(rewritten, etag)
	if !ok || !bytes.Equal(restored, original) {
		t.Fatalf("namespace-scoped revert must match the etag, ok=%v", ok)
	}
}

func TestRestoreProxyRewrittenObject(t *testing.T) {
	original := []byte(`xmlns="http://purl.org/dc/elements/1.1/"`)
	etag := md5Hex(original)
	rewritten := bytes.ReplaceAll(original, []byte("http://"), []byte("https://"))

	// The wrapper normalizes the raw quoted ETag header itself.
	if got, ok := restoreProxyRewrittenObject(rewritten, `"`+etag+`"`); !ok || !bytes.Equal(got, original) {
		t.Fatalf("wrapped etag must be normalized and the rewrite restored, ok=%v", ok)
	}

	// Bytes already matching the etag: nothing to restore (ok=false, bytes
	// unchanged).
	if got, ok := restoreProxyRewrittenObject(original, etag); ok || !bytes.Equal(got, original) {
		t.Fatalf("matching etag must be a no-op, ok=%v", ok)
	}

	// Multi-part etags cannot be verified, so no restore is attempted
	// (ok=false, bytes unchanged).
	if got, ok := restoreProxyRewrittenObject(rewritten, etag+"-3"); ok || !bytes.Equal(got, rewritten) {
		t.Fatalf("multi-part etag must be ignored, ok=%v", ok)
	}
}

func TestDownloadFileRestoresProxyRewrittenObject(t *testing.T) {
	original := []byte(`<?xml version="1.0"?><doc href="http://internal.example/laporan.pdf"/>`)
	etag := md5Hex(original)
	rewritten := bytes.ReplaceAll(original, []byte("http://"), []byte("https://"))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"`+etag+`"`)
		w.Write(rewritten)
	}))
	defer server.Close()

	data, err := DownloadFile(context.Background(), server.URL, MaxDownloadBytes)
	if err != nil {
		t.Fatalf("download must succeed, got %v", err)
	}
	if !bytes.Equal(data, original) {
		t.Fatalf("proxy-rewritten body must be restored to the etag-verified original, got %q", data)
	}
}

func TestDownloadFileETagMismatchUnrepairable(t *testing.T) {
	// A rewritten body whose etag matches neither the stored original nor
	// any revert candidate: the downloaded bytes are returned as-is (the
	// mismatch is only logged as a warning).
	body := []byte("isi dengan https://mystery.example/url")
	etag := md5Hex([]byte("objek yang lain sama sekali"))

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"`+etag+`"`)
		w.Write(body)
	}))
	defer server.Close()

	data, err := DownloadFile(context.Background(), server.URL, MaxDownloadBytes)
	if err != nil {
		t.Fatalf("download must succeed, got %v", err)
	}
	if !bytes.Equal(data, body) {
		t.Fatalf("unrepairable mismatch must return the downloaded bytes unchanged, got %q", data)
	}
}

func TestDownloadFileMultiPartETagIgnored(t *testing.T) {
	// A multi-part etag cannot be verified, so even a real rewrite is left
	// untouched — restoring without verification would corrupt the object.
	rewritten := []byte(`href="https://internal.example/laporan.pdf"`)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"deadbeefdeadbeefdeadbeefdeadbeef-7"`)
		w.Write(rewritten)
	}))
	defer server.Close()

	data, err := DownloadFile(context.Background(), server.URL, MaxDownloadBytes)
	if err != nil {
		t.Fatalf("download must succeed, got %v", err)
	}
	if !bytes.Equal(data, rewritten) {
		t.Fatalf("multi-part etag must be ignored and bytes kept, got %q", data)
	}
}
