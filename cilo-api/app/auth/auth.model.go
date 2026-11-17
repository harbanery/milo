package auth

// SSORequest logs an employee into the portal. In SSO_DEV_MODE
// email+name+nik are required; otherwise sso_token is validated against the
// external SSO endpoint.
type SSORequest struct {
	SsoToken string `json:"sso_token"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	NIK      string `json:"nik"`
	Unit     string `json:"unit"`
}

// UserData is the TOKEN identity exposed to clients (DROID.md fix-list:
// users is ADMIN-only — employees have no users row; nik/email/fullname ride
// the decoded JWT, so there is no id/created_at/updated_at to report).
type UserData struct {
	SsoID string `json:"sso_id"`
	NIK   string `json:"nik"`
	Name  string `json:"name"`
	Email string `json:"email"`
	Unit  string `json:"unit"`
	Role  string `json:"role"`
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
