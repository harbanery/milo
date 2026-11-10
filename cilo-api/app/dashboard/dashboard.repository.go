package dashboard

import (
	"time"

	"github.com/sirupsen/logrus"
	"gorm.io/gorm"
)

type DashboardRepository interface {
	GetMetrics() (*DashboardData, error)
}

type dashboardRepository struct {
	Log *logrus.Logger
	DB  *gorm.DB
}

func NewDashboardRepository(log *logrus.Logger, db *gorm.DB) DashboardRepository {
	return &dashboardRepository{
		Log: log,
		DB:  db,
	}
}

type answeredCount struct {
	Answered bool  `gorm:"column:answered"`
	Total    int64 `gorm:"column:total"`
}

type statusCount struct {
	Status string `gorm:"column:status"`
	Total  int64  `gorm:"column:total"`
}

type sourceCount struct {
	Source string `gorm:"column:source"`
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
		Select("answered, COUNT(*) AS total").
		Where("role = ?", "user").
		Group("answered").
		Scan(&answeredRows).Error; err != nil {
		return nil, err
	}
	for _, row := range answeredRows {
		if row.Answered {
			metrics.Answered = row.Total
		} else {
			metrics.Unanswered = row.Total
		}
	}

	// Assistant-message source breakdown (cilo.messages.source).
	sourceRows := []sourceCount{}
	if err := r.DB.
		Table("cilo.messages").
		Select("source, COUNT(*) AS total").
		Where("role = ?", "assistant").
		Group("source").
		Scan(&sourceRows).Error; err != nil {
		return nil, err
	}
	for _, row := range sourceRows {
		switch row.Source {
		case "cache":
			metrics.CacheHits = row.Total
		case "shortcut":
			metrics.ShortcutAnswers = row.Total
		case "fallback":
			metrics.FallbackAnswers = row.Total
		}
	}

	documentStatusRows := []statusCount{}
	if err := r.DB.
		Table("cilo.documents").
		Select("index_status AS status, COUNT(*) AS total").
		Group("index_status").
		Scan(&documentStatusRows).Error; err != nil {
		return nil, err
	}
	for _, row := range documentStatusRows {
		if row.Status == "indexed" {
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
		if row.Status == "active" {
			metrics.ActiveFaqs = row.Total
		}
	}

	if err := r.DB.
		Table("cilo.users").
		Count(&metrics.TotalUsers).Error; err != nil {
		return nil, err
	}

	if err := r.DB.Raw(`
		SELECT m.id, m.content AS question, c.category, m.created_at AS time, m.answered
		FROM cilo.messages m
		JOIN cilo.conversations c ON c.id = m.conversation_id
		WHERE m.role = 'user'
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
