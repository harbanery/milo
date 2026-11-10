"use client";

import { useEffect, useState, type FormEvent } from "react";
import { Pencil, Plus, RefreshCw, Trash2 } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { ConfirmDialog } from "@/components/ui/ConfirmDialog";
import { EmptyState } from "@/components/ui/EmptyState";
import { Input } from "@/components/ui/Input";
import { Modal } from "@/components/ui/Modal";
import { Notice } from "@/components/ui/Notice";
import { Pagination } from "@/components/ui/Pagination";
import { Select, type SelectOption } from "@/components/ui/Select";
import { Spinner } from "@/components/ui/Spinner";
import { StatusBadge } from "@/components/ui/Badge";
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
  deleteQuickChat,
  listQuickChats,
  updateQuickChat,
} from "@/services/quickChats";
import type { PaginationMeta, QuickChat } from "@/types";
import { PAGE_SIZE } from "@/utils/config/variables";

const STATUS_OPTIONS: SelectOption[] = [
  { value: "active", label: "Aktif" },
  { value: "inactive", label: "Tidak Aktif" },
];

export function QuickChatSection() {
  const [quickChats, setQuickChats] = useState<QuickChat[]>([]);
  const [meta, setMeta] = useState<PaginationMeta | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ type: "success" | "error"; message: string } | null>(null);

  const [page, setPage] = useState(1);

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<QuickChat | null>(null);
  const [label, setLabel] = useState("");
  const [prompt, setPrompt] = useState("");
  const [shortcut, setShortcut] = useState("");
  const [answer, setAnswer] = useState("");
  const [sortOrder, setSortOrder] = useState("1");
  const [status, setStatus] = useState("active");
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  const [deleteTarget, setDeleteTarget] = useState<QuickChat | null>(null);
  const [deleting, setDeleting] = useState(false);

  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    let active = true;
    listQuickChats({ page, page_size: PAGE_SIZE })
      .then((result) => {
        if (!active) return;
        setQuickChats(result.items);
        setMeta(result.meta);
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
  }, [page, reloadKey]);

  useEffect(() => {
    if (!notice) return;
    const timer = setTimeout(() => setNotice(null), 4000);
    return () => clearTimeout(timer);
  }, [notice]);

  function refresh() {
    setError(null);
    setLoading(true);
    setReloadKey((key) => key + 1);
  }

  function openCreate() {
    setEditing(null);
    setLabel("");
    setPrompt("");
    setShortcut("");
    setAnswer("");
    setSortOrder(String((quickChats.length ?? 0) + 1));
    setStatus("active");
    setFormError(null);
    setFormOpen(true);
  }

  function openEdit(quickChat: QuickChat) {
    setEditing(quickChat);
    setLabel(quickChat.label);
    setPrompt(quickChat.prompt);
    setShortcut(quickChat.shortcut ?? "");
    setAnswer(quickChat.answer ?? "");
    setSortOrder(String(quickChat.sort_order));
    setStatus(quickChat.status);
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
    if (!label.trim()) {
      setFormError("Label wajib diisi.");
      return;
    }
    if (!prompt.trim()) {
      setFormError("Prompt wajib diisi.");
      return;
    }
    const trimmedShortcut = shortcut.trim().toLowerCase();
    const trimmedAnswer = answer.trim();
    if (trimmedShortcut) {
      if (!trimmedShortcut.startsWith("/") || trimmedShortcut.includes(" ")) {
        setFormError('Pintasan harus diawali "/" dan tanpa spasi.');
        return;
      }
      if (trimmedShortcut.length > 40) {
        setFormError("Pintasan maksimal 40 karakter.");
        return;
      }
      if (!trimmedAnswer) {
        setFormError("Balasan instan wajib diisi bila pintasan diisi.");
        return;
      }
    }
    const parsedSortOrder = Number.parseInt(sortOrder, 10);
    if (Number.isNaN(parsedSortOrder) || parsedSortOrder < 0) {
      setFormError("Urutan harus berupa angka 0 atau lebih.");
      return;
    }
    setSaving(true);
    try {
      const payload = {
        label: label.trim(),
        prompt: prompt.trim(),
        shortcut: trimmedShortcut,
        answer: trimmedAnswer,
        sort_order: parsedSortOrder,
        status,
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

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-slate-900">Chat Cepat</h1>
          <p className="text-sm text-slate-500">
            Tombol pertanyaan siap pakai yang tampil di portal karyawan
          </p>
        </div>
        <Button onClick={openCreate}>
          <Plus className="h-4 w-4" />
          Tambah Chat Cepat
        </Button>
      </div>

      <div className="rounded-2xl border border-slate-200 bg-white shadow-sm">
        <div className="border-b border-slate-100 p-4">
          {notice ? (
            <Notice
              type={notice.type}
              message={notice.message}
              onClose={() => setNotice(null)}
            />
          ) : null}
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
        ) : quickChats.length === 0 ? (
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
          <>
            <Table>
              <TableHead
                columns={["Label", "Prompt", "Pintasan", "Dipakai", "Urutan", "Status", "Aksi"]}
              />
              <TableBody>
                {quickChats.map((quickChat) => (
                  <TableRow key={quickChat.id}>
                    <TableCell className="font-medium text-slate-900">
                      {quickChat.label}
                    </TableCell>
                    <TableCell className="max-w-md">
                      <p className="line-clamp-2 text-slate-500">
                        {quickChat.prompt}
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
                    <TableCell className="text-slate-500">
                      {quickChat.usage_count ?? 0}x
                    </TableCell>
                    <TableCell className="text-slate-500">
                      {quickChat.sort_order}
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
            <Pagination meta={meta} disabled={loading} onPageChange={setPage} />
          </>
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
            label="Label"
            name="label"
            placeholder="Contoh: Aturan cuti tahunan"
            value={label}
            onChange={(event) => setLabel(event.target.value)}
          />
          <Textarea
            label="Prompt"
            name="prompt"
            rows={3}
            placeholder="Contoh: Bagaimana aturan cuti tahunan di perusahaan?"
            value={prompt}
            onChange={(event) => setPrompt(event.target.value)}
          />
          <Input
            label="Pintasan (opsional)"
            name="shortcut"
            placeholder="/salam"
            value={shortcut}
            onChange={(event) => setShortcut(event.target.value)}
          />
          <p className="-mt-2 text-xs text-slate-400">
            Bila diisi, mengirim teks pintasan ini di portal langsung dibalas
            balasan instan (tanpa AI) dan menaikkan hitungan pemakaian.
          </p>
          <Textarea
            label="Balasan Instan (wajib bila pintasan diisi)"
            name="answer"
            rows={3}
            placeholder="Balasan templat yang dikirim saat pintasan dipakai"
            value={answer}
            onChange={(event) => setAnswer(event.target.value)}
          />
          <Input
            label="Urutan"
            name="sort_order"
            type="number"
            min={0}
            placeholder="1"
            value={sortOrder}
            onChange={(event) => setSortOrder(event.target.value)}
          />
          <Select
            label="Status"
            name="status"
            options={STATUS_OPTIONS}
            value={status}
            onChange={(event) => setStatus(event.target.value)}
          />
        </form>
      </Modal>

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Hapus Chat Cepat"
        message={`Chat cepat "${deleteTarget?.label ?? ""}" akan dihapus secara permanen. Lanjutkan?`}
        loading={deleting}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={handleDelete}
      />
    </div>
  );
}
