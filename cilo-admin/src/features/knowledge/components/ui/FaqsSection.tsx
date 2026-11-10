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
import { createFaq, deleteFaq, listFaqs, updateFaq } from "@/services/faqs";
import { listCategories } from "@/services/categories";
import type { Category, Faq, PaginationMeta } from "@/types";
import { PAGE_SIZE } from "@/utils/config/variables";
import { formatTanggal } from "@/utils/helpers";

const STATUS_OPTIONS: SelectOption[] = [
  { value: "AKTIF", label: "Aktif" },
  { value: "PERLU_TINJAUAN", label: "Perlu Tinjauan" },
  { value: "NONAKTIF", label: "Tidak Aktif" },
];

const STATUS_FILTER_OPTIONS: SelectOption[] = STATUS_OPTIONS;

function faqCategoryName(faq: Faq): string {
  return faq.category?.name ?? faq.category_name ?? "-";
}

export function FaqsSection() {
  const [faqs, setFaqs] = useState<Faq[]>([]);
  const [meta, setMeta] = useState<PaginationMeta | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ type: "success" | "error"; message: string } | null>(null);

  const [searchInput, setSearchInput] = useState("");
  const [query, setQuery] = useState({ search: "", status: "", page: 1 });

  const [categories, setCategories] = useState<Category[]>([]);

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Faq | null>(null);
  const [question, setQuestion] = useState("");
  const [answer, setAnswer] = useState("");
  const [categoryId, setCategoryId] = useState("");
  const [status, setStatus] = useState("AKTIF");
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  const [deleteTarget, setDeleteTarget] = useState<Faq | null>(null);
  const [deleting, setDeleting] = useState(false);

  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    let active = true;
    listFaqs({
      search: query.search || undefined,
      status: query.status || undefined,
      page: query.page,
      page_size: PAGE_SIZE,
    })
      .then((result) => {
        if (!active) return;
        setFaqs(result.items);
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
  }, [query, reloadKey]);

  useEffect(() => {
    const timer = setTimeout(() => {
      setQuery((prev) => ({ ...prev, search: searchInput.trim(), page: 1 }));
    }, 400);
    return () => clearTimeout(timer);
  }, [searchInput]);

  useEffect(() => {
    let active = true;
    listCategories({ page: 1, page_size: 100 })
      .then((result) => {
        if (active) setCategories(result.items);
      })
      .catch(() => {
        // Category select stays empty; FAQ still works without category.
      });
    return () => {
      active = false;
    };
  }, []);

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
    setQuestion("");
    setAnswer("");
    setCategoryId("");
    setStatus("AKTIF");
    setFormError(null);
    setFormOpen(true);
  }

  function openEdit(faq: Faq) {
    setEditing(faq);
    setQuestion(faq.question);
    setAnswer(faq.answer);
    setCategoryId(faq.category_id ?? "");
    setStatus(faq.status);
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
    if (!question.trim()) {
      setFormError("Pertanyaan wajib diisi.");
      return;
    }
    if (!answer.trim()) {
      setFormError("Jawaban wajib diisi.");
      return;
    }
    setSaving(true);
    try {
      const payload = {
        question: question.trim(),
        answer: answer.trim(),
        category_id: categoryId || null,
        status,
      };
      if (editing) {
        await updateFaq(editing.id, payload);
        setNotice({ type: "success", message: "FAQ berhasil diperbarui." });
      } else {
        await createFaq(payload);
        setNotice({ type: "success", message: "FAQ berhasil ditambahkan." });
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
      await deleteFaq(deleteTarget.id);
      setNotice({ type: "success", message: "FAQ berhasil dihapus." });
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
    <div className="rounded-2xl border border-slate-200 bg-white shadow-sm">
      <div className="border-b border-slate-100 p-4">
        {notice ? (
          <Notice
            type={notice.type}
            message={notice.message}
            onClose={() => setNotice(null)}
          />
        ) : null}
        <div className="flex flex-col gap-3 lg:flex-row lg:items-end lg:justify-between">
          <div className="grid flex-1 gap-3 sm:grid-cols-2">
            <Input
              name="faq-search"
              placeholder="Cari pertanyaan atau jawaban..."
              value={searchInput}
              onChange={(event) => setSearchInput(event.target.value)}
            />
            <Select
              name="faq-status"
              placeholder="Semua Status"
              options={STATUS_FILTER_OPTIONS}
              value={query.status}
              onChange={(event) =>
                setQuery((prev) => ({ ...prev, status: event.target.value, page: 1 }))
              }
            />
          </div>
          <Button onClick={openCreate}>
            <Plus className="h-4 w-4" />
            Tambah FAQ
          </Button>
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
          Memuat FAQ...
        </div>
      ) : faqs.length === 0 ? (
        <EmptyState
          title="Belum ada FAQ"
          description="Tambahkan pertanyaan umum beserta jawabannya sebagai sumber chatbot."
          action={
            <Button size="sm" className="mt-2" onClick={openCreate}>
              <Plus className="h-4 w-4" />
              Tambah FAQ
            </Button>
          }
        />
      ) : (
        <>
          <Table>
            <TableHead
              columns={["Pertanyaan", "Kategori", "Diperbarui", "Status", "Aksi"]}
            />
            <TableBody>
              {faqs.map((faq) => (
                <TableRow key={faq.id}>
                  <TableCell className="max-w-sm">
                    <p className="line-clamp-2 font-medium text-slate-900">
                      {faq.question}
                    </p>
                  </TableCell>
                  <TableCell className="text-slate-500">
                    {faqCategoryName(faq)}
                  </TableCell>
                  <TableCell className="whitespace-nowrap text-slate-500">
                    {formatTanggal(faq.updated_at)}
                  </TableCell>
                  <TableCell>
                    <StatusBadge status={faq.status} />
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center gap-1">
                      <button
                        type="button"
                        title="Ubah"
                        onClick={() => openEdit(faq)}
                        className="rounded-lg p-1.5 text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-700"
                      >
                        <Pencil className="h-4 w-4" />
                      </button>
                      <button
                        type="button"
                        title="Hapus"
                        onClick={() => setDeleteTarget(faq)}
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
          <Pagination
            meta={meta}
            disabled={loading}
            onPageChange={(page) => setQuery((prev) => ({ ...prev, page }))}
          />
        </>
      )}

      <Modal
        open={formOpen}
        title={editing ? "Ubah FAQ" : "Tambah FAQ"}
        description="Pertanyaan disimpan dengan embedding agar bisa dicocokkan lewat pencarian vektor."
        onClose={saving ? () => undefined : closeForm}
        footer={
          <>
            <Button variant="secondary" onClick={closeForm} disabled={saving}>
              Batal
            </Button>
            <Button type="submit" form="faq-form" loading={saving}>
              Simpan
            </Button>
          </>
        }
      >
        <form id="faq-form" onSubmit={handleSubmit} className="space-y-4">
          {formError ? (
            <p className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-2.5 text-sm text-rose-700">
              {formError}
            </p>
          ) : null}
          <Input
            label="Pertanyaan"
            name="question"
            placeholder="Contoh: Bagaimana aturan cuti tahunan?"
            value={question}
            onChange={(event) => setQuestion(event.target.value)}
          />
          <Select
            label="Kategori"
            name="category_id"
            placeholder="Tanpa Kategori"
            options={categoryOptions}
            value={categoryId}
            onChange={(event) => setCategoryId(event.target.value)}
          />
          <Textarea
            label="Jawaban"
            name="answer"
            rows={5}
            placeholder="Tulis jawaban lengkap untuk pertanyaan di atas"
            value={answer}
            onChange={(event) => setAnswer(event.target.value)}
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
        title="Hapus FAQ"
        message={`FAQ "${deleteTarget?.question ?? ""}" akan dihapus secara permanen. Lanjutkan?`}
        loading={deleting}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={handleDelete}
      />
    </div>
  );
}
