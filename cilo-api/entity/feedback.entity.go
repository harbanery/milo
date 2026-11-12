package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Feedback ratings (DROID.md fix-list: bermanfaat / tidak bermanfaat).
const (
	FeedbackHelpful    = "BERGUNA"
	FeedbackNotHelpful = "TIDAK_BERGUNA"
)

// Feedback stores one user rating of a bot answer (DROID.md fix-list:
// "fitur feedback untuk bermanfaat atau tidak"). One row per bot message
// (unique message_id, upsert on change); the aggregated helpful/not-helpful
// counts surface on the admin dashboard as kepuasan/ketidakpuasan.
type Feedback struct {
	ID uuid.UUID `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	// MessageID references the rated BOT message; deleting the conversation
	// cascades to its messages and feedback.
	MessageID uuid.UUID `gorm:"column:message_id;type:uuid;not null;uniqueIndex" json:"message_id"`
	Message   *Message  `gorm:"foreignKey:MessageID;constraint:OnDelete:CASCADE" json:"-"`
	UserID    uuid.UUID `gorm:"column:user_id;type:uuid;not null" json:"user_id"`
	// Rating: BERGUNA | TIDAK_BERGUNA.
	Rating string `gorm:"column:rating;type:varchar(20);not null" json:"rating"`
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

// IsValidFeedbackRating reports whether rating is one of the documented enum
// values.
func IsValidFeedbackRating(rating string) bool {
	return rating == FeedbackHelpful || rating == FeedbackNotHelpful
}
