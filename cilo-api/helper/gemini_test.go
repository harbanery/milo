package helper

import (
	"errors"
	"fmt"
	"testing"
)

func TestIsGeminiLocationUnsupported(t *testing.T) {
	location := &GeminiError{
		Code:    400,
		Status:  "FAILED_PRECONDITION",
		Message: "User location is not supported for the API use.",
	}

	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"typed location error", location, true},
		{"wrapped location error", fmt.Errorf("gemini generateContent failed: %w", location), true},
		{
			"flattened location text",
			errors.New("gemini error 400 FAILED_PRECONDITION: User location is not supported for the API use."),
			true,
		},
		{"other 400", &GeminiError{Code: 400, Status: "INVALID_ARGUMENT", Message: "bad request"}, false},
		{
			"transient upstream failure",
			fmt.Errorf("gemini generateContent failed: gemini request failed: context deadline exceeded"),
			false,
		},
		{"nil error", nil, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsGeminiLocationUnsupported(tc.err); got != tc.want {
				t.Errorf("IsGeminiLocationUnsupported(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
