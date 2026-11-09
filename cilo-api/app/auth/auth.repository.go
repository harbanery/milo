package auth

import (
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
)

type AuthRepository interface {
	FindAdminByEmail(email string) (*entity.Admin, error)
	FindAdminByID(id uuid.UUID) (*entity.Admin, error)
	TouchAdminLogin(id uuid.UUID, at time.Time) error

	FindUserByEmail(email string) (*entity.User, error)
	FindUserByID(id uuid.UUID) (*entity.User, error)
	CreateUser(user *entity.User) error
	SaveUser(user *entity.User) error
}

type authRepository struct {
	Log *logrus.Logger
	DB  *gorm.DB
}

func NewAuthRepository(log *logrus.Logger, db *gorm.DB) AuthRepository {
	return &authRepository{
		Log: log,
		DB:  db,
	}
}

func (r *authRepository) FindAdminByEmail(email string) (*entity.Admin, error) {
	admin := new(entity.Admin)
	err := r.DB.Where("email = ?", email).First(admin).Error
	if err != nil {
		return nil, err
	}
	return admin, nil
}

func (r *authRepository) FindAdminByID(id uuid.UUID) (*entity.Admin, error) {
	admin := new(entity.Admin)
	err := r.DB.Where("id = ?", id).First(admin).Error
	if err != nil {
		return nil, err
	}
	return admin, nil
}

func (r *authRepository) TouchAdminLogin(id uuid.UUID, at time.Time) error {
	return r.DB.Model(&entity.Admin{}).Where("id = ?", id).
		Updates(map[string]any{"last_login_at": at, "updated_at": at}).Error
}

func (r *authRepository) FindUserByEmail(email string) (*entity.User, error) {
	user := new(entity.User)
	err := r.DB.Where("email = ?", email).First(user).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, gorm.ErrRecordNotFound
		}
		return nil, err
	}
	return user, nil
}

func (r *authRepository) FindUserByID(id uuid.UUID) (*entity.User, error) {
	user := new(entity.User)
	err := r.DB.Where("id = ?", id).First(user).Error
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *authRepository) CreateUser(user *entity.User) error {
	return r.DB.Create(user).Error
}

func (r *authRepository) SaveUser(user *entity.User) error {
	return r.DB.Save(user).Error
}
