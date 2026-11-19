package entity

import (
	"time"

	"gorm.io/gorm"
)

// Ingest job status values (DROID.md ingest_jobs.status enum).
const (
	IngestQueued    = "ANTRE"
	IngestRunning   = "BERJALAN"
	IngestCompleted = "SELESAI"
	IngestFailed    = "GAGAL"
)

// IngestJob mirrors DROID.md table ingest_jobs: processing history of a
// document ingest/reindex job.
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type IngestJob struct {
	ID           int64      `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	DocumentID   int64      `gorm:"column:document_id;type:bigint;not null;index" json:"document_id"`
	Document     *Document  `gorm:"foreignKey:DocumentID;constraint:OnDelete:CASCADE" json:"-"`
	Status       string     `gorm:"column:status;type:varchar(20);default:ANTRE" json:"status"`
	Attempt      int16      `gorm:"column:attempt;type:smallint;default:0" json:"attempt"`
	ErrorMessage string     `gorm:"column:error_message;type:text" json:"error_message"`
	StartedAt    *time.Time `gorm:"column:started_at;type:timestamptz" json:"started_at"`
	FinishedAt   *time.Time `gorm:"column:finished_at;type:timestamptz" json:"finished_at"`
	CreatedAt    time.Time  `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	// DeletedAt is the soft-delete marker (DROID.md fix-list: deleted_at on
	// every table — no hard deletes). Job history is kept.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (IngestJob) TableName() string { return "cilo.ingest_jobs" }
