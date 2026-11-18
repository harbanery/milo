package helper

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// JwtClaims holds the token payload per SPEC section 3 (sub/role/email/name)
// plus nik (DROID.md fix-list: users is ADMIN-only — the employee identity
// {nik, email, fullname} rides the token itself, bypassing any users row;
// sub carries the nik of the employee session).
type JwtClaims struct {
	Sub   string `json:"sub"`
	Role  string `json:"role"`
	Email string `json:"email"`
	Name  string `json:"name"`
	NIK   string `json:"nik"`
	jwt.RegisteredClaims
}

// MobileClaims is the external C-Office token body. Two shapes are accepted
// (DROID.md fix-list "token jwt yang diambil bypass user"):
//
//	lumen-jwt (SSO C-Office asli):
//	  {"iss": "lumen-jwt", "sub": "1990", "name": "ARIF RACHMAN",
//	   "iat": ..., "exp": ..., "menu": null, "type": null, "sts": 2345}
//	legacy coffice-chatbot / DROID.md:
//	  {"fullname": "ARIF RACHMAN", "email": "arif.rachman@kci.id",
//	   "nik": "1990", "userRole": 2}
//
// lumen-jwt carries the identity in the STANDARD claims: sub = NIK and
// name = fullname (no email field at all). The same fields are also accepted
// nested inside a "data" object, matching the coffice-chatbot shape.
type MobileClaims struct {
	Fullname string `json:"fullname"`
	Email    string `json:"email"`
	NIK      string `json:"nik"`
	UserRole int    `json:"userRole"`
}

// ErrMobileTokenPayload marks an external token whose decoded body lacks
// the required nik — the middleware renders it as the api-mobile.md error
// "Invalid token payloadMissing or empty nik in token".
var ErrMobileTokenPayload = errors.New("Missing or empty nik in token")

// DecodeMobileToken decodes the external token payload WITHOUT verification
// (same contract as coffice-chatbot MobileAuthMiddleware: the mobile app
// forwards the SSO-issued token and the backend trusts its body). A non-empty
// nik is required, mirroring coffice-chatbot's "Missing or empty nik".
func DecodeMobileToken(tokenString string) (*MobileClaims, error) {
	parts := strings.Split(tokenString, ".")
	if len(parts) != 3 {
		return nil, errors.New("invalid token format")
	}

	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}

	var raw map[string]any
	if err := json.Unmarshal(payload, &raw); err != nil {
		return nil, err
	}

	// coffice-chatbot nests the identity under "data"; DROID.md also allows
	// the flat shape, so merge both (flat fields win).
	if data, ok := raw["data"].(map[string]any); ok {
		for key, value := range data {
			if _, exists := raw[key]; !exists {
				raw[key] = value
			}
		}
	}

	claims := &MobileClaims{}
	if v, ok := raw["fullname"].(string); ok {
		claims.Fullname = strings.TrimSpace(v)
	}
	if v, ok := raw["email"].(string); ok {
		claims.Email = strings.TrimSpace(v)
	}
	if v, ok := raw["nik"].(string); ok {
		claims.NIK = strings.TrimSpace(v)
	}
	switch v := raw["userRole"].(type) {
	case float64:
		claims.UserRole = int(v)
	case string:
		claims.UserRole, _ = strconv.Atoi(v)
	}

	// lumen-jwt (the real SSO C-Office token) keeps the identity in the
	// standard claims instead: sub = NIK, name = fullname (no email).
	// They only apply as FALLBACKS so the legacy flat/nested shapes keep
	// their exact semantics (DROID.md fix-list token bypass user).
	if claims.NIK == "" {
		switch v := raw["sub"].(type) {
		case string:
			claims.NIK = strings.TrimSpace(v)
		case float64:
			claims.NIK = strconv.FormatInt(int64(v), 10)
		}
	}
	if claims.Fullname == "" {
		if v, ok := raw["name"].(string); ok {
			claims.Fullname = strings.TrimSpace(v)
		}
	}

	if claims.NIK == "" {
		return nil, ErrMobileTokenPayload
	}
	return claims, nil
}

// GenerateToken signs an HS256 JWT for the given identity (subject is the
// nik for employee sessions, DROID.md fix-list).
func GenerateToken(secret string, subject string, role string, email string, name string, nik string, ttlHours int) (string, error) {
	now := time.Now()
	claims := JwtClaims{
		Sub:   subject,
		Role:  role,
		Email: email,
		Name:  name,
		NIK:   nik,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   subject,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Duration(ttlHours) * time.Hour)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString([]byte(secret))
	if err != nil {
		return "", fmt.Errorf("failed to sign token: %w", err)
	}
	return signed, nil
}

// ParseToken validates an HS256 JWT and returns its claims.
func ParseToken(secret string, tokenString string) (*JwtClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JwtClaims{}, func(t *jwt.Token) (any, error) {
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}))
	if err != nil {
		return nil, fmt.Errorf("invalid token: %w", err)
	}
	if !token.Valid {
		return nil, fmt.Errorf("invalid token")
	}

	claims, ok := token.Claims.(*JwtClaims)
	if !ok || claims.Sub == "" {
		return nil, fmt.Errorf("invalid token claims")
	}
	return claims, nil
}
