package dashboard

import (
	"time"

	"github.com/google/uuid"
)

type DashboardData struct {
	TotalConversations int64 `json:"total_conversations"`
	Answered           int64 `json:"answered"`
	Unanswered         int64 `json:"unanswered"`
	// Source breakdown of assistant messages (cilo.messages.source,
	// DROID.md metric cards: cache hit, quick-chat shortcut, fallback).
	CacheHits         int64 `json:"cache_hits"`
	ShortcutAnswers   int64 `json:"shortcut_answers"`
	FallbackAnswers   int64 `json:"fallback_answers"`
	ActiveDocuments   int64 `json:"active_documents"`
	InactiveDocuments int64 `json:"inactive_documents"`
	TotalFaqs         int64 `json:"total_faqs"`
	ActiveFaqs        int64 `json:"active_faqs"`
	TotalUsers        int64 `json:"total_users"`
	// Kepuasan pengguna (DROID.md fix-list): feedback bermanfaat/tidak
	// bermanfaat atas jawaban chat + persentase kepuasan.
	FeedbackHelpful    int64            `json:"feedback_helpful"`
	FeedbackNotHelpful int64            `json:"feedback_not_helpful"`
	FeedbackTotal      int64            `json:"feedback_total"`
	FeedbackRate       float64          `json:"feedback_rate"`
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
