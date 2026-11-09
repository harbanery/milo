package entity

import (
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type Conversation struct {
	ID            uuid.UUID  `gorm:"column:id;type:uuid;primaryKey" json:"id"`
	UserID        uuid.UUID  `gorm:"column:user_id;type:uuid;not null;index" json:"user_id"`
	User          *User      `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Title         string     `gorm:"column:title;type:varchar(255)" json:"title"`
	Category      *string    `gorm:"column:category;type:varchar(255)" json:"category"`
	MessageCount  int        `gorm:"column:message_count;type:int;default:0" json:"message_count"`
	Status        string     `gorm:"column:status;type:varchar(20);default:open" json:"status"`
	LastMessageAt *time.Time `gorm:"column:last_message_at;type:timestamptz" json:"last_message_at"`
	CreatedAt     time.Time  `gorm:"column:created_at;type:timestamptz" json:"created_at"`
	UpdatedAt     time.Time  `gorm:"column:updated_at;type:timestamptz" json:"updated_at"`
}

func (Conversation) TableName() string { return "cilo.conversations" }

func (c *Conversation) BeforeCreate(tx *gorm.DB) error {
	if c.ID == uuid.Nil {
		c.ID = uuid.New()
	}
	return nil
}
