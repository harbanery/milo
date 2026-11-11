package docs

import _ "embed"

// UU27KnowledgePDF is the bundled seed knowledge document (DROID.md item 8):
// a condensed "poin-poin" digest of UU Nomor 27 Tahun 2026 tentang
// Pelindungan Ketenagakerjaan. The official manuscript (~12.8 MB) exceeds the
// 10 MB ingest limit, so the seed embeds this summary PDF (~52 KB, vector
// text, 4 pages) instead. It is embedded so the boot-time seed can register
// it in the knowledge base through the normal ingest pipeline (Cloudinary
// upload → queue:ingest → chunks + embeddings) without depending on an
// external file being present in the image.
//
//go:embed "knowledge/UU Nomor 27 Tahun 2026 (Poin-Poin).pdf"
var UU27KnowledgePDF []byte

// UU27KnowledgeFileName is the original file name recorded on the documents
// row seeded from UU27KnowledgePDF.
const UU27KnowledgeFileName = "UU Nomor 27 Tahun 2026 (Poin-Poin).pdf"
