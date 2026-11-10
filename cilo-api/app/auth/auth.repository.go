package auth

import (
	"errors"

	"github.com/google/uuid"
	"github.com/sirupsen/logrus"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/entity"
)

// AuthRepository is the identity store. Admins are users rows with
// role=ADMIN (DROID.md: exactly 14 tables, no separate admins table).
type AuthRepository interface {
	FindUserByID(id uuid.UUID) (*entity.User, error)
	FindUserBySsoID(ssoID string) (*entity.User, error)
	FindUserByNIK(nik string) (*entity.User, error)
	CreateUser(user *entity.User) error
	SaveUser(user *entity.User) error
	CountAdmins() (int64, error)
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

func (r *authRepository) FindUserByID(id uuid.UUID) (*entity.User, error) {
	user := new(entity.User)
	err := r.DB.Where("id = ?", id).First(user).Error
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *authRepository) FindUserBySsoID(ssoID string) (*entity.User, error) {
	user := new(entity.User)
	err := r.DB.Where("sso_id = ?", ssoID).First(user).Error
	if err != nil {
		return nil, err
	}
	return user, nil
}

func (r *authRepository) FindUserByNIK(nik string) (*entity.User, error) {
	user := new(entity.User)
	err := r.DB.Where("nik = ?", nik).First(user).Error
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

func (r *authRepository) CountAdmins() (int64, error) {
	var count int64
	err := r.DB.Model(&entity.User{}).Where("role = ?", entity.RoleAdmin).Count(&count).Error
	return count, err
}

// ErrUserNotFound is returned by lookups when no row matches.
var ErrUserNotFound = gorm.ErrRecordNotFound

var _ = errors.Is
