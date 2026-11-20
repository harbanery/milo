import { query } from "../pool";

// Master-category → quick-chat-category mirror (DROID.md fix-list terbaru:
// "untuk admin, apabila ada perubahan CRUD dari kategori master data, maka
// kategori quick chat juga (walaupun tidak related di DB)").
//
// cilo.categories and cilo.quick_chat_categories share no foreign key — the
// mirror link is the case-insensitive NAME (exact match keeps the sync
// deterministic; the looser containment relation cilo-api uses for chip
// visibility would make a rename ambiguous). Create/rename/delete of a
// master category is reflected into the quick chat categories so the chat
// chips always follow the master data.
//
// STATUS changes are deliberately NOT mirrored: cilo-api filters the chat
// surfaces live by the master category's status ("apabila kategori master
// data tidak aktif maka kategori quick chat juga tidak muncul" +
// "quick chat yang ada di kategori quick chat tidak muncul"), so
// reactivating the master category restores the chips instantly without a
// compensating insert here.

/** Create the mirrored quick chat category of a freshly created master
 *  category. An existing same-named tag (made via Master Chat Cepat) is
 *  kept as-is; soft-deleted same-named tags count as absent. */
export async function mirrorMasterCreate(name: string): Promise<void> {
  const existing = await query<{ id: string }>(
    `SELECT id FROM cilo.quick_chat_categories WHERE LOWER(name) = LOWER($1) AND deleted_at IS NULL LIMIT 1`,
    [name]
  );
  if (existing.rows.length > 0) return;
  await query(
    `INSERT INTO cilo.quick_chat_categories (name, sort_order, created_at)
     VALUES (
       $1,
       (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM cilo.quick_chat_categories),
       NOW()
     )`,
    [name]
  );
}

/** Rename the mirrored quick chat category when its master category is
 *  renamed. Categories that predate this mirror get their tag created on
 *  first rename (same effect as re-saving the master category). A rename
 *  onto an already-taken tag name is skipped — the names unique constraint
 *  wins and the old tag keeps standing on its own. Soft-deleted tags count
 *  as absent (their names were freed at delete time anyway). */
export async function mirrorMasterRename(oldName: string, newName: string): Promise<void> {
  if (oldName.trim().toLowerCase() === newName.trim().toLowerCase()) return;
  const taken = await query<{ id: string }>(
    `SELECT id FROM cilo.quick_chat_categories WHERE LOWER(name) = LOWER($1) AND deleted_at IS NULL LIMIT 1`,
    [newName]
  );
  if (taken.rows.length > 0) return;
  const linked = await query<{ id: string }>(
    `UPDATE cilo.quick_chat_categories SET name = $2
     WHERE id = (SELECT id FROM cilo.quick_chat_categories WHERE LOWER(name) = LOWER($1) AND deleted_at IS NULL LIMIT 1)
     RETURNING id`,
    [oldName, newName]
  );
  if (linked.rows.length === 0) {
    await mirrorMasterCreate(newName);
  }
}

/** Soft delete (GORM deleted_at semantics, no hard delete) the mirrored quick
 *  chat category of a deleted master category. The FK to quick_chats never
 *  fires now — chips keep their category_id but the tag disappears from
 *  every deleted_at-filtered list; the unique name keeps its value and gains
 *  the "_deleted_on_<epoch>" tombstone suffix (DROID.md fix-list terbaru:
 *  {value}_deleted_on_{timestamp}), freeing the slot for reuse. */
export async function mirrorMasterDelete(name: string): Promise<void> {
  await query(
    `UPDATE cilo.quick_chat_categories
     SET deleted_at = NOW(), name = name || '_deleted_on_' || (EXTRACT(EPOCH FROM NOW()))::BIGINT::TEXT
     WHERE LOWER(name) = LOWER($1) AND deleted_at IS NULL`,
    [name]
  );
}
