"use client";

import { useEffect, useMemo, useState, type FormEvent } from "react";
import { Pencil, Plus, RefreshCw, Tags, Trash2 } from "lucide-react";
import { Badge, StatusBadge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { ConfirmDialog } from "@/components/ui/ConfirmDialog";
import { EmptyState } from "@/components/ui/EmptyState";
import { Input } from "@/components/ui/Input";
import { Modal } from "@/components/ui/Modal";
import { Notice } from "@/components/ui/Notice";
import { Select, type SelectOption } from "@/components/ui/Select";
import { Spinner } from "@/components/ui/Spinner";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableRow,
} from "@/components/ui/Table";
import { Textarea } from "@/components/ui/Textarea";
import { getErrorMessage } from "@/lib/http";
import {
  createQuickChat,
  createQuickChatCategory,
  deleteQuickChat,
  deleteQuickChatCategory,
  listQuickChatCategories,
  listQuickChats,
  updateQuickChat,
  updateQuickChatCategory,
} from "@/services/quickChats";
import type { QuickChat, QuickChatCategory } from "@/types";
import { cn } from "@/utils/helpers";

const STATUS_OPTIONS: SelectOption[] = [
  { value: "AKTIF", label: "Aktif" },
  { value: "NONAKTIF", label: "Tidak Aktif" },
];

interface QuickChatFormState {
  categoryId: string;
  shortcut: string;
  title: string;
  message: string;
  status: string;
}

const EMPTY_QUICK_CHAT: QuickChatFormState = {
  categoryId: "",
  shortcut: "",
  title: "",
  message: "",
  status: "AKTIF",
};

