package docs

import _ "embed"

// TimeManagementKnowledgePDF is the bundled seed knowledge document (DROID.md
// seed kategori "Time Management"): a one-page A4 guide on time management
// (pengertian, prinsip, teknik, penerapan, evaluasi) written as vector text
// (~4 KB). It is embedded so the boot-time seed can register it in the
// knowledge base through the normal ingest pipeline (Cloudinary upload →
// queue:ingest → chunks + embeddings) without depending on an external file
// being present in the image.
//
//go:embed "knowledge/Panduan Time Management.pdf"
var TimeManagementKnowledgePDF []byte

// TimeManagementKnowledgeFileName is the original file name recorded on the
// documents row seeded from TimeManagementKnowledgePDF.
const TimeManagementKnowledgeFileName = "Panduan Time Management.pdf"
