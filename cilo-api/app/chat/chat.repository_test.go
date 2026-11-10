package chat

import "testing"

func TestTagNameMatchesCategory(t *testing.T) {
	cases := []struct {
		name     string
		tag      string
		category string
		want     bool
	}{
		{"exact", "Kepegawaian", "Kepegawaian", true},
		{"case and space insensitive", "  kepegawaian  ", "KEPEGAWAIAN", true},
		{"tag contained in category", "Kepegawaian", "Kepegawaian & HR", true},
		{"category contained in tag", "Kepegawaian & HR", "Kepegawaian", true},
		{"umum tag does not match HR category", "Umum", "Kepegawaian & HR", false},
		{"unrelated", "Kepegawaian", "Penggajian", false},
		{"short tag only matches exactly", "HR", "Kepegawaian & HR", false},
		{"short tag exact match", "HR", "HR", true},
		{"empty tag", "", "Kepegawaian & HR", false},
		{"empty category", "Kepegawaian", "", false},
	}

	for _, testCase := range cases {
		got := tagNameMatchesCategory(testCase.tag, testCase.category)
		if got != testCase.want {
			t.Errorf("%s: tagNameMatchesCategory(%q, %q) = %v, want %v",
				testCase.name, testCase.tag, testCase.category, got, testCase.want)
		}
	}
}
