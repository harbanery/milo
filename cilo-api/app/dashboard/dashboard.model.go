package dashboard

import (
	"time"

	"github.com/google/uuid"
)

type DashboardData struct {
	TotalConversations int64            `json:"total_conversations"`
	Answered           int64            `json:"answered"`
	Unanswered         int64            `json:"unanswered"`
	ActiveDocuments    int64            `json:"active_documents"`
	InactiveDocuments  int64            `json:"inactive_documents"`
	TotalFaqs          int64            `json:"total_faqs"`
	ActiveFaqs         int64            `json:"active_faqs"`
	TotalUsers         int64            `json:"total_users"`
	RecentQuestions    []RecentQuestion `json:"recent_questions"`
	DailyStats         []DailyStat      `json:"daily_stats"`
}

type RecentQuestion struct {
	ID       uuid.UUID `json:"id"`
	Question string    `json:"question"`
	Category *string   `json:"category"`
	Time     time.Time `json:"time"`
	Answered bool      `json:"answered"`
}

type DailyStat struct {
	Date               string `json:"date"`
	TotalConversations int64  `json:"total_conversations"`
	TotalMessages      int64  `json:"total_messages"`
}
