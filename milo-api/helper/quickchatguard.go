package helper

import "strings"

// softDeleteMarkers are the tombstone substrings a unique field carries once
// its row is soft-deleted ("{value}_deleted_on_{epoch}", DROID.md fix-list
// terbaru). DROID.md juga menulis penanda itu sebagai "[_deleted_at_]" —
// kedua varian dihitung supaya penanda lama maupun baru selalu tertangkap.
var softDeleteMarkers = []string{"_deleted_at_", "_deleted_on_"}

// SoftDeleteMarkerExpr returns a plain-SQL predicate over "<alias>.<column>"
// that is TRUE when the value carries a soft-delete tombstone marker
// (DROID.md fix-list terbaru: "apabila ada [_deleted_at_] di nama/shortcut
// maka tidak ditampilkan"). Callers embed it as "AND NOT <expr>".
func SoftDeleteMarkerExpr(alias string, column string) string {
	parts := make([]string, 0, len(softDeleteMarkers))
	for _, marker := range softDeleteMarkers {
		parts = append(parts, alias+"."+column+" LIKE '%"+marker+"%'")
	}
	return "(" + strings.Join(parts, " OR ") + ")"
}

// SoftDeleteMarkerWhere is the GORM-model counterpart of
// SoftDeleteMarkerExpr for unqualified columns: it returns a "NOT LIKE"
// condition plus its bind args so model queries (Where(cond, args...))
// skip tombstone-marked names with the same two-marker rule.
func SoftDeleteMarkerWhere(column string) (string, []interface{}) {
	clauses := make([]string, 0, len(softDeleteMarkers))
	args := make([]interface{}, 0, len(softDeleteMarkers))
	for _, marker := range softDeleteMarkers {
		clauses = append(clauses, column+" NOT LIKE ?")
		args = append(args, "%"+marker+"%")
	}
	return strings.Join(clauses, " AND "), args
}

// HasSoftDeleteMarker reports whether a Go-side value (a loaded name or
// shortcut) carries a tombstone marker — the in-memory twin of the SQL
// SoftDeleteMarkerExpr for filtering already-loaded rows.
func HasSoftDeleteMarker(value string) bool {
	for _, marker := range softDeleteMarkers {
		if strings.Contains(value, marker) {
			return true
		}
	}
	return false
}

// quickChatGuardNameMatch is the NAME relation between a Master Chat Cepat
// category (quick chat group) and a master data category: equal ignoring
// case, or either name containing the other while the quick-chat tag is at
// least 3 characters ("Kepegawaian" ~ "Kepegawaian & HR"). The two tables
// are NOT related in the DB — this mirrors the Go-side
// tagNameMatchesCategory relation.
//
// tagAlias is the SQL alias of the quick_chat_categories row (e.g. "qcc").
// The returned fragment is a parenthesized boolean over that alias.
func quickChatGuardNameMatch(tagAlias string) string {
	return `(LOWER(cat.name) = LOWER(` + tagAlias + `.name)
	   OR (char_length(BTRIM(` + tagAlias + `.name)) >= 3
	       AND (strpos(LOWER(cat.name), LOWER(BTRIM(` + tagAlias + `.name))) > 0
	            OR strpos(LOWER(` + tagAlias + `.name), LOWER(cat.name)) > 0)))`
}

// QuickChatCategoryHiddenExpr is the chat-surface visibility guard of a
// Master Chat Cepat category (quick chat group) and, through it, of the
// quick chats grouped under it. DROID.md fix-list rules combined:
//
//   - "apabila kategori master data tidak aktif maka kategori quick chat
//     juga tidak muncul": a name-related master category with status
//     <> 'AKTIF' hides the tag;
//   - fix-list terbaru: "apabila knowledge base statusnya aktif maka
//     kategori master data, quick chat groups/categories, dan quick chat
//     muncul, jika tidak ada knowledge base dari kategori tersebut maka ...
//     tidak muncul" — a tag only stays visible when a name-related AKTIF
//     master category owns an ACTIVE knowledge base, i.e. at least one
//     document with status 'AKTIF' OR one FAQ with status 'AKTIF' in that
//     category (soft-deleted rows never count). A tag whose AKTIF category
//     carries no active knowledge base — or a tag with no master
//     counterpart at all — is hidden from the chat surfaces.
//   - fix-list terbaru: "pastikan juga tidak tampil jika master data
//     kategori ada yang [_deleted_at_]" — a master category whose NAME
//     carries a tombstone marker never relates to a tag: it can neither
//     keep the tag visible nor be counted as its AKTIF/KB counterpart.
//
// Quick chats WITHOUT a quick-chat category are not gated by this
// expression (they carry no category, so the knowledge-base rule is
// vacuous); callers keep them under the synthetic "Lainnya" bucket.
//
// The expression is plain SQL (PostgreSQL) so raw-SQL repositories in both
// the chat and quickchat packages can embed it. Returns a boolean SQL
// expression: TRUE = hidden.
func QuickChatCategoryHiddenExpr(tagAlias string) string {
	// A master category is only "there" when it is not soft-deleted AND its
	// name carries no tombstone marker (belt-and-suspenders on top of the
	// deleted_at column: a restored row that kept its tombstoned name must
	// not surface either).
	catVisible := `cat.deleted_at IS NULL
	  AND NOT ` + SoftDeleteMarkerExpr("cat", "name")
	// The whole guard MUST be parenthesized: callers embed it as
	// "AND NOT <expr>". Without the outer parens SQL binds AND tighter than
	// OR, so "... AND NOT EXISTS(A) OR NOT EXISTS(B)" let every row without
	// an AKTIF knowledge-base master bypass the deleted_at / tombstone
	// filters entirely (the "_deleted_at_ names still surface in welcome
	// and chat" report, DROID.md fix-list !IMPORTANT).
	return `(
EXISTS (
	SELECT 1 FROM milo.categories cat
	WHERE ` + quickChatGuardNameMatch(tagAlias) + `
	  AND ` + catVisible + `
	  AND cat.status <> 'AKTIF')
OR NOT EXISTS (
	SELECT 1 FROM milo.categories cat
	WHERE ` + quickChatGuardNameMatch(tagAlias) + `
	  AND ` + catVisible + `
	  AND cat.status = 'AKTIF'
	  AND (EXISTS (SELECT 1 FROM milo.documents kbdoc
	               WHERE kbdoc.category_id = cat.id
	                 AND kbdoc.deleted_at IS NULL
	                 AND kbdoc.status = 'AKTIF')
	   OR EXISTS (SELECT 1 FROM milo.faqs kbfaq
	              WHERE kbfaq.category_id = cat.id
	                AND kbfaq.deleted_at IS NULL
	                AND kbfaq.status = 'AKTIF'))))`
}
