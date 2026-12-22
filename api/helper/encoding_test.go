package helper

import "testing"

// DROID.md fix-list ("tolong untuk dokumen, symbol seperti ini (â†’,atau
// lainnya), tolong diperbaiki jadi symbol"): extracted document text whose
// UTF-8 bytes were decoded as Windows-1252 must come back as real symbols,
// while clean text (with or without legitimate Unicode) stays untouched.
func TestRepairMojibake(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		// "→" (E2 86 92) misdecoded as cp1252 -> "â†’".
		{"arrow", "Gaji â†’ dipotong 10%", "Gaji → dipotong 10%"},
		// "—" (E2 80 94) -> "â€”".
		{"em dash", "Klaim â€” maksimal 14 hari", "Klaim — maksimal 14 hari"},
		// "’" (E2 80 99) -> "â€™".
		{"right single quote", "donâ€™t worry", "don’t worry"},
		// "“" (E2 80 9C) -> "â€œ" and "”" (E2 80 9D) -> "â€\u009d"
		// (0x9D is an undefined cp1252 slot, decoded as the C1 control).
		{"double quotes", "â€œkutipanâ€\u009d resmi", "“kutipan” resmi"},
		// "…" (E2 80 A6) -> "â€¦" and "•" (E2 80 A2) -> "â€¢".
		{"ellipsis and bullet", "rincianâ€¦ â€¢ syarat", "rincian… • syarat"},
		// Non-breaking space (C2 A0) -> "Â\u00a0".
		{"nbsp", "HakÂ\u00a0pegawai", "Hak\u00a0pegawai"},
		// Mixed: several broken symbols in one sentence.
		{"mixed", "Pasal 5 â€“ gaji â†’ â€œpesangonâ€\u009d", "Pasal 5 – gaji → “pesangon”"},
		// Clean Indonesian text passes through untouched.
		{"clean ascii", "Panduan PKWT karyawan magang", "Panduan PKWT karyawan magang"},
		// Clean text with legitimate symbols stays as-is: the cp1252
		// round-trip is invalid UTF-8 here, so the original is kept.
		{"clean symbols", "Cuti — dan cuti khusus – dibayar", "Cuti — dan cuti khusus – dibayar"},
		// Accented Latin text is representable but does not round-trip as
		// valid UTF-8, so it must survive unchanged.
		{"clean accent", "café makan siang", "café makan siang"},
		// Empty string.
		{"empty", "", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RepairMojibake(tc.in); got != tc.want {
				t.Fatalf("RepairMojibake(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
