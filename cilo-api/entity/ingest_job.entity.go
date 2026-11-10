package entity

import (
	"time"

	"github.com/google/uuid"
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
type IngestJob struct {
	ID           uuid.UUID  `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	DocumentID   uuid.UUID  `gorm:"column:document_id;type:uuid;not null;index" json:"document_id"`
	Document     *Document  `gorm:"foreignKey:DocumentID;constraint:OnDelete:CASCADE" json:"-"`
	Status       string     `gorm:"column:status;type:varchar(20);default:ANTRE" json:"status"`
	Attempt      int16      `gorm:"column:attempt;type:smallint;default:0" json:"attempt"`
	ErrorMessage string     `gorm:"column:error_message;type:text" json:"error_message"`
	StartedAt    *time.Time `gorm:"column:started_at;type:timestamptz" json:"started_at"`
	FinishedAt   *time.Time `gorm:"column:finished_at;type:timestamptz" json:"finished_at"`
	CreatedAt    time.Time  `gorm:"column:created_at;type:timestamptz" json:"created_at"`
}

func (IngestJob) TableName() string { return "cilo.ingest_jobs" }

func (j *IngestJob) BeforeCreate(tx *gorm.DB) error {
	if j.ID == uuid.Nil {
		j.ID = uuid.New()
	}
	return nil
}
