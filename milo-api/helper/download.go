package helper

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"
)

// MaxDownloadBytes caps document downloads at 100 MB (SPEC section 5).
const MaxDownloadBytes int64 = 100 << 20

// downloadClient follows redirects by default (net/http semantics).
var downloadClient = &http.Client{Timeout: 5 * time.Minute}

// StatusError marks a download refused by the server with a non-200 status,
// so callers can branch on the code (e.g. retry a Cloudinary 401 with a
// signed delivery URL).
type StatusError struct {
	URL    string
	Code   int
	Status string
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("download %s: unexpected status %s", e.URL, e.Status)
}

// DownloadFile fetches rawURL with GET (following redirects, e.g. Cloudinary
// signed redirects) and returns the raw body, refusing responses larger than
// maxBytes.
func DownloadFile(ctx context.Context, rawURL string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("build request for %s: %w", rawURL, err)
	}
	req.Header.Set("User-Agent", "milo-api/1.0")

	resp, err := downloadClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", rawURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, &StatusError{URL: rawURL, Code: resp.StatusCode, Status: resp.Status}
	}
	if resp.ContentLength > maxBytes {
		return nil, fmt.Errorf("download %s: content length %d exceeds limit %d", rawURL, resp.ContentLength, maxBytes)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("download %s: read body: %w", rawURL, err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("download %s: response exceeds %d bytes limit", rawURL, maxBytes)
	}

	// A reverse proxy can rewrite bodies (http:// → https://); when the
	// server's single-part MD5 ETag does not match the downloaded bytes, the
	// rewrite is restored and cryptographically verified against that ETag
	// (helper/etag.go). Unrepairable mismatches only warn: the bytes are
	// returned as-is and the parser/report decides what to do with them.
	if etag, ok := normalizeSinglePartETag(resp.Header.Get("ETag")); ok && md5Hex(data) != etag {
		if restored, repaired := restoreProxyRewrittenObjectWithETag(data, etag); repaired {
			log.Printf("[download] restored proxy-rewritten object %s (%d -> %d bytes, etag verified)", rawURL, len(data), len(restored))
			return restored, nil
		}
		log.Printf("[download] warning: object %s etag mismatch (%d bytes, etag=%s) and proxy rewrite recovery did not match", rawURL, len(data), etag)
	}
	return data, nil
}
