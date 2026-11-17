package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Feedback stores one user rating of a bot answer (DROID.md fix-list:
// rating puas / tidak puas as a BOOLEAN — true = puas, false = tidak puas,
// never a string enum). One row per bot message (unique message_id, upsert
// on change); the aggregated puas/tidak-puas counts surface on the admin
// dashboard as kepuasan/ketidakpuasan.
type Feedback struct {
	ID uuid.UUID `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	// MessageID references the rated BOT message; deleting the conversation
	// cascades to its messages and feedback.
	MessageID uuid.UUID `gorm:"column:message_id;type:uuid;not null;uniqueIndex" json:"message_id"`
	Message   *Message  `gorm:"foreignKey:MessageID;constraint:OnDelete:CASCADE" json:"-"`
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
}

func (Feedback) TableName() string { return "cilo.feedbacks" }

func (f *Feedback) BeforeCreate(tx *gorm.DB) error {
	if f.ID == uuid.Nil {
		f.ID = uuid.New()
	}
	return nil
}
