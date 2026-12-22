package entity

import (
	"time"

	"gorm.io/gorm"
)

// Feedback stores one user rating of a bot answer (DROID.md fix-list:
// rating puas / tidak puas as a BOOLEAN — true = puas, false = tidak puas,
// never a string enum). One row per bot message (unique message_id, upsert
// on change); the aggregated puas/tidak-puas counts surface on the admin
// dashboard as kepuasan/ketidakpuasan.
// DROID.md fix-list (db campion): id is BIGINT auto-increment, not uuid.
type Feedback struct {
	ID int64 `gorm:"column:id;type:bigint;primaryKey;autoIncrement" json:"id"`
	// MessageID references the rated BOT message as a PLAIN column without
	// a foreign key (DROID.md fix-list: "walaupun chat/message sudah
	// dihapus namun data [feedback] tidak ikut terhapus"). Conversations
	// are now soft-deleted (DROID.md fix-list: deleted_at everywhere), so
	// the messages cascade never even runs; either way feedback rows
	// survive so the kepuasan aggregate on the admin dashboard keeps every
	// rating ever given. The value stays as the historical message id (no
	// join is ever run against messages).
	MessageID int64 `gorm:"column:message_id;type:bigint;not null;uniqueIndex" json:"message_id"`
	// NIK identifies the rating employee (DROID.md fix-list: users is
	// ADMIN-only, employee identity is bypassed from the decoded JWT —
	// feedbacks.user_id was REPLACED by nik).
	NIK string `gorm:"column:nik;type:varchar(64);not null" json:"nik"`
	// Rating: true = puas, false = tidak puas (DROID.md fix-list: boolean).
	Rating bool `gorm:"column:rating;type:boolean;not null" json:"rating"`
	// Note is an optional free-text reason (shown only in admin detail views).
	Note      string    `gorm:"column:note;type:text" json:"note"`
	CreatedAt time.Time `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt time.Time `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
	// DeletedAt is the soft-delete marker (DROID.md fix-list: deleted_at on
	// every table — no hard deletes). Feedback has no delete path.
	DeletedAt gorm.DeletedAt `gorm:"column:deleted_at;type:timestamptz;index" json:"deleted_at,omitempty"`
}

func (Feedback) TableName() string { return "milo.feedbacks" }
