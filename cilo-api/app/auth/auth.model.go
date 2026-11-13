package auth

import (
	"time"

	"github.com/google/uuid"
)

// AdminLoginRequest is email-only: the admin login no longer uses a
// password (DROID.md fix-list), the email just has to match ADMIN_EMAIL.
type AdminLoginRequest struct {
	Email string `json:"email" validate:"required,email"`
}

type AdminData struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Email       string     `json:"email"`
	Role        string     `json:"role"`
	LastLoginAt *time.Time `json:"last_login_at"`
}

type AdminLoginResponse struct {
	Token string    `json:"token"`
	Admin AdminData `json:"admin"`
}

// SSORequest logs an employee into the portal. In SSO_DEV_MODE only
// email+name are required; otherwise sso_token is validated against the
// external SSO endpoint.
type SSORequest struct {
	SsoToken string `json:"sso_token"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	NIK      string `json:"nik"`
	Unit     string `json:"unit"`
}

// UserData is the users row exposed to clients (DROID.md users shape).
type UserData struct {
	ID        uuid.UUID `json:"id"`
	SsoID     string    `json:"sso_id"`
	NIK       string    `json:"nik"`
	Name      string    `json:"name"`
	Unit      string    `json:"unit"`
	Role      string    `json:"role"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type SSOResponse struct {
	Token string   `json:"token"`
	User  UserData `json:"user"`
}

type ssoProfile struct {
	Sub   string `json:"sub"`
	Email string `json:"email"`
	Name  string `json:"name"`
	NIK   string `json:"nik"`
	Unit  string `json:"unit"`
}
