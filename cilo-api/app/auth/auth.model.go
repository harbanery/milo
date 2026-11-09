package auth

import (
	"time"

	"github.com/google/uuid"
)

type AdminLoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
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

type SSORequest struct {
	SsoToken   string `json:"sso_token"`
	Email      string `json:"email"`
	Name       string `json:"name"`
	Department string `json:"department"`
	Position   string `json:"position"`
}

type UserData struct {
	ID         uuid.UUID  `json:"id"`
	SsoID      string     `json:"sso_id"`
	Email      string     `json:"email"`
	Name       string     `json:"name"`
	Department string     `json:"department"`
	Position   string     `json:"position"`
	IsActive   bool       `json:"is_active"`
	LastSeenAt *time.Time `json:"last_seen_at"`
}

type SSOResponse struct {
	Token string   `json:"token"`
	User  UserData `json:"user"`
}

type ssoProfile struct {
	Sub   string `json:"sub"`
	Email string `json:"email"`
	Name  string `json:"name"`
}
