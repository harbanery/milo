package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/cilo-chatbot/cilo-api/app/audit"
	"github.com/cilo-chatbot/cilo-api/entity"
	"github.com/cilo-chatbot/cilo-api/helper"
	"github.com/cilo-chatbot/cilo-api/middleware"
)

const (
	loginRateLimitWindow = 15 * time.Minute
	loginRateLimitMax    = 10
)

type AuthUseCase interface {
	AdminLogin(c *fiber.Ctx) error
	AdminMe(c *fiber.Ctx) error
	SSO(c *fiber.Ctx) error
	UserMe(c *fiber.Ctx) error
}

type authUseCase struct {
	Log      *logrus.Logger
	Validate *validator.Validate
	Config   *viper.Viper
	Repo     AuthRepository
	Redis    *redis.Client
	Audit    audit.Recorder
}

func NewAuthUseCase(
	log *logrus.Logger,
	validate *validator.Validate,
	config *viper.Viper,
	repo AuthRepository,
	redis *redis.Client,
	auditRecorder audit.Recorder,
) AuthUseCase {
	return &authUseCase{
		Log:      log,
		Validate: validate,
		Config:   config,
		Repo:     repo,
		Redis:    redis,
		Audit:    auditRecorder,
	}
}

// isRateLimited implements 10 login attempts / 15 minutes / IP via Redis.
func (u *authUseCase) isRateLimited(ctx context.Context, ip string) bool {
	if u.Redis == nil {
		return false
	}

	key := fmt.Sprintf("ratelimit:login:%s", ip)
	count, err := u.Redis.Incr(ctx, key).Result()
	if err != nil {
		u.Log.Warnf("redis rate limit unavailable: %v", err)
		return false
	}
	if count == 1 {
		if err := u.Redis.Expire(ctx, key, loginRateLimitWindow).Err(); err != nil {
			u.Log.Warnf("failed to set rate limit expiry: %v", err)
		}
	}
	return count > loginRateLimitMax
}

// AdminLogin handles POST /v1/auth/admin/login.
func (u *authUseCase) AdminLogin(c *fiber.Ctx) error {
	request := new(AdminLoginRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	if err := u.Validate.Struct(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, helper.ValidationError(err))
	}

	if u.isRateLimited(c.Context(), c.IP()) {
		u.Audit.Record(c, "auth", "admin_login", request.Email, "failed", map[string]any{"reason": "rate_limited"})
		return fiber.NewError(fiber.StatusTooManyRequests, "Terlalu banyak percobaan login. Silakan coba lagi dalam 15 menit.")
	}

	admin, err := u.Repo.FindAdminByEmail(strings.ToLower(strings.TrimSpace(request.Email)))
	if err != nil {
		u.Audit.Record(c, "auth", "admin_login", request.Email, "failed", map[string]any{"reason": "invalid_credentials"})
		return fiber.NewError(fiber.StatusUnauthorized, "Email atau password salah")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(request.Password)); err != nil {
		u.Audit.Record(c, "auth", "admin_login", admin.Email, "failed", map[string]any{"reason": "invalid_credentials"})
		return fiber.NewError(fiber.StatusUnauthorized, "Email atau password salah")
	}

	now := time.Now()
	if err := u.Repo.TouchAdminLogin(admin.ID, now); err != nil {
		u.Log.Warnf("failed to update last_login_at: %v", err)
	}
	admin.LastLoginAt = &now

	token, err := helper.GenerateToken(
		u.Config.GetString("jwt_secret"),
		admin.ID.String(),
		"admin",
		admin.Email,
		admin.Name,
		u.Config.GetInt("jwt_ttl_hours"),
	)
	if err != nil {
		u.Log.Errorf("failed to generate admin token: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal membuat token")
	}

	u.Audit.RecordAdmin(c, admin.ID, "auth", "admin_login", admin.ID.String(), "success", map[string]any{"email": admin.Email})

	return helper.OK(c, "Login berhasil", AdminLoginResponse{
		Token: token,
		Admin: AdminData{
			ID:          admin.ID,
			Name:        admin.Name,
			Email:       admin.Email,
			Role:        admin.Role,
			LastLoginAt: admin.LastLoginAt,
		},
	})
}

// AdminMe handles GET /v1/auth/admin/me.
func (u *authUseCase) AdminMe(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "Token tidak ditemukan")
	}

	adminID, err := uuid.Parse(claims.Sub)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "Token tidak valid")
	}

	admin, err := u.Repo.FindAdminByID(adminID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Admin tidak ditemukan")
	}

	return helper.OK(c, "ok", fiber.Map{
		"admin": AdminData{
			ID:          admin.ID,
			Name:        admin.Name,
			Email:       admin.Email,
			Role:        admin.Role,
			LastLoginAt: admin.LastLoginAt,
		},
	})
}

