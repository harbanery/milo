package helper

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// JwtClaims holds the token payload per SPEC section 3 (sub/role/email/name/exp).
type JwtClaims struct {
	Sub   string `json:"sub"`
	Role  string `json:"role"`
	Email string `json:"email"`
	Name  string `json:"name"`
	jwt.RegisteredClaims
}

// GenerateToken signs an HS256 JWT for the given identity.
func GenerateToken(secret string, subject string, role string, email string, name string, ttlHours int) (string, error) {
	now := time.Now()
	claims := JwtClaims{
		Sub:   subject,
		Role:  role,
		Email: email,
		Name:  name,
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
