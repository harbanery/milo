package setting

import (
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
)

type SettingRepository interface {
	FindAll() ([]entity.Setting, error)
	FindByKey(key string) (*entity.Setting, error)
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

func (r *settingRepository) FindAll() ([]entity.Setting, error) {
	settings := []entity.Setting{}
	err := r.DB.Order("key ASC").Find(&settings).Error
	return settings, err
}

func (r *settingRepository) FindByKey(key string) (*entity.Setting, error) {
	setting := new(entity.Setting)
	err := r.DB.Where("key = ?", key).First(setting).Error
	if err != nil {
		return nil, err
	}
	return setting, nil
}
