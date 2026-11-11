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

// CompanyRegulationKnowledgePDF is the bundled seed knowledge document
// (DROID.md seed kategori "Peraturan Perusahaan"): a two-page A4 digest of
// Undang-Undang Nomor 27 Tahun 2026 tentang Pelindungan Ketenagakerjaan
// focused on PKWT, cuti, lembur, and pesangon, written as vector text.
//
//go:embed "knowledge/Peraturan Perusahaan.pdf"
var CompanyRegulationKnowledgePDF []byte

// CompanyRegulationKnowledgeFileName is the original file name recorded on
// the documents row seeded from CompanyRegulationKnowledgePDF.
const CompanyRegulationKnowledgeFileName = "Peraturan Perusahaan.pdf"

// CTODKnowledgePDF is the bundled seed knowledge document (DROID.md seed
// kategori "CTOD"): a one-page A4 guide on Commuter Train Operation Data,
// the KAI Commuter operations-data system (pengertian, data yang dikelola,
// manfaat, akses), written as vector text.
//
//go:embed "knowledge/Panduan CTOD.pdf"
var CTODKnowledgePDF []byte

// CTODKnowledgeFileName is the original file name recorded on the documents
// row seeded from CTODKnowledgePDF.
const CTODKnowledgeFileName = "Panduan CTOD.pdf"
