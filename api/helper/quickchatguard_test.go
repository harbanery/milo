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
		name  string
		alias string
	}{
		{name: "alias qcc", alias: "qcc"},
		{name: "alias lain", alias: "qc_cat"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expr := QuickChatCategoryHiddenExpr(tc.alias)

			// Regression: seluruh guard HARUS dibungkus kurung — pemanggil
			// menyisipkannya sebagai "AND NOT <expr>". Tanpa kurung luar,
			// AND mengikat lebih kuat dari OR sehingga cabang
			// "OR NOT EXISTS(...)" meloloskan baris tombstone/soft-delete
			// melewati filter (fix-list !IMPORTANT "_deleted_at_ masih
			// muncul di welcome dan chat").
			if !strings.HasPrefix(expr, "(") || !strings.HasSuffix(expr, ")") {
				t.Error("guard harus berupa boolean dalam kurung agar aman digabung dengan AND NOT")
			}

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

			// Fix-list terbaru: master kategori bernama tombstone
			// ([_deleted_at_]/_deleted_on_) tidak menjaga tag tetap tampil.
			if !strings.Contains(expr, SoftDeleteMarkerExpr("cat", "name")) {
				t.Error("guard harus mengabaikan kategori master yang namanya membawa penanda tombstone")
			}
		})
	}
}

// TestSoftDeleteMarkerExpr memastikan predikat penanda tombstone menangkap
// kedua varian marker ("_deleted_at_" dari DROID.md terbaru dan
// "_deleted_on_<epoch>" yang dipakai repository) pada alias.kolom yang benar.
func TestSoftDeleteMarkerExpr(t *testing.T) {
	cases := []struct {
		name   string
		alias  string
		column string
	}{
		{name: "shortcut quick chat", alias: "qc", column: "shortcut"},
		{name: "nama kategori quick chat", alias: "qcc", column: "name"},
		{name: "nama kategori master", alias: "cat", column: "name"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			expr := SoftDeleteMarkerExpr(tc.alias, tc.column)
			for _, marker := range []string{"_deleted_at_", "_deleted_on_"} {
				if !strings.Contains(expr, tc.alias+"."+tc.column+" LIKE '%"+marker+"%'") {
					t.Errorf("predikat harus menangkap marker %q pada %s.%s", marker, tc.alias, tc.column)
				}
			}
			if !strings.HasPrefix(expr, "(") || !strings.HasSuffix(expr, ")") {
				t.Error("predikat harus berupa boolean dalam kurung agar aman digabung dengan AND NOT")
			}
		})
	}
}

// TestSoftDeleteMarkerWhere memastikan versi GORM menghasilkan clause NOT
// LIKE beserta argumen pattern untuk kedua marker.
func TestSoftDeleteMarkerWhere(t *testing.T) {
	clause, args := SoftDeleteMarkerWhere("name")
	if !strings.Contains(clause, "name NOT LIKE ?") || strings.Count(clause, "NOT LIKE") != 2 {
		t.Errorf("clause harus memuat dua 'name NOT LIKE ?', didapat: %s", clause)
	}
	for _, pattern := range []string{"%_deleted_at_%", "%_deleted_on_%"} {
		found := false
		for _, arg := range args {
			if arg == pattern {
				found = true
			}
		}
		if !found {
			t.Errorf("args harus memuat pattern %q", pattern)
		}
	}
	if len(args) != 2 {
		t.Errorf("args harus berisi tepat dua marker, didapat %d", len(args))
	}
}

// TestHasSoftDeleteMarker memastikan cek sisi Go menangkap kedua marker dan
// melewatkan nama bersih.
func TestHasSoftDeleteMarker(t *testing.T) {
	positive := []string{
		"Cuti_deleted_on_1763980000",
		"Cuti_deleted_at_1763980000",
		"/cuti_deleted_on_1763980000",
	}
	for _, value := range positive {
		if !HasSoftDeleteMarker(value) {
			t.Errorf("nilai %q harus terdeteksi membawa penanda tombstone", value)
		}
	}
	negative := []string{"Cuti", "Kepegawaian & HR", "/cuti", "deleted", "on_delete_trigger"}
	for _, value := range negative {
		if HasSoftDeleteMarker(value) {
			t.Errorf("nilai %q tidak boleh terdeteksi sebagai tombstone", value)
		}
	}
}
