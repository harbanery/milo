package helper

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"
)

// signLessToken builds an unsigned JWT (header.payload.no-signature) whose
// payload decodes without verification, like the external C-Office token.
func signLessToken(t *testing.T, payload map[string]any) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	body := base64.RawURLEncoding.EncodeToString(raw)
	return header + "." + body + "."
}

func TestDecodeMobileToken(t *testing.T) {
	t.Run("flat droid body", func(t *testing.T) {
		token := signLessToken(t, map[string]any{
			"fullname": "ARIF RACHMAN",
			"email":    "arif.rachman@kci.id",
			"nik":      "1990",
			"userRole": 2,
		})
		claims, err := DecodeMobileToken(token)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if claims.Fullname != "ARIF RACHMAN" || claims.Email != "arif.rachman@kci.id" ||
			claims.NIK != "1990" || claims.UserRole != 2 {
			t.Fatalf("unexpected claims: %+v", claims)
		}
	})

	t.Run("nested coffice data body", func(t *testing.T) {
		token := signLessToken(t, map[string]any{
			"data": map[string]any{
				"fullname": "BUDI SANTOSO",
				"email":    "budi@kci.id",
				"nik":      "1991",
			},
		})
		claims, err := DecodeMobileToken(token)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if claims.NIK != "1991" || claims.Fullname != "BUDI SANTOSO" {
			t.Fatalf("unexpected claims: %+v", claims)
		}
	})

	// DROID.md fix-list (token bypass user): the REAL lumen-jwt SSO C-Office
	// token carries the identity in the standard claims — sub = NIK,
	// name = fullname — with no nik/fullname/email fields at all.
	t.Run("lumen-jwt standard claims body", func(t *testing.T) {
		token := signLessToken(t, map[string]any{
			"iss":  "lumen-jwt",
			"sub":  "1990",
			"name": "ARIF RACHMAN",
			"iat":  1794982871,
			"exp":  1796278871,
			"menu": nil,
			"type": nil,
			"sts":  2345,
		})
		claims, err := DecodeMobileToken(token)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if claims.NIK != "1990" || claims.Fullname != "ARIF RACHMAN" {
			t.Fatalf("unexpected claims: %+v", claims)
		}
		if claims.Email != "" {
			t.Fatalf("lumen-jwt has no email, got %q", claims.Email)
		}
	})

	t.Run("numeric sub as nik", func(t *testing.T) {
		token := signLessToken(t, map[string]any{"iss": "lumen-jwt", "sub": 1990, "name": "BUDI"})
		claims, err := DecodeMobileToken(token)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if claims.NIK != "1990" {
			t.Fatalf("numeric sub must map to the nik, got %q", claims.NIK)
		}
	})

	t.Run("explicit nik wins over sub", func(t *testing.T) {
		token := signLessToken(t, map[string]any{
			"nik": "0199", "sub": "9999", "fullname": "ARIF", "name": "IGNORED",
		})
		claims, err := DecodeMobileToken(token)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if claims.NIK != "0199" || claims.Fullname != "ARIF" {
			t.Fatalf("flat fields must win over standard claims: %+v", claims)
		}
	})

	t.Run("missing nik rejected", func(t *testing.T) {
		token := signLessToken(t, map[string]any{"fullname": "NO NIK", "email": "x@kci.id"})
		_, err := DecodeMobileToken(token)
		if err == nil {
			t.Fatal("expected error for missing nik")
		}
		if !errors.Is(err, ErrMobileTokenPayload) {
			t.Fatalf("expected ErrMobileTokenPayload, got: %v", err)
		}
	})

	t.Run("garbage token rejected", func(t *testing.T) {
		if _, err := DecodeMobileToken("not-a-jwt"); err == nil {
			t.Fatal("expected error for malformed token")
		}
	})
}

func TestFirstName(t *testing.T) {
	cases := map[string]string{
		"ARIF RACHMAN":    "Arif",
		"arif rachman":    "Arif",
		"budi":            "Budi",
		"  bUDI santoso ": "Budi",
		"":                "",
		"   ":             "",
	}
	for input, want := range cases {
		if got := FirstName(input); got != want {
			t.Errorf("FirstName(%q) = %q, want %q", input, got, want)
		}
	}
}
