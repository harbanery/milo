package helper

import "strings"

// documentTypeByMime maps the MIME types this app ingests (see
// app/ingest mimeToKind — the same whitelist) to the short display kind
// DROID.md asks citations to carry ("tipe dokumennya tolong tampilkan di
// response baik pdf, pptx atau txt").
var documentTypeByMime = map[string]string{
	"application/pdf": "pdf",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": "pptx",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   "docx",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         "xlsx",
	"application/vnd.ms-excel": "xls",
	"application/msword":       "doc",
	"text/plain":               "txt",
}

// documentTypeExtensions keeps the file-name fallback in sync with the
// mime table above (documents uploaded before a mime was recorded).
var documentTypeExtensions = map[string]bool{
	"pdf": true, "pptx": true, "docx": true, "xlsx": true,
	"xls": true, "doc": true, "txt": true,
}

// DocumentTypeLabel resolves the citation document type ("pdf", "pptx",
// "txt", ...) from the stored mime type, falling back to the file name
// extension. Empty when neither carries a known type — the client then
// hides the type badge instead of guessing.
func DocumentTypeLabel(mime string, fileName string) string {
	if kind, known := documentTypeByMime[strings.ToLower(strings.TrimSpace(mime))]; known {
		return kind
	}
	name := strings.ToLower(strings.TrimSpace(fileName))
	if dot := strings.LastIndex(name, "."); dot >= 0 && dot < len(name)-1 {
		if ext := name[dot+1:]; documentTypeExtensions[ext] {
			return ext
		}
	}
	return ""
}
