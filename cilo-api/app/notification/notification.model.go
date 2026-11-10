package notification

import (
	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
)

// NotificationListResponse is the GET /v1/admin/notifications payload.
type NotificationListResponse struct {
	Notifications []entity.Notification `json:"notifications"`
	Meta          helper.Meta           `json:"meta"`
}

// UnreadCountResponse is the GET /v1/admin/notifications/unread-count payload.
type UnreadCountResponse struct {
	Unread int64 `json:"unread"`
}
