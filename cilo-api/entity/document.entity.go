package entity

import (
	"time"

	"gorm.io/gorm"
)

// Document status values (DROID.md documents.status enum).
const (
	DocumentPending    = "PERLU_DIPROSES"
	DocumentProcessing = "DIPROSES"
	DocumentActive     = "AKTIF"
	DocumentInactive   = "NONAKTIF"
	DocumentFailed     = "GAGAL"
)

// Document mirrors DROID.md table documents: metadata of the reference file
// stored in Cloudinary (S3 replacement). s3_key holds the Cloudinary public_id;
// file_url is the approved extra column holding the downloadable secure URL.
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type Document struct {
	ID             int64     `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	Title          string    `gorm:"column:title;type:varchar(255);not null" json:"title"`
	CategoryID     *int64    `gorm:"column:category_id;type:bigint;index" json:"category_id"`
	Category       *Category `gorm:"foreignKey:CategoryID;constraint:OnDelete:RESTRICT" json:"category,omitempty"`
	Version        string    `gorm:"column:version;type:varchar(50);default:v1.0" json:"version"`
	Description    string    `gorm:"column:description;type:text" json:"description"`
	FileName       string    `gorm:"column:file_name;type:varchar(255)" json:"file_name"`
	S3Key          string    `gorm:"column:s3_key;type:varchar(512)" json:"s3_key"`
	FileURL        string    `gorm:"column:file_url;type:text" json:"file_url"`
	MimeType       string    `gorm:"column:mime_type;type:varchar(255)" json:"mime_type"`
	SizeBytes      int64     `gorm:"column:size_bytes;type:bigint" json:"size_bytes"`
	ChecksumSHA256 string    `gorm:"column:checksum_sha256;type:char(64)" json:"checksum_sha256"`
	// Status: PERLU_DIPROSES | DIPROSES | AKTIF | NONAKTIF | GAGAL.
	Status     string         `gorm:"column:status;type:varchar(20);default:PERLU_DIPROSES;index" json:"status"`
	UploadedBy *int64         `gorm:"column:uploaded_by;type:bigint" json:"uploaded_by"`
	CreatedAt  time.Time      `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt  time.Time      `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
	DeletedAt  gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (Document) TableName() string { return "cilo.documents" }

func (d *Document) BeforeCreate(tx *gorm.DB) error {
	if d.Version == "" {
		d.Version = "v1.0"
	}
	return nil
}
