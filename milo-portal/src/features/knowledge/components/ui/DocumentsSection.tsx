"use client";

import { useEffect, useState, type ChangeEvent, type FormEvent } from "react";
import { ExternalLink, Plus, RefreshCw, Trash2 } from "lucide-react";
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
  createDocument,
  deleteDocument,
  listDocuments,
  reindexDocument,
} from "@/services/documents";
import { listAllCategories } from "@/services/categories";
import type { Category, DocumentItem, PaginationMeta } from "@/types";
import { formatBytes, formatTanggal } from "@/utils/helpers";

const DOCUMENT_STATUS_OPTIONS: SelectOption[] = [
  { value: "PERLU_DIPROSES", label: "Perlu Diproses" },
  { value: "DIPROSES", label: "Diproses" },
  { value: "AKTIF", label: "Aktif" },
  { value: "NONAKTIF", label: "Tidak Aktif" },
  { value: "GAGAL", label: "Gagal" },
];

// DROID.md: unggah dokumen maksimal 10 MB; ekstensi PPTX, PDF, TXT, DOCX,
// XLSX (fix-list terbaru: "kembalikan word dan excel").
const MAX_FILE_SIZE = 10 * 1024 * 1024;

function documentCategoryName(document: DocumentItem): string {
  return document.category?.name ?? document.category_name ?? "-";
}