export function QuickChatSection() {
  const [quickChats, setQuickChats] = useState<QuickChat[]>([]);
  const [categories, setCategories] = useState<QuickChatCategory[]>([]);
  const [activeCategory, setActiveCategory] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ type: "success" | "error"; message: string } | null>(null);

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<QuickChat | null>(null);
  const [form, setForm] = useState<QuickChatFormState>(EMPTY_QUICK_CHAT);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  const [deleteTarget, setDeleteTarget] = useState<QuickChat | null>(null);
  const [deleting, setDeleting] = useState(false);

  const [tagsOpen, setTagsOpen] = useState(false);

  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    let active = true;
    setLoading(true);
    Promise.all([listQuickChats(), listQuickChatCategories()])
      .then(([quickChatResult, categoryResult]) => {
        if (!active) return;
        setQuickChats(quickChatResult.items);
        setCategories(categoryResult.items);
        setError(null);
      })
      .catch((err: unknown) => {
        if (active) setError(getErrorMessage(err));
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [reloadKey]);

  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => setNotice(null), 4000);
    return () => clearTimeout(timer);
  }, [notice]);

  function refresh() {
    setError(null);
    setReloadKey((key) => key + 1);
  }

  const categoryNameById = useMemo(() => {
    const map = new Map<string, string>();
    categories.forEach((category) => map.set(category.id, category.name));
    return map;
  }, [categories]);

  const filteredQuickChats = useMemo(
    () =>
      activeCategory
        ? quickChats.filter((item) => item.category_id === activeCategory)
        : quickChats,
    [quickChats, activeCategory]
  );

  function openCreate() {
    setEditing(null);
    setForm({ ...EMPTY_QUICK_CHAT, categoryId: activeCategory });
    setFormError(null);
    setFormOpen(true);
  }

  function openEdit(quickChat: QuickChat) {
    setEditing(quickChat);
    setForm({
      categoryId: quickChat.category_id ?? "",
      shortcut: quickChat.shortcut ?? "",
      title: quickChat.title,
      message: quickChat.message,
      status: quickChat.status,
    });
    setFormError(null);
    setFormOpen(true);
  }

  function closeForm() {
    setFormOpen(false);
    setFormError(null);
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setFormError(null);
    if (!form.title.trim()) {
      setFormError("Judul wajib diisi.");
      return;
    }
    if (!form.message.trim()) {
      setFormError("Pesan wajib diisi.");
      return;
    }
    const shortcut = form.shortcut.trim().toLowerCase();
    if (shortcut) {
      if (!shortcut.startsWith("/") || shortcut.includes(" ")) {
        setFormError('Pintasan harus diawali "/" dan tanpa spasi.');
        return;
      }
      if (shortcut.length > 40) {
        setFormError("Pintasan maksimal 40 karakter.");
        return;
      }
    }
    setSaving(true);
    try {
      const payload = {
        category_id: form.categoryId || null,
        shortcut,
        title: form.title.trim(),
        message: form.message.trim(),
        status: form.status,
      };
      if (editing) {
        await updateQuickChat(editing.id, payload);
        setNotice({ type: "success", message: "Chat cepat berhasil diperbarui." });
      } else {
        await createQuickChat(payload);
        setNotice({ type: "success", message: "Chat cepat berhasil ditambahkan." });
      }
      closeForm();
      refresh();
    } catch (err) {
      setFormError(getErrorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete() {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await deleteQuickChat(deleteTarget.id);
      setNotice({ type: "success", message: "Chat cepat berhasil dihapus." });
      setDeleteTarget(null);
      refresh();
    } catch (err) {
      setNotice({ type: "error", message: getErrorMessage(err) });
      setDeleteTarget(null);
    } finally {
      setDeleting(false);
    }
  }

  const categoryOptions: SelectOption[] = categories.map((category) => ({
    value: category.id,
    label: category.name,
  }));

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-slate-900">Chat Cepat</h1>
          <p className="text-sm text-slate-500">
            Tombol pertanyaan siap pakai yang tampil di portal karyawan
          </p>
        </div>
        <div className="flex items-center gap-2">
          <Button variant="secondary" onClick={() => setTagsOpen(true)}>
            <Tags className="h-4 w-4" />
            Kelola Kategori
          </Button>
          <Button onClick={openCreate}>
            <Plus className="h-4 w-4" />
            Tambah Chat Cepat
          </Button>
        </div>
      </div>

      <div className="rounded-2xl border border-slate-200 bg-white shadow-sm">
        <div className="space-y-3 border-b border-slate-100 p-4">
          {notice ? (
            <Notice
              type={notice.type}
              message={notice.message}
              onClose={() => setNotice(null)}
            />
          ) : null}
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => setActiveCategory("")}
              className={cn(
                "rounded-full px-3 py-1 text-xs font-medium transition-colors",
                activeCategory === ""
                  ? "bg-indigo-500 text-white"
                  : "bg-slate-100 text-slate-600 hover:bg-slate-200"
              )}
            >
              Semua
            </button>
            {categories.map((category) => (
              <button
                key={category.id}
                type="button"
                onClick={() => setActiveCategory(category.id)}
                className={cn(
                  "rounded-full px-3 py-1 text-xs font-medium transition-colors",
                  activeCategory === category.id
                    ? "bg-indigo-500 text-white"
                    : "bg-slate-100 text-slate-600 hover:bg-slate-200"
                )}
              >
                {category.name}
              </button>
            ))}
          </div>
        </div>

        {error ? (
          <div className="flex flex-col items-center gap-3 px-4 py-12 text-center">
            <p className="text-sm text-rose-600">{error}</p>
            <Button variant="secondary" size="sm" onClick={refresh}>
              <RefreshCw className="h-3.5 w-3.5" />
              Coba Lagi
            </Button>
          </div>
        ) : loading ? (
          <div className="flex items-center justify-center gap-2 py-16 text-sm text-slate-500">
            <Spinner />
            Memuat chat cepat...
          </div>
        ) : filteredQuickChats.length === 0 ? (
          <EmptyState
            title="Belum ada chat cepat"
            description="Tambahkan pertanyaan siap pakai agar pengguna cepat memulai percakapan."
            action={
              <Button size="sm" className="mt-2" onClick={openCreate}>
                <Plus className="h-4 w-4" />
                Tambah Chat Cepat
              </Button>
            }
          />
        ) : (
          <Table>
            <TableHead
              columns={["Judul", "Pesan", "Pintasan", "Kategori", "Dipakai", "Status", "Aksi"]}
            />
            <TableBody>
              {filteredQuickChats.map((quickChat) => (
                <TableRow key={quickChat.id}>
                  <TableCell className="font-medium text-slate-900">
                    {quickChat.title}
                  </TableCell>
                  <TableCell className="max-w-md">
                    <p className="line-clamp-2 text-slate-500">
                      {quickChat.message}
                    </p>
                  </TableCell>
                  <TableCell>
                    {quickChat.shortcut ? (
                      <code className="rounded-md bg-slate-100 px-1.5 py-0.5 text-xs font-medium text-indigo-700">
                        {quickChat.shortcut}
                      </code>
                    ) : (
                      <span className="text-slate-400">-</span>
                    )}
                  </TableCell>
                  <TableCell>
                    {quickChat.category_id ? (
                      <Badge tone="sky">
                        {categoryNameById.get(quickChat.category_id) ?? "-"}
                      </Badge>
                    ) : (
                      <span className="text-slate-400">-</span>
                    )}
                  </TableCell>
                  <TableCell className="text-slate-500">
                    {quickChat.usage_count ?? 0}x
                  </TableCell>
                  <TableCell>
                    <StatusBadge status={quickChat.status} />
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center gap-1">
                      <button
                        type="button"
                        title="Ubah"
                        onClick={() => openEdit(quickChat)}
                        className="rounded-lg p-1.5 text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-700"
                      >
                        <Pencil className="h-4 w-4" />
                      </button>
                      <button
                        type="button"
                        title="Hapus"
                        onClick={() => setDeleteTarget(quickChat)}
                        className="rounded-lg p-1.5 text-rose-500 transition-colors hover:bg-rose-50"
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </div>

      <Modal
        open={formOpen}
        title={editing ? "Ubah Chat Cepat" : "Tambah Chat Cepat"}
        onClose={saving ? () => undefined : closeForm}
        footer={
          <>
            <Button variant="secondary" onClick={closeForm} disabled={saving}>
              Batal
            </Button>
            <Button type="submit" form="quick-chat-form" loading={saving}>
              Simpan
            </Button>
          </>
        }
      >
        <form id="quick-chat-form" onSubmit={handleSubmit} className="space-y-4">
          {formError ? (
            <p className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-2.5 text-sm text-rose-700">
              {formError}
            </p>
          ) : null}
          <Input
            label="Judul"
            name="title"
            placeholder="Contoh: Aturan cuti tahunan"
            value={form.title}
            onChange={(event) =>
              setForm((prev) => ({ ...prev, title: event.target.value }))
            }
          />
          <Textarea
            label="Pesan"
            name="message"
            rows={3}
            placeholder="Contoh: Bagaimana aturan cuti tahunan di perusahaan?"
            value={form.message}
            onChange={(event) =>
              setForm((prev) => ({ ...prev, message: event.target.value }))
            }
          />
          <Select
            label="Kategori (opsional)"
            name="category_id"
            placeholder="Tanpa Kategori"
            options={categoryOptions}
            value={form.categoryId}
            onChange={(event) =>
              setForm((prev) => ({ ...prev, categoryId: event.target.value }))
            }
          />
          <Input
            label="Pintasan (opsional)"
            name="shortcut"
            placeholder="/uu-27-ringkas"
            value={form.shortcut}
            onChange={(event) =>
              setForm((prev) => ({ ...prev, shortcut: event.target.value }))
            }
          />
          <p className="-mt-2 text-xs text-slate-400">
            Bila diisi, mengirim teks pintasan ini di portal langsung dibalas
            pesan ini (tanpa AI) dan menaikkan hitungan pemakaian.
          </p>
          <Select
            label="Status"
            name="status"
            options={STATUS_OPTIONS}
            value={form.status}
            onChange={(event) =>
              setForm((prev) => ({ ...prev, status: event.target.value }))
            }
          />
        </form>
      </Modal>

      <QuickChatCategoryModal
        open={tagsOpen}
        categories={categories}
        onClose={() => setTagsOpen(false)}
        onChanged={refresh}
      />

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Hapus Chat Cepat"
        message={`Chat cepat "${deleteTarget?.title ?? ""}" akan dihapus secara permanen. Lanjutkan?`}
        loading={deleting}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={handleDelete}
      />
    </div>
  );
}

/** Tag manager for cilo.quick_chat_categories (Master Chat Cepat filter). */
function QuickChatCategoryModal({
  open,
  categories,
  onClose,
  onChanged,
}: {
  open: boolean;
  categories: QuickChatCategory[];
  onClose: () => void;
  onChanged: () => void;
}) {
  const [name, setName] = useState("");
  const [sortOrder, setSortOrder] = useState("0");
  const [editingId, setEditingId] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<QuickChatCategory | null>(null);

  useEffect(() => {
    if (open) {
      setName("");
      setSortOrder(String(categories.length));
      setEditingId(null);
      setError(null);
    }
    // Reset only when the modal opens.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);

  function startEdit(category: QuickChatCategory) {
    setEditingId(category.id);
    setName(category.name);
    setSortOrder(String(category.sort_order));
    setError(null);
  }

  function resetForm() {
    setEditingId(null);
    setName("");
    setSortOrder(String(categories.length));
    setError(null);
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) {
      setError("Nama kategori wajib diisi.");
      return;
    }
    const parsedSort = Number.parseInt(sortOrder, 10);
    if (Number.isNaN(parsedSort)) {
      setError("Urutan harus berupa angka.");
      return;
    }
    setSaving(true);
    try {
      if (editingId) {
        await updateQuickChatCategory(editingId, {
          name: trimmed,
          sort_order: parsedSort,
        });
      } else {
        await createQuickChatCategory({ name: trimmed, sort_order: parsedSort });
      }
      resetForm();
      onChanged();
    } catch (err) {
      setError(getErrorMessage(err));
    } finally {
      setSaving(false);
    }
  }

  async function handleDelete() {
    if (!deleteTarget) return;
    setSaving(true);
    try {
      await deleteQuickChatCategory(deleteTarget.id);
      setDeleteTarget(null);
      onChanged();
    } catch (err) {
      setError(getErrorMessage(err));
      setDeleteTarget(null);
    } finally {
      setSaving(false);
    }
  }

  return (
    <>
      <Modal
        open={open}
        title="Kategori Chat Cepat"
        description="Tag filter untuk Master Chat Cepat."
        onClose={onClose}
      >
        <form onSubmit={handleSubmit} className="space-y-4">
          {error ? (
            <p className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-2.5 text-sm text-rose-700">
              {error}
            </p>
          ) : null}
          <div className="flex items-end gap-2">
            <div className="flex-1">
              <Input
                label="Nama"
                name="quick-chat-category-name"
                placeholder="Contoh: Kepegawaian"
                value={name}
                onChange={(event) => setName(event.target.value)}
              />
            </div>
            <div className="w-24">
              <Input
                label="Urutan"
                name="quick-chat-category-sort"
                type="number"
                min={0}
                value={sortOrder}
                onChange={(event) => setSortOrder(event.target.value)}
              />
            </div>
            <Button type="submit" loading={saving}>
              {editingId ? "Ubah" : "Tambah"}
            </Button>
            {editingId ? (
              <Button type="button" variant="secondary" onClick={resetForm}>
                Batal
              </Button>
            ) : null}
          </div>
          {categories.length === 0 ? (
            <p className="py-4 text-center text-sm text-slate-500">
              Belum ada kategori chat cepat.
            </p>
          ) : (
            <div className="divide-y divide-slate-100 rounded-xl border border-slate-100">
              {categories.map((category) => (
                <div
                  key={category.id}
                  className="flex items-center justify-between gap-3 px-3 py-2"
                >
                  <div>
                    <p className="text-sm font-medium text-slate-800">
                      {category.name}
                    </p>
                    <p className="text-xs text-slate-400">
                      Urutan {category.sort_order}
                    </p>
                  </div>
                  <div className="flex items-center gap-1">
                    <button
                      type="button"
                      title="Ubah"
                      onClick={() => startEdit(category)}
                      className="rounded-lg p-1.5 text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-700"
                    >
                      <Pencil className="h-4 w-4" />
                    </button>
                    <button
                      type="button"
                      title="Hapus"
                      onClick={() => setDeleteTarget(category)}
                      className="rounded-lg p-1.5 text-rose-500 transition-colors hover:bg-rose-50"
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </form>
      </Modal>

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Hapus Kategori Chat Cepat"
        message={`Kategori "${deleteTarget?.name ?? ""}" akan dihapus. Kategori yang masih dipakai chat cepat tidak dapat dihapus.`}
        loading={saving}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={handleDelete}
      />
    </>
  );
}
