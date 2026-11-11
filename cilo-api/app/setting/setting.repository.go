package setting

import (
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// SettingRepository reads and writes the single system_settings row (id = 1).
type SettingRepository interface {
	Get() (*entity.SystemSetting, error)
	Save(setting *entity.SystemSetting) error
	Threshold() int
	TimeoutSeconds() int
	PageSize() int
}

type settingRepository struct {
	Log *logrus.Logger
	DB  *gorm.DB
}

func NewSettingRepository(log *logrus.Logger, db *gorm.DB) SettingRepository {
	return &settingRepository{
		Log: log,
		DB:  db,
	}
}

// defaults are used when the system_settings row is missing or zero-valued.
//
// defaultThreshold sits on the pgvector COSINE SIMILARITY scale (score =
// 1 - distance, shown as a percent). Relevant question↔context pairs score
// roughly 45–80 on that scale, while unrelated ones land around 10–40, so 50
// separates them well. The original 85 was unreachable for real matches and
// made every in-context question fall back without citations (DROID.md chat
// fix) — raise the setting only when irrelevant answers slip through.
const (
	defaultThreshold      = 50
	defaultTimeoutSeconds = 5
	defaultPageSize       = 10
)

func (r *settingRepository) Get() (*entity.SystemSetting, error) {
	setting := new(entity.SystemSetting)
	err := r.DB.Where("id = ?", 1).First(setting).Error
	if err != nil {
		return nil, err
	}
	return setting, nil
}

func (r *settingRepository) Save(setting *entity.SystemSetting) error {
	return r.DB.Save(setting).Error
}

// Threshold returns the configured answer threshold in cosine-similarity
// percent (default 50; see defaultThreshold for the calibration notes).
func (r *settingRepository) Threshold() int {
	setting, err := r.Get()
	if err != nil || setting.Threshold <= 0 {
		return defaultThreshold
	}
	return setting.Threshold
}

// TimeoutSeconds returns the configured response timeout (default 5).
func (r *settingRepository) TimeoutSeconds() int {
	setting, err := r.Get()
	if err != nil || setting.TimeoutSeconds <= 0 {
		return defaultTimeoutSeconds
	}
	return setting.TimeoutSeconds
}

// PageSize returns the configured default page size (default 10).
func (r *settingRepository) PageSize() int {
	setting, err := r.Get()
	if err != nil || setting.PageSize <= 0 {
		return defaultPageSize
	}
	return setting.PageSize
}
