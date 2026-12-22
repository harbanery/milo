package helper

import (
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"strings"
)

// ETag-verified restore of proxy-rewritten download bodies (DROID.md:
// "tolong sesuaikan milo-api ... dengan yang terbaru" — ported from
// c-office-chatbot pkg/utils/storage.go).
//
// A reverse proxy in front of the object host (nginx `sub_filter_types *`
// rewriting http:// → https:// inside response bodies) can silently corrupt
// downloaded documents: the bytes that arrive are NOT the bytes that were
// stored. Single-part-upload ETags are the MD5 of the stored object, so when
// the server's ETag does not match the downloaded bytes the mismatch is
// detected here and the rewrite is REVERSED — but the restored bytes are
// only trusted after MD5(restored) == ETag verifies them cryptographically.
// An unverified restore is never returned ("pastikan tidak ada kesalahan":
// a silently corrupted document must not reach the parser).

// knownHTTPNamespaces lists XML/PDF/Office schema prefixes that are
// canonically http:// even inside modern documents; used as a fallback when
// a file contains both proxy-rewritten http:// URLs and genuine https://
// links: reverting ALL https:// → http:// fails the ETag check, so only the
// known-schema namespaces are reverted.
var knownHTTPNamespaces = []string{
	"www.w3.org/",
	"ns.adobe.com/",
	"purl.org/",
	"www.aiim.org/",
	"www.xfa.org/",
	"schemas.openxmlformats.org/",
	"schemas.microsoft.com/",
	"www.iso.org/",
	"www.pdfa.org/",
	"iptc.org/",
	"creativecommons.org/",
}

// normalizeSinglePartETag returns the lowercase unquoted MD5 hex digest from
// a raw ETag header value. Multi-part-upload ETags (md5-N) and anything that
// is not exactly 32 hex digits are rejected — only a single-part ETag can be
// verified against the body, so anything else is ignored.
func normalizeSinglePartETag(raw string) (string, bool) {
	etag := strings.ToLower(strings.Trim(strings.TrimSpace(raw), `"`))
	if len(etag) != 32 {
		return "", false
	}
	for i := 0; i < len(etag); i++ {
		c := etag[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return "", false
		}
	}
	return etag, true
}

// md5Hex returns the lowercase hex MD5 digest of data, the counterpart of
// the storage server's single-part ETag.
func md5Hex(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

// restoreProxyRewrittenObject reverses reverse-proxy body rewriting of
// "http://" -> "https://" (e.g. nginx sub_filter_types *) ONLY when the
// resulting bytes cryptographically match the object's single-part MD5 ETag.
// It normalizes the raw ETag header itself; callers that already hold a
// normalized etag use restoreProxyRewrittenObjectWithETag.
func restoreProxyRewrittenObject(data []byte, rawETag string) ([]byte, bool) {
	etag, ok := normalizeSinglePartETag(rawETag)
	if !ok || md5Hex(data) == etag {
		return data, false
	}
	return restoreProxyRewrittenObjectWithETag(data, etag)
}

// restoreProxyRewrittenObjectWithETag attempts the restore against an
// already-normalized single-part etag. Two strategies are tried: revert
// every https:// → http:// (the plain proxy rewrite), then, if that does not
// match, revert only the known-http schema namespaces (the file kept genuine
// https:// links). A strategy is accepted only when MD5(result) == etag.
func restoreProxyRewrittenObjectWithETag(data []byte, etag string) ([]byte, bool) {
	if !bytes.Contains(data, []byte("https://")) {
		return data, false
	}

	allReverted := bytes.ReplaceAll(data, []byte("https://"), []byte("http://"))
	if md5Hex(allReverted) == etag {
		return allReverted, true
	}

	nsReverted := data
	changed := false
	for _, prefix := range knownHTTPNamespaces {
		from := []byte("https://" + prefix)
		if bytes.Contains(nsReverted, from) {
			nsReverted = bytes.ReplaceAll(nsReverted, from, []byte("http://"+prefix))
			changed = true
		}
	}
	if changed && md5Hex(nsReverted) == etag {
		return nsReverted, true
	}

	return data, false
}
