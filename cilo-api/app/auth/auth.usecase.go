package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"

	"github.com/cilo-chatbot/cilo-api/helper"
	"github.com/cilo-chatbot/cilo-api/middleware"
)

type AuthUseCase interface {
	SSO(c *fiber.Ctx) error
	UserMe(c *fiber.Ctx) error
}

type authUseCase struct {
	Log      *logrus.Logger
	Validate *validator.Validate
	Config   *viper.Viper
	Redis    *redis.Client
}

func NewAuthUseCase(
	log *logrus.Logger,
	validate *validator.Validate,
	config *viper.Viper,
	redis *redis.Client,
) AuthUseCase {
	return &authUseCase{
		Log:      log,
		Validate: validate,
		Config:   config,
		Redis:    redis,
	}
}

// SSO handles POST /v1/auth/sso for the employee portal.
func (u *authUseCase) SSO(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "SSO LOGIN"

	request := new(SSORequest)
	if err := c.BodyParser(request); err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusBadRequest, err))).Error("")
		return fiber.NewError(fiber.StatusBadRequest, "Body permintaan tidak valid")
	}
	// Token SSO tidak boleh masuk log.
	u.Log.WithFields(helper.LogFields(sessionID, module, "request", fiber.Map{
		"email": request.Email,
		"name":  request.Name,
		"nik":   request.NIK,
		"unit":  request.Unit,
	})).Info("")

	var email, name, ssoID, nik, unit string

	if u.Config.GetBool("sso_dev_mode") {
		request.Email = strings.ToLower(strings.TrimSpace(request.Email))
		if request.Email == "" || request.Name == "" {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "Email dan nama wajib diisi pada mode dev"))).Error("")
			return fiber.NewError(fiber.StatusBadRequest, "Email dan nama wajib diisi pada mode dev")
		}
		if err := u.Validate.Var(request.Email, "email"); err != nil {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusBadRequest, err))).Error("")
			return fiber.NewError(fiber.StatusBadRequest, "Format email tidak valid")
		}
		// DROID.md fix-list: users is ADMIN-only — the employee identity
		// (nik/email/fullname) is bypassed from the token, so the NIK is now
		// required to key conversations and feedbacks.
		if strings.TrimSpace(request.NIK) == "" {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "NIK wajib diisi pada mode dev"))).Error("")
			return fiber.NewError(fiber.StatusBadRequest, "NIK wajib diisi pada mode dev")
		}
		email = request.Email
		name = strings.TrimSpace(request.Name)
		ssoID = email
		nik = strings.TrimSpace(request.NIK)
		unit = strings.TrimSpace(request.Unit)
	} else {
		if strings.TrimSpace(request.SsoToken) == "" {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusBadRequest, "sso_token wajib diisi"))).Error("")
			return fiber.NewError(fiber.StatusBadRequest, "sso_token wajib diisi")
		}
		profile, err := u.validateSSOToken(strings.TrimSpace(request.SsoToken))
		if err != nil {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusUnauthorized, err))).Error("")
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
		if nik == "" {
			u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusUnauthorized, "Profil SSO tidak berisi NIK"))).Error("")
			return fiber.NewError(fiber.StatusUnauthorized, "Profil SSO tidak berisi NIK")
		}
	}

	// DROID.md fix-list: NO users row for employees — the identity lives in
	// the minted token (sub = nik) and every chat endpoint resolves it
	// straight from the decoded JWT.
	token, err := helper.GenerateToken(
		u.Config.GetString("jwt_secret"),
		nik,
		"user",
		email,
		name,
		nik,
		u.Config.GetInt("jwt_ttl_hours"),
	)
	if err != nil {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.MessageLog(fiber.StatusInternalServerError, err))).Error("")
		return fiber.NewError(fiber.StatusInternalServerError, "Gagal membuat token")
	}

	user := UserData{
		SsoID: ssoID,
		NIK:   nik,
		Name:  name,
		Email: email,
		Unit:  unit,
		Role:  "EMPLOYEE",
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"nik": nik, "email": email})).Info("")
	return helper.OK(c, "Login SSO berhasil", SSOResponse{
		Token: token,
		User:  user,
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

// UserMe handles GET /v1/auth/me (DROID.md fix-list: users is ADMIN-only —
// the employee profile is resolved straight from the verified token claims,
// no users row is read).
func (u *authUseCase) UserMe(c *fiber.Ctx) error {
	sessionID := helper.GenerateSessionID()
	module := "USER ME"

	u.Log.WithFields(helper.LogFields(sessionID, module, "request", nil)).Info("")

	claims := middleware.GetClaims(c)
	if claims == nil || strings.TrimSpace(claims.NIK) == "" {
		u.Log.WithFields(helper.LogFields(sessionID, module, "response", helper.FailLog(fiber.StatusUnauthorized, "Token tidak valid atau kedaluwarsa"))).Error("")
		return fiber.NewError(fiber.StatusUnauthorized, "Token tidak valid atau kedaluwarsa")
	}

	user := UserData{
		SsoID: claims.Email,
		NIK:   claims.NIK,
		Name:  claims.Name,
		Email: claims.Email,
		Role:  "EMPLOYEE",
	}

	u.Log.WithFields(helper.LogFields(sessionID, module, "response", fiber.Map{"nik": user.NIK})).Info("")
	return helper.OK(c, "ok", fiber.Map{"user": user})
}