export function DocumentsSection() {
  const [documents, setDocuments] = useState<DocumentItem[]>([]);
  const [meta, setMeta] = useState<PaginationMeta | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ type: "success" | "error"; message: string } | null>(null);

  const [searchInput, setSearchInput] = useState("");
  const [query, setQuery] = useState({
    search: "",
    category_id: "",
    status: "",
    page: 1,
  });

  const [categories, setCategories] = useState<Category[]>([]);

  const [uploadOpen, setUploadOpen] = useState(false);
  const [file, setFile] = useState<File | null>(null);
  const [title, setTitle] = useState("");
  const [categoryId, setCategoryId] = useState("");
  const [version, setVersion] = useState("v1.0");
  const [description, setDescription] = useState("");
  const [uploading, setUploading] = useState(false);
  const [uploadError, setUploadError] = useState<string | null>(null);

  const [deleteTarget, setDeleteTarget] = useState<DocumentItem | null>(null);
  const [deleting, setDeleting] = useState(false);
  const [actionId, setActionId] = useState<string | null>(null);

  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    let active = true;
    listDocuments({
      search: query.search || undefined,
      category_id: query.category_id || undefined,
      status: query.status || undefined,
      page: query.page,
    })
      .then((result) => {
        if (!active) return;
        setDocuments(result.items);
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
    listAllCategories()
      .then((categories) => {
        if (active) setCategories(categories);
      })
      .catch(() => {
        // Category filter stays empty; list still works.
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

  function resetUploadForm() {
    setFile(null);
    setTitle("");
    setCategoryId("");
    setVersion("v1.0");
    setDescription("");
    setUploadError(null);
  }

  function closeUploadModal() {
    setUploadOpen(false);
    resetUploadForm();
  }

  function handleFileChange(event: ChangeEvent<HTMLInputElement>) {
    const selected = event.target.files?.[0] ?? null;
    setUploadError(null);
    if (selected && selected.size > MAX_FILE_SIZE) {
      setFile(null);
      setUploadError("Ukuran berkas maksimal 10 MB.");
      return;
    }
    setFile(selected);
  }

  async function handleUpload(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setUploadError(null);
    if (!file) {
      setUploadError("Pilih berkas terlebih dahulu.");
      return;
    }
    if (!title.trim()) {
      setUploadError("Judul dokumen wajib diisi.");
      return;
    }
    if (!categoryId) {
      setUploadError("Pilih kategori dokumen.");
      return;
    }
    setUploading(true);
    try {
      await createDocument({
        file,
        title: title.trim(),
        category_id: categoryId,
        version: version.trim() || "v1.0",
        description: description.trim() || undefined,
      });
      closeUploadModal();
      setNotice({
        type: "success",
        message: "Dokumen berhasil diunggah dan masuk antrean indeks.",
      });
      setQuery((prev) => ({ ...prev, page: 1 }));
      refresh();
    } catch (err) {
      setUploadError(getErrorMessage(err));
    } finally {
      setUploading(false);
    }
  }

  async function handleReindex(document: DocumentItem) {
    setActionId(document.id);
    try {
      await reindexDocument(document.id);
      setNotice({
        type: "success",
        message: `Dokumen "${document.title}" dijadwalkan untuk indeks ulang.`,
      });
      refresh();
    } catch (err) {
      setNotice({ type: "error", message: getErrorMessage(err) });
    } finally {
      setActionId(null);
    }
  }

  async function handleDelete() {
    if (!deleteTarget) return;
    setDeleting(true);
    try {
      await deleteDocument(deleteTarget.id);
      setNotice({ type: "success", message: "Dokumen berhasil dihapus." });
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
          <div className="grid flex-1 gap-3 sm:grid-cols-3">
            <Input
              name="document-search"
              placeholder="Cari nama dokumen..."
              value={searchInput}
              onChange={(event) => setSearchInput(event.target.value)}
            />
            <Select
              name="document-category"
              placeholder="Semua Kategori"
              options={categoryOptions}
              value={query.category_id}
              onChange={(event) =>
                setQuery((prev) => ({
                  ...prev,
                  category_id: event.target.value,
                  page: 1,
                }))
              }
            />
            <Select
              name="document-status"
              placeholder="Semua Status"
              options={DOCUMENT_STATUS_OPTIONS}
              value={query.status}
              onChange={(event) =>
                setQuery((prev) => ({ ...prev, status: event.target.value, page: 1 }))
              }
            />
          </div>
          <Button onClick={() => setUploadOpen(true)}>
            <Plus className="h-4 w-4" />
            Unggah Dokumen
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
          Memuat dokumen...
        </div>
      ) : documents.length === 0 ? (
        <EmptyState
          title="Belum ada dokumen"
          description="Unggah dokumen PDF, DOC, DOCX, XLS, XLSX, atau TXT sebagai sumber jawaban chatbot."
          action={
            <Button size="sm" className="mt-2" onClick={() => setUploadOpen(true)}>
              <Plus className="h-4 w-4" />
              Unggah Dokumen
            </Button>
          }
        />
      ) : (
        <>
          <Table>
            <TableHead
              columns={[
                "Nama Dokumen",
                "Kategori",
                "Versi",
                "Ukuran",
                "Terakhir Diperbarui",
                "Status",
                "Aksi",
              ]}
            />
            <TableBody>
              {documents.map((document) => (
                <TableRow key={document.id}>
                  <TableCell className="max-w-xs">
                    <p className="font-medium text-slate-900">{document.title}</p>
                    <p className="truncate text-xs text-slate-400">
                      {document.file_name}
                    </p>
                  </TableCell>
                  <TableCell className="text-slate-500">
                    {documentCategoryName(document)}
                  </TableCell>
                  <TableCell className="whitespace-nowrap text-slate-500">
                    {document.version}
                  </TableCell>
                  <TableCell className="whitespace-nowrap text-slate-500">
                    {formatBytes(document.size_bytes)}
                  </TableCell>
                  <TableCell className="whitespace-nowrap text-slate-500">
                    {formatTanggal(document.updated_at)}
                  </TableCell>
                  <TableCell>
                    <StatusBadge status={document.status} />
                  </TableCell>
                  <TableCell>
                    <div className="flex items-center gap-1">
                      {document.file_url ? (
                        <a
                          href={document.file_url}
                          target="_blank"
                          rel="noopener noreferrer"
                          title="Lihat / unduh dokumen"
                          className="rounded-lg p-1.5 text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-700"
                        >
                          <ExternalLink className="h-4 w-4" />
                        </a>
                      ) : null}
                      <button
                        type="button"
                        title="Indeks ulang"
                        disabled={actionId === document.id}
                        onClick={() => handleReindex(document)}
                        className="rounded-lg p-1.5 text-slate-500 transition-colors hover:bg-slate-100 hover:text-slate-700 disabled:cursor-not-allowed disabled:opacity-50"
                      >
                        <RefreshCw
                          className={`h-4 w-4 ${
                            actionId === document.id ? "animate-spin" : ""
                          }`}
                        />
                      </button>
                      <button
                        type="button"
                        title="Hapus"
                        onClick={() => setDeleteTarget(document)}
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
        open={uploadOpen}
        title="Unggah Dokumen"
        description="PPTX, PDF, TXT, DOCX (Word), atau XLSX (Excel) hingga 10 MB."
        onClose={closeUploadModal}
        footer={
          <>
            <Button variant="secondary" onClick={closeUploadModal} disabled={uploading}>
              Batal
            </Button>
            <Button
              type="submit"
              form="upload-document-form"
              loading={uploading}
            >
              Unggah
            </Button>
          </>
        }
      >
        <form id="upload-document-form" onSubmit={handleUpload} className="space-y-4">
          {uploadError ? (
            <p className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-2.5 text-sm text-rose-700">
              {uploadError}
            </p>
          ) : null}
          <div className="flex flex-col gap-1.5">
            <label htmlFor="document-file" className="text-sm font-medium text-slate-700">
              Berkas
            </label>
            <input
              id="document-file"
              name="file"
              type="file"
              accept=".pptx,.pdf,.txt,.docx,.xlsx"
              onChange={handleFileChange}
              className="w-full cursor-pointer rounded-lg border border-slate-200 bg-white px-3 py-2 text-sm text-slate-600 file:mr-3 file:rounded-md file:border-0 file:bg-indigo-50 file:px-3 file:py-1.5 file:text-xs file:font-medium file:text-indigo-600"
            />
            {file ? (
              <p className="text-xs text-slate-400">
                {file.name} &middot; {formatBytes(file.size)}
              </p>
            ) : null}
          </div>
          <Input
            label="Judul"
            name="title"
            placeholder="Contoh: SOP Cuti Tahunan"
            value={title}
            onChange={(event) => setTitle(event.target.value)}
          />
          <Select
            label="Kategori"
            name="category_id"
            placeholder="Pilih kategori"
            options={categoryOptions}
            value={categoryId}
            onChange={(event) => setCategoryId(event.target.value)}
          />
          <Input
            label="Versi"
            name="version"
            placeholder="v1.0"
            value={version}
            onChange={(event) => setVersion(event.target.value)}
          />
          <Textarea
            label="Deskripsi"
            name="description"
            rows={3}
            placeholder="Deskripsi singkat isi dokumen (opsional)"
            value={description}
            onChange={(event) => setDescription(event.target.value)}
          />
        </form>
      </Modal>

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Hapus Dokumen"
        message={`Dokumen "${deleteTarget?.title ?? ""}" beserta hasil indeksnya akan dihapus secara permanen. Lanjutkan?`}
        loading={deleting}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={handleDelete}
      />
    </div>
  );
}
