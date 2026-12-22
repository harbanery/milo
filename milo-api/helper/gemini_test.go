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

// docs/my_concern.md §3.8 (jawaban terpotong batas token): finishReason
// kandidat pertama diekstrak ke GeminiUsage sehingga pemanggil tahu kapan
// harus menjalankan continuation pass ("MAX_TOKENS").
func TestExtractGenerateResultFinishReason(t *testing.T) {
	response := GeminiGenerateResponse{}
	response.Candidates = append(response.Candidates, struct {
		Content struct {
			Parts []struct {
				Text string `json:"text"`
			} `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason,omitempty"`
	}{})
	response.Candidates[0].Content.Parts = append(response.Candidates[0].Content.Parts, struct {
		Text string `json:"text"`
	}{"jawaban panjang yang terpotong"})
	response.Candidates[0].FinishReason = "MAX_TOKENS"

	usage := extractGenerateResult(response)
	if usage.Text != "jawaban panjang yang terpotong" {
		t.Fatalf("text = %q, want the joined candidate text", usage.Text)
	}
	if usage.FinishReason != "MAX_TOKENS" {
		t.Fatalf("finishReason = %q, want MAX_TOKENS", usage.FinishReason)
	}

	empty := extractGenerateResult(GeminiGenerateResponse{})
	if empty.FinishReason != "" {
		t.Fatalf("finishReason tanpa kandidat = %q, want kosong", empty.FinishReason)
	}
}

// docs/score.md §3.4 (opsional reranker LLM-1): ParseRerankReply turns the
// model's bare ranked number list into 0-based indexes, dropping junk,
// out-of-range numbers, and duplicates.
func TestParseRerankReply(t *testing.T) {
	cases := []struct {
		name  string
		reply string
		count int
		want  []int
	}{
		{"ranked list", "3,1,5", 6, []int{2, 0, 4}},
		{"spaced multi-line", " 2, 4 \n", 5, []int{1, 3}},
		{"prose wrapper kept digits only", "Jawaban: 1,3", 4, []int{0, 2}},
		{"none relevant", "0", 5, []int{}},
		{"out of range dropped", "1,9,2", 2, []int{0, 1}},
		{"duplicates dropped", "2,2,1", 3, []int{1, 0}},
		{"garbage", "maaf tidak bisa", 3, []int{}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseRerankReply(tc.reply, tc.count)
			if len(got) != len(tc.want) {
				t.Fatalf("ParseRerankReply(%q, %d) = %v, want %v", tc.reply, tc.count, got, tc.want)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Fatalf("ParseRerankReply(%q, %d) = %v, want %v", tc.reply, tc.count, got, tc.want)
				}
			}
		})
	}
}
