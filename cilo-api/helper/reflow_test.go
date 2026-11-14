package helper

import (
	"strings"
	"testing"
)

func TestReflowTextLinePerWord(t *testing.T) {
	// The pathology seen in production: every word on its own line.
	raw := "[page 1]\n\nBASIS\n\nPENGETAHUAN\n\nCILO\n\n·\n\nPEMUTUSAN\n\nHUBUNGAN\n\nKERJA\n\nPanduan\n\nPesangon\n\nBesaran\n\npesangon\n\npekerja\ntetap\n\ndelapan\n\nbulan\n\nupah.\n\nSisa\n\ncuti\ndibayar.\n"
	got := ReflowText(raw)

	if strings.Contains(got, "\n\nBASIS\n") || strings.Contains(got, "BASIS\n\nPENGETAHUAN") {
		t.Fatalf("line-per-word breakage survived: %q", got)
	}
	if !strings.Contains(got, "BASIS PENGETAHUAN CILO · PEMUTUSAN HUBUNGAN KERJA Panduan Pesangon") {
		t.Fatalf("words were not joined into flowing prose: %q", got)
	}
	if !strings.Contains(got, "delapan bulan upah.") {
		t.Fatalf("sentence should end at the period: %q", got)
	}
	if !strings.HasPrefix(got, "[page 1]\n\n") {
		t.Fatalf("page marker must stay its own paragraph: %q", got)
	}
	if strings.Contains(got, "\r") {
		t.Fatalf("CRLF must be normalized: %q", got)
	}
}

func TestReflowTextFlowingTextUntouched(t *testing.T) {
	raw := "Panduan CTOD\n\nCommuter Train Operation Data adalah sistem data operasi KAI Commuter yang terintegrasi secara nasional dan realtime.\n\nSistem ini mencatat pergerakan kereta setiap hari."
	got := ReflowText(raw)
	if got != raw {
		t.Fatalf("already-flowing text must be returned unchanged:\n got: %q\nwant: %q", got, raw)
	}
}

func TestReflowTextShortInputsKept(t *testing.T) {
	// Too few lines to detect the pathology: returned as-is (only CRLF kept).
	raw := "Satu\nDua\nTiga"
	if got := ReflowText(raw); got != raw {
		t.Fatalf("short input changed: %q", got)
	}
	if got := ReflowText(""); got != "" {
		t.Fatalf("empty input must stay empty: %q", got)
	}
}

func TestReflowTextSentenceBoundaries(t *testing.T) {
	raw := "Berapa\nbesarnya\npesangon?\n\nPesangon\ndihitung\ndari\nupah\ndasar.\n\nTerima\nkasih"
	got := ReflowText(raw)
	want := "Berapa besarnya pesangon?\n\nPesangon dihitung dari upah dasar.\n\nTerima kasih"
	if got != want {
		t.Fatalf("boundary handling:\n got: %q\nwant: %q", got, want)
	}
}