// SSO handles POST /v1/auth/sso for the employee portal.
func (u *authUseCase) SSO(c *fiber.Ctx) error {
	request := new(SSORequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}

	var email, name, ssoID string

	if u.Config.GetBool("sso_dev_mode") {
		request.Email = strings.ToLower(strings.TrimSpace(request.Email))
		if request.Email == "" || request.Name == "" {
			return fiber.NewError(fiber.StatusBadRequest, "Email dan nama wajib diisi pada mode dev")
		}
		if err := u.Validate.Var(request.Email, "email"); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, "Format email tidak valid")
		}
		email = request.Email
		name = strings.TrimSpace(request.Name)
		ssoID = email
	} else {
		if strings.TrimSpace(request.SsoToken) == "" {
			return fiber.NewError(fiber.StatusBadRequest, "sso_token wajib diisi")
		}
		profile, err := u.validateSSOToken(strings.TrimSpace(request.SsoToken))
		if err != nil {
			u.Log.Warnf("sso validation failed: %v", err)
			return fiber.NewError(fiber.StatusUnauthorized, "Token SSO tidak valid")
		}
		email = strings.ToLower(strings.TrimSpace(profile.Email))
		name = strings.TrimSpace(profile.Name)
		ssoID = strings.TrimSpace(profile.Sub)
		if ssoID == "" {
			ssoID = email
		}
		if email == "" {
			return fiber.NewError(fiber.StatusUnauthorized, "Profil SSO tidak berisi email")
		}
	}

	user, err := u.upsertUser(email, name, ssoID, request.Department, request.Position)
	if err != nil {
		u.Log.Errorf("failed to upsert sso user: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memproses login SSO")
	}

	token, err := helper.GenerateToken(
		u.Config.GetString("jwt_secret"),
		user.ID.String(),
		"user",
		user.Email,
		user.Name,
		u.Config.GetInt("jwt_ttl_hours"),
	)
	if err != nil {
		u.Log.Errorf("failed to generate user token: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal membuat token")
	}

	return helper.OK(c, "Login SSO berhasil", SSOResponse{
		Token: token,
		User:  toUserData(user),
	})
}

func (u *authUseCase) validateSSOToken(token string) (*ssoProfile, error) {
	baseURL := strings.TrimSpace(u.Config.GetString("sso_base_url"))
	if baseURL == "" {
		return nil, fmt.Errorf("SSO_BASE_URL is not configured")
	}

	endpoint := baseURL
	if strings.Contains(baseURL, "%s") {
		endpoint = fmt.Sprintf(baseURL, url.QueryEscape(token))
	} else {
		parsed, err := url.Parse(baseURL)
		if err != nil {
			return nil, fmt.Errorf("invalid SSO_BASE_URL: %w", err)
		}
		query := parsed.Query()
		query.Set("token", token)
		parsed.RawQuery = query.Encode()
		endpoint = parsed.String()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to build sso request: %w", err)
	}
	if apiKey := u.Config.GetString("sso_api_key"); apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("sso request failed: %w", err)
	}
	defer func() {
		_ = res.Body.Close()
	}()

	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("sso endpoint returned status %d", res.StatusCode)
	}

	profile := new(ssoProfile)
	if err := json.NewDecoder(res.Body).Decode(profile); err != nil {
		return nil, fmt.Errorf("failed to decode sso response: %w", err)
	}

	return profile, nil
}

func (u *authUseCase) upsertUser(email string, name string, ssoID string, department string, position string) (*entity.User, error) {
	now := time.Now()

	user, err := u.Repo.FindUserByEmail(email)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		user = &entity.User{
			SsoID:      ssoID,
			Email:      email,
			Name:       name,
			Department: strings.TrimSpace(department),
			Position:   strings.TrimSpace(position),
			IsActive:   true,
			LastSeenAt: &now,
		}
		if err := u.Repo.CreateUser(user); err != nil {
			return nil, err
		}
		return user, nil
	}
	if err != nil {
		return nil, err
	}

	if user.SsoID == "" {
		user.SsoID = ssoID
	}
	if name != "" {
		user.Name = name
	}
	if strings.TrimSpace(department) != "" {
		user.Department = strings.TrimSpace(department)
	}
	if strings.TrimSpace(position) != "" {
		user.Position = strings.TrimSpace(position)
	}
	user.IsActive = true
	user.LastSeenAt = &now

	if err := u.Repo.SaveUser(user); err != nil {
		return nil, err
	}
	return user, nil
}

// UserMe handles GET /v1/auth/me.
func (u *authUseCase) UserMe(c *fiber.Ctx) error {
	claims := middleware.GetClaims(c)
	if claims == nil {
		return fiber.NewError(fiber.StatusUnauthorized, "Token tidak ditemukan")
	}

	userID, err := uuid.Parse(claims.Sub)
	if err != nil {
		return fiber.NewError(fiber.StatusUnauthorized, "Token tidak valid")
	}

	user, err := u.Repo.FindUserByID(userID)
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, "Pengguna tidak ditemukan")
	}

	return helper.OK(c, "ok", fiber.Map{"user": toUserData(user)})
}

func toUserData(user *entity.User) UserData {
	return UserData{
		ID:         user.ID,
		SsoID:      user.SsoID,
		Email:      user.Email,
		Name:       user.Name,
		Department: user.Department,
		Position:   user.Position,
		IsActive:   user.IsActive,
		LastSeenAt: user.LastSeenAt,
	}
}
