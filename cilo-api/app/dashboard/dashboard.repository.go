package dashboard

import (
	"time"

	"gorm.io/gorm"
)

type DashboardRepository interface {
	GetMetrics() (*DashboardData, error)
}

type dashboardRepository struct {
	DB *gorm.DB
}

func NewDashboardRepository(db *gorm.DB) DashboardRepository {
	return &dashboardRepository{
		DB: db,
	}
}

type answeredCount struct {
	Unanswered bool  `gorm:"column:unanswered"`
	Total      int64 `gorm:"column:total"`
}

type statusCount struct {
	Status string `gorm:"column:status"`
	Total  int64  `gorm:"column:total"`
}

type sourceCount struct {
	Source string `gorm:"column:source"`
	Total  int64  `gorm:"column:total"`
}

type feedbackCount struct {
	Rating string `gorm:"column:rating"`
	Total  int64  `gorm:"column:total"`
}

type dayCount struct {
	Day   string `gorm:"column:day"`
	Total int64  `gorm:"column:total"`
}

func (r *dashboardRepository) GetMetrics() (*DashboardData, error) {
	metrics := &DashboardData{
		RecentQuestions: []RecentQuestion{},
		DailyStats:      []DailyStat{},
	}

	if err := r.DB.
		Table("cilo.conversations").
		Count(&metrics.TotalConversations).Error; err != nil {
		return nil, err
	}

	answeredRows := []answeredCount{}
	if err := r.DB.
		Table("cilo.messages").
		Select("unanswered, COUNT(*) AS total").
		Where("sender = ?", "USER").
		Group("unanswered").
		Scan(&answeredRows).Error; err != nil {
		return nil, err
	}
	for _, row := range answeredRows {
		if row.Unanswered {
			metrics.Unanswered = row.Total
		} else {
			metrics.Answered = row.Total
		}
	}

	// Assistant-message source breakdown (cilo.messages.source).
	sourceRows := []sourceCount{}
	if err := r.DB.
		Table("cilo.messages").
		Select("source, COUNT(*) AS total").
		Where("sender = ?", "BOT").
		Group("source").
		Scan(&sourceRows).Error; err != nil {
		return nil, err
	}
	for _, row := range sourceRows {
		switch row.Source {
		case "CACHE":
			metrics.CacheHits = row.Total
		case "SHORTCUT":
			metrics.ShortcutAnswers = row.Total
		case "FALLBACK":
			metrics.FallbackAnswers = row.Total
		}
	}

	documentStatusRows := []statusCount{}
	if err := r.DB.
		Table("cilo.documents").
		Select("status, COUNT(*) AS total").
		Where("deleted_at IS NULL").
		Group("status").
		Scan(&documentStatusRows).Error; err != nil {
		return nil, err
	}
	for _, row := range documentStatusRows {
		if row.Status == "AKTIF" {
			metrics.ActiveDocuments += row.Total
		} else {
			metrics.InactiveDocuments += row.Total
		}
	}

	faqStatusRows := []statusCount{}
	if err := r.DB.
		Table("cilo.faqs").
		Select("status, COUNT(*) AS total").
		Group("status").
		Scan(&faqStatusRows).Error; err != nil {
		return nil, err
	}
	for _, row := range faqStatusRows {
		metrics.TotalFaqs += row.Total
		if row.Status == "AKTIF" {
			metrics.ActiveFaqs = row.Total
		}
	}

	if err := r.DB.
		Table("cilo.users").
		Count(&metrics.TotalUsers).Error; err != nil {
		return nil, err
	}

	// Kepuasan pengguna (DROID.md fix-list): helpful vs not-helpful feedback
	// over chat answers, plus the satisfaction percentage.
	feedbackRows := []feedbackCount{}
	if err := r.DB.
		Table("cilo.feedbacks").
		Select("rating, COUNT(*) AS total").
		Group("rating").
		Scan(&feedbackRows).Error; err != nil {
		return nil, err
	}
	for _, row := range feedbackRows {
		metrics.FeedbackTotal += row.Total
		if row.Rating == "BERGUNA" {
			metrics.FeedbackHelpful += row.Total
		} else {
			metrics.FeedbackNotHelpful += row.Total
		}
	}
	if metrics.FeedbackTotal > 0 {
		metrics.FeedbackRate = float64(metrics.FeedbackHelpful) / float64(metrics.FeedbackTotal) * 100
	}

	if err := r.DB.Raw(`
		SELECT m.id, m.text AS question, c.category_id::text AS category, m.created_at AS time, (NOT m.unanswered) AS answered
		FROM cilo.messages m
		JOIN cilo.conversations c ON c.id = m.conversation_id
		WHERE m.sender = 'USER'
		ORDER BY m.created_at DESC
		LIMIT 5
	`).Scan(&metrics.RecentQuestions).Error; err != nil {
		return nil, err
	}

	since := time.Now().UTC().AddDate(0, 0, -6).Truncate(24 * time.Hour)

	conversationDays := []dayCount{}
	if err := r.DB.
		Table("cilo.conversations").
		Select("TO_CHAR(created_at, 'YYYY-MM-DD') AS day, COUNT(*) AS total").
		Where("created_at >= ?", since).
		Group("day").
		Scan(&conversationDays).Error; err != nil {
		return nil, err
	}

	messageDays := []dayCount{}
	if err := r.DB.
		Table("cilo.messages").
		Select("TO_CHAR(created_at, 'YYYY-MM-DD') AS day, COUNT(*) AS total").
		Where("created_at >= ?", since).
		Group("day").
		Scan(&messageDays).Error; err != nil {
		return nil, err
	}

	conversationsByDay := map[string]int64{}
	for _, row := range conversationDays {
		conversationsByDay[row.Day] = row.Total
	}
	messagesByDay := map[string]int64{}
	for _, row := range messageDays {
		messagesByDay[row.Day] = row.Total
	}

	for i := 6; i >= 0; i-- {
		day := time.Now().UTC().AddDate(0, 0, -i).Format("2006-01-02")
		metrics.DailyStats = append(metrics.DailyStats, DailyStat{
			Date:               day,
			TotalConversations: conversationsByDay[day],
			TotalMessages:      messagesByDay[day],
		})
	}

	return metrics, nil
}
