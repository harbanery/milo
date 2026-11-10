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

// AdminLogin handles POST /v1/auth/admin/login. Admin credentials come from
// the environment (ADMIN_EMAIL + ADMIN_PASSWORD / ADMIN_PASSWORD_HASH) because
// the DROID.md users table stores no password; the matching users row with
// role=ADMIN provides the identity used for auditing.
func (u *authUseCase) AdminLogin(c *fiber.Ctx) error {
	request := new(AdminLoginRequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	if err := u.Validate.Struct(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, helper.ValidationError(err))
	}

	if u.isRateLimited(c.Context(), c.IP()) {
		u.Audit.Record(c, "SISTEM", "admin_login", request.Email, entity.AuditResultFailed, map[string]any{"reason": "rate_limited"})
		return fiber.NewError(fiber.StatusTooManyRequests, "Terlalu banyak percobaan login. Silakan coba lagi dalam 15 menit.")
	}

	email := strings.ToLower(strings.TrimSpace(request.Email))
	configuredEmail := strings.ToLower(strings.TrimSpace(u.Config.GetString("admin_email")))

	if email != configuredEmail || !u.passwordMatches(request.Password) {
		u.Audit.Record(c, "SISTEM", "admin_login", email, entity.AuditResultFailed, map[string]any{"reason": "invalid_credentials"})
		return fiber.NewError(fiber.StatusUnauthorized, "Email atau password salah")
	}

	admin, err := u.adminUser(email)
	if err != nil {
		u.Log.Errorf("failed to resolve admin user: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memuat akun admin")
	}

	token, err := helper.GenerateToken(
		u.Config.GetString("jwt_secret"),
		admin.ID.String(),
		"admin",
		admin.SsoID,
		admin.Name,
		u.Config.GetInt("jwt_ttl_hours"),
	)
	if err != nil {
		u.Log.Errorf("failed to generate admin token: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal membuat token")
	}

	u.Audit.RecordAdmin(c, admin.ID, entity.AuditModuleSystem, "admin_login", admin.ID.String(), entity.AuditResultSuccess, map[string]any{"email": email})

	return helper.OK(c, "Login berhasil", AdminLoginResponse{
		Token: token,
		Admin: toAdminData(admin),
	})
}

// passwordMatches checks the submitted password against ADMIN_PASSWORD_HASH
// (bcrypt) when set, otherwise against the plain ADMIN_PASSWORD.
func (u *authUseCase) passwordMatches(password string) bool {
	if hash := strings.TrimSpace(u.Config.GetString("admin_password_hash")); hash != "" {
		return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
	}
	expected := u.Config.GetString("admin_password")
	return expected != "" && password == expected
}

// adminUser returns the users row backing the configured admin, creating it
// on first use so audit entries always have an actor.
func (u *authUseCase) adminUser(ssoID string) (*entity.User, error) {
	user, err := u.Repo.FindUserBySsoID(ssoID)
	if err == nil {
		return user, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}

	user = &entity.User{
		SsoID:    ssoID,
		Name:     "Super Admin",
		Role:     entity.RoleAdmin,
		IsActive: true,
	}
	if err := u.Repo.CreateUser(user); err != nil {
		return nil, err
	}
	return user, nil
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

	admin, err := u.Repo.FindUserByID(adminID)
	if err != nil || admin.Role != entity.RoleAdmin {
		return fiber.NewError(fiber.StatusNotFound, "Admin tidak ditemukan")
	}

	return helper.OK(c, "ok", fiber.Map{"admin": toAdminData(admin)})
}

// SSO handles POST /v1/auth/sso for the employee portal.
func (u *authUseCase) SSO(c *fiber.Ctx) error {
	request := new(SSORequest)
	if err := c.BodyParser(request); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}

	var email, name, ssoID, nik, unit string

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
		nik = strings.TrimSpace(request.NIK)
		unit = strings.TrimSpace(request.Unit)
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
		nik = strings.TrimSpace(profile.NIK)
		unit = strings.TrimSpace(profile.Unit)
		if ssoID == "" {
			return fiber.NewError(fiber.StatusUnauthorized, "Profil SSO tidak berisi identitas")
		}
	}

	user, err := u.upsertUser(ssoID, name, nik, unit)
	if err != nil {
		u.Log.Errorf("failed to upsert sso user: %v", err)
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal memproses login SSO")
	}

	token, err := helper.GenerateToken(
		u.Config.GetString("jwt_secret"),
		user.ID.String(),
		"user",
		user.SsoID,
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

// upsertUser copies the SSO identity into users on first sight and refreshes
// the mutable fields afterwards.
func (u *authUseCase) upsertUser(ssoID string, name string, nik string, unit string) (*entity.User, error) {
	user, err := u.Repo.FindUserBySsoID(ssoID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		user = &entity.User{
			SsoID:    ssoID,
			NIK:      strings.TrimSpace(nik),
			Name:     name,
			Unit:     strings.TrimSpace(unit),
			Role:     entity.RoleEmployee,
			IsActive: true,
		}
		if err := u.Repo.CreateUser(user); err != nil {
			return nil, err
		}
		return user, nil
	}
	if err != nil {
		return nil, err
	}

	if name != "" {
		user.Name = name
	}
	if strings.TrimSpace(nik) != "" {
		user.NIK = strings.TrimSpace(nik)
	}
	if strings.TrimSpace(unit) != "" {
		user.Unit = strings.TrimSpace(unit)
	}
	user.IsActive = true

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
		ID:        user.ID,
		SsoID:     user.SsoID,
		NIK:       user.NIK,
		Name:      user.Name,
		Unit:      user.Unit,
		Role:      user.Role,
		IsActive:  user.IsActive,
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
	}
}

func toAdminData(user *entity.User) AdminData {
	return AdminData{
		ID:    user.ID,
		Name:  user.Name,
		Email: user.SsoID,
		Role:  "admin",
	}
}
