package main

import (
	"reflect"
	"strings"
	"testing"
)

// docs/score.md §4.2 + §7 checklist "Ukur dulu": -golden parses
// docs/knowledge/golden-set.md rows ("N. pertanyaan | kunci | sumber") and
// extracts the expected sources — quoted doc titles (ellipsis trimmed),
// bare `dok TM` tokens, FAQ expectations, and FALLBACK (out-of-topic) rows
// (the marker may sit in the key OR the source column).
func TestParseGoldenSet(t *testing.T) {
	fence := strings.Repeat("`", 3)
	content := strings.Join([]string{
		"# Golden Set — header",
		"",
		fence,
		"pertanyaan | kunci jawaban singkat | sumber yang benar (dokumen/FAQ)",
		fence,
		"",
		`1. Apa itu CTOD? | sistem data operasi | dok "Panduan CTOD KAI Commuter" / FAQ AKTIF`,
		`7. Apa isi laporan harian CTOD? | realisasi perjalanan | dok "Panduan CTOD: Laporan..." halaman 1, BAB I`,
		`35. Apa itu time management? | merencanakan alokasi waktu | FAQ TM AKTIF / dok TM`,
		`40. Bagaimana cara membuat rendang? | FALLBACK | —`,
		"",
	}, "\n")
	rows := parseGoldenSet(content)
	if len(rows) != 4 {
		t.Fatalf("expected 4 rows, got %d (%+v)", len(rows), rows)
	}

	first := rows[0]
	if first.Number != 1 || first.Question != "Apa itu CTOD?" {
		t.Fatalf("row 1 misparsed: %+v", first)
	}
	if !first.ExpectsFAQ || first.ExpectsFallback {
		t.Fatalf("row 1 should expect FAQ and not fallback: %+v", first)
	}
	if !reflect.DeepEqual(first.Fragments, []string{"panduan ctod kai commuter"}) {
		t.Fatalf("row 1 fragments = %v", first.Fragments)
	}

	abbreviated := rows[1]
	if !reflect.DeepEqual(abbreviated.Fragments, []string{"panduan ctod: laporan"}) {
		t.Fatalf("row 7 fragments (ellipsis must be trimmed) = %v", abbreviated.Fragments)
	}

	tm := rows[2]
	if len(tm.Fragments) != 1 || tm.Fragments[0] != "tm" {
		t.Fatalf("row 35 bare `dok TM` fragment = %v", tm.Fragments)
	}
	if !titleMatchesFragments("Panduan Time Management untuk Karyawan", tm.Fragments) {
		t.Fatalf("'tm' fragment must match the Time Management title")
	}
	if titleMatchesFragments("Panduan CTOD KAI Commuter", tm.Fragments) {
		t.Fatalf("'tm' fragment must not match unrelated titles")
	}

	oot := rows[3]
	if !oot.ExpectsFallback {
		t.Fatalf("row 40 must be flagged out-of-topic: %+v", oot)
	}
}

func TestTitleMatchesFragments(t *testing.T) {
	cases := []struct {
		title     string
		fragments []string
		want      bool
	}{
		{"PKWT, Cuti, Lembur, dan Pesangon", []string{"pkwt, cuti, lembur, dan pesangon"}, true},
		{"Panduan CTOD: Laporan dan Pemanfaatan Data", []string{"panduan ctod: laporan"}, true},
		{"Waktu Kerja dan Lembur", []string{"cuti dan waktu istirahat"}, false},
		{"Panduan Time Management untuk Karyawan", []string{"time management"}, true},
		{"Some Title", []string{""}, false},
	}
	for _, tc := range cases {
		if got := titleMatchesFragments(tc.title, tc.fragments); got != tc.want {
			t.Errorf("titleMatchesFragments(%q, %v) = %v, want %v", tc.title, tc.fragments, got, tc.want)
		}
	}
}
