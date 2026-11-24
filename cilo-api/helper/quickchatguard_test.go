package helper

import (
	"strings"
	"testing"
)

// TestQuickChatCategoryHiddenExpr memastikan guard SQL permukaan chat memuat
// kedua aturan fix-list DROID.md: kategori master data NONAKTIF menyembunyikan
// tag, dan kategori tanpa knowledge base aktif (dokumen/FAQ AKTIF) juga
// menyembunyikan tag beserta quick chat di dalamnya.
func TestQuickChatCategoryHiddenExpr(t *testing.T) {
	cases := []struct {
		name string
		alias string
	}{
		{name: "alias qcc", alias: "qcc"},
		{name: "alias lain", alias: "qc_cat"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expr := QuickChatCategoryHiddenExpr(tc.alias)

			// Relasi nama tag <-> kategori master data memakai alias yang
			// diberikan (tidak ada alias default yang bocor).
			if !strings.Contains(expr, "LOWER("+tc.alias+".name)") {
				t.Errorf("ekspresi harus memakai alias %q untuk nama tag", tc.alias)
			}
			if strings.Contains(expr, "LOWER(qcc.name)") && tc.alias != "qcc" {
				t.Errorf("ekspresi tidak boleh membocorkan alias default qcc")
			}

			// Aturan lama: kategori master data NONAKTIF menyembunyikan tag.
			if !strings.Contains(expr, "cat.status <> 'AKTIF'") {
				t.Error("guard harus menyembunyikan tag saat kategori terkait NONAKTIF")
			}

			// Aturan baru: tag hanya tampil bila kategori AKTIF memiliki
			// knowledge base aktif — minimal satu dokumen AKTIF atau FAQ AKTIF.
			if !strings.Contains(expr, "kbdoc.status = 'AKTIF'") {
				t.Error("guard harus menghitung dokumen berstatus AKTIF sebagai knowledge base")
			}
			if !strings.Contains(expr, "kbfaq.status = 'AKTIF'") {
				t.Error("guard harus menghitung FAQ berstatus AKTIF sebagai knowledge base")
			}
			if !strings.Contains(expr, "OR NOT EXISTS") {
				t.Error("tag tanpa kategori AKTIF ber-knowledge base harus disembunyikan (NOT EXISTS)")
			}

			// Baris terhapus lembut tidak pernah dihitung.
			for _, soft := range []string{"cat.deleted_at IS NULL", "kbdoc.deleted_at IS NULL", "kbfaq.deleted_at IS NULL"} {
				if !strings.Contains(expr, soft) {
					t.Errorf("guard harus menyaring soft delete: %s", soft)
				}
			}
		})
	}
}
