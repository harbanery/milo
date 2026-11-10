"use client";

import { useEffect, useState, type FormEvent } from "react";
import { Pencil, Plus, RefreshCw, Star, Trash2 } from "lucide-react";
import { Badge, StatusBadge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { ConfirmDialog } from "@/components/ui/ConfirmDialog";
import { EmptyState } from "@/components/ui/EmptyState";
import { Input } from "@/components/ui/Input";
import { Modal } from "@/components/ui/Modal";
import { Notice } from "@/components/ui/Notice";
import { Pagination } from "@/components/ui/Pagination";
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
import { Toggle } from "@/components/ui/Toggle";
import { getErrorMessage } from "@/lib/http";
import {
  createCategory,
  deleteCategory,
  listCategories,
  updateCategory,
} from "@/services/categories";
import type { Category, PaginationMeta } from "@/types";
import { PAGE_SIZE } from "@/utils/config/variables";

const STATUS_OPTIONS: SelectOption[] = [
  { value: "AKTIF", label: "Aktif" },
  { value: "NONAKTIF", label: "Tidak Aktif" },
];

interface CategoryFormState {
  code: string;
  name: string;
  contactName: string;
  phone: string;
  serviceHours: string;
  description: string;
  status: string;
  color: string;
  icon: string;
  isDefault: boolean;
}

const EMPTY_FORM: CategoryFormState = {
  code: "",
  name: "",
  contactName: "",
  phone: "",
  serviceHours: "",
  description: "",
  status: "AKTIF",
  color: "",
  icon: "",
  isDefault: false,
};

export function CategorySection() {
  const [categories, setCategories] = useState<Category[]>([]);
  const [meta, setMeta] = useState<PaginationMeta | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ type: "success" | "error"; message: string } | null>(null);

  const [page, setPage] = useState(1);

  const [formOpen, setFormOpen] = useState(false);
  const [editing, setEditing] = useState<Category | null>(null);
  const [form, setForm] = useState<CategoryFormState>(EMPTY_FORM);
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);

  const [deleteTarget, setDeleteTarget] = useState<Category | null>(null);
  const [deleting, setDeleting] = useState(false);

  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    let active = true;
    listCategories({ page, page_size: PAGE_SIZE })
      .then((result) => {
        if (!active) return;
        setCategories(result.items);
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
    setForm(EMPTY_FORM);
    setFormError(null);
    setFormOpen(true);
  }

  function openEdit(category: Category) {
    setEditing(category);
    setForm({
      code: category.code ?? "",
      name: category.name,
      contactName: category.contact_name ?? "",
      phone: category.phone ?? "",
      serviceHours: category.service_hours ?? "",
      description: category.description ?? "",
      status: category.status,
      color: category.color ?? "",
      icon: category.icon ?? "",
      isDefault: category.is_default,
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
    if (!form.name.trim()) {
      setFormError("Nama kategori wajib diisi.");
      return;
    }
    if (!form.contactName.trim()) {
      setFormError("Nama kontak (PIC) wajib diisi.");
      return;
    }
    setSaving(true);
    try {
      const payload = {
        code: form.code.trim(),
        name: form.name.trim(),
        contact_name: form.contactName.trim(),
        phone: form.phone.trim(),
        service_hours: form.serviceHours.trim(),
        description: form.description.trim(),
        status: form.status,
        color: form.color.trim(),
        icon: form.icon.trim(),
        is_default: form.isDefault,
      };
      if (editing) {
        await updateCategory(editing.id, payload);
        setNotice({ type: "success", message: "Kategori berhasil diperbarui." });
      } else {
        await createCategory(payload);
        setNotice({ type: "success", message: "Kategori berhasil ditambahkan." });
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
      await deleteCategory(deleteTarget.id);
      setNotice({ type: "success", message: "Kategori berhasil dihapus." });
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
          <h1 className="text-xl font-semibold text-slate-900">Kategori</h1>
          <p className="text-sm text-slate-500">
            Kategori dokumen & FAQ sekaligus kartu kontak di portal
          </p>
        </div>
        <Button onClick={openCreate}>
          <Plus className="h-4 w-4" />
          Tambah Kategori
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
            Memuat kategori...
          </div>
        ) : categories.length === 0 ? (
          <EmptyState
            title="Belum ada kategori"
            description="Tambahkan kategori seperti HRD, IT Helpdesk, atau Payroll."
            action={
              <Button size="sm" className="mt-2" onClick={openCreate}>
                <Plus className="h-4 w-4" />
                Tambah Kategori
              </Button>
            }
          />
        ) : (
          <>
            <Table>
              <TableHead
                columns={[
                  "Kode",
                  "Nama",
                  "PIC & Jam Layanan",
                  "No Telp",
                  "Status",
                  "Aksi",
                ]}
              />
              <TableBody>
                {categories.map((category) => (
                  <TableRow key={category.id}>
                    <TableCell>
                      <span className="rounded-md bg-slate-100 px-2 py-1 font-mono text-xs font-medium text-slate-600">
                        {category.code || "-"}
                      </span>
                    </TableCell>
                    <TableCell>
                      <div className="flex items-center gap-2">
                        <span className="font-medium text-slate-900">
                          {category.name}
                        </span>
                        {category.is_default ? (
                          <Badge tone="indigo">
                            <Star className="mr-1 h-3 w-3" />
                            Default
                          </Badge>
                        ) : null}
                      </div>
                      <p className="line-clamp-1 max-w-xs text-xs text-slate-400">
                        {category.description || "-"}
                      </p>
                    </TableCell>
                    <TableCell className="text-slate-500">
                      <p>{category.contact_name || "-"}</p>
                      <p className="text-xs text-slate-400">
                        {category.service_hours || "-"}
                      </p>
                    </TableCell>
                    <TableCell className="whitespace-nowrap text-slate-500">
                      {category.phone || "-"}
                    </TableCell>
                    <TableCell>
                      <StatusBadge status={category.status} />
                    </TableCell>
                    <TableCell>
                      <div className="flex items-center gap-1">
                        <button
                          type="button"
                          title="Ubah"
                          onClick={() => openEdit(category)}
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
        title={editing ? "Ubah Kategori" : "Tambah Kategori"}
        onClose={saving ? () => undefined : closeForm}
        footer={
          <>
            <Button variant="secondary" onClick={closeForm} disabled={saving}>
              Batal
            </Button>
            <Button type="submit" form="category-form" loading={saving}>
              Simpan
            </Button>
          </>
        }
      >
        <form id="category-form" onSubmit={handleSubmit} className="space-y-4">
          {formError ? (
            <p className="rounded-xl border border-rose-200 bg-rose-50 px-4 py-2.5 text-sm text-rose-700">
              {formError}
            </p>
          ) : null}
          <div className="grid gap-4 sm:grid-cols-2">
            <Input
              label="Kode"
              name="code"
              placeholder="KAT-005 (kosongkan untuk otomatis)"
              value={form.code}
              onChange={(event) =>
                setForm((prev) => ({ ...prev, code: event.target.value }))
              }
            />
            <Input
              label="Nama"
              name="name"
              placeholder="Contoh: HRD"
              value={form.name}
              onChange={(event) =>
                setForm((prev) => ({ ...prev, name: event.target.value }))
              }
            />
          </div>
          <Input
            label="Nama Kontak (PIC)"
            name="contact_name"
            placeholder="Contoh: Bapak Budi Santoso"
            value={form.contactName}
            onChange={(event) =>
              setForm((prev) => ({ ...prev, contactName: event.target.value }))
            }
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input
              label="No Telp"
              name="phone"
              placeholder="Contoh: 0812-3456-7890"
              value={form.phone}
              onChange={(event) =>
                setForm((prev) => ({ ...prev, phone: event.target.value }))
              }
            />
            <Input
              label="Jam Layanan"
              name="service_hours"
              placeholder="Senin - Jumat, 08:00 - 17:00 WIB"
              value={form.serviceHours}
              onChange={(event) =>
                setForm((prev) => ({ ...prev, serviceHours: event.target.value }))
              }
            />
          </div>
          <Textarea
            label="Deskripsi"
            name="description"
            rows={3}
            placeholder="Deskripsi singkat kategori (opsional)"
            value={form.description}
            onChange={(event) =>
              setForm((prev) => ({ ...prev, description: event.target.value }))
            }
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <Input
              label="Warna (opsional)"
              name="color"
              placeholder="#1E3A8A"
              value={form.color}
              onChange={(event) =>
                setForm((prev) => ({ ...prev, color: event.target.value }))
              }
            />
            <Input
              label="Ikon (opsional)"
              name="icon"
              placeholder="users"
              value={form.icon}
              onChange={(event) =>
                setForm((prev) => ({ ...prev, icon: event.target.value }))
              }
            />
          </div>
          <Select
            label="Status"
            name="status"
            options={STATUS_OPTIONS}
            value={form.status}
            onChange={(event) =>
              setForm((prev) => ({ ...prev, status: event.target.value }))
            }
          />
          <Toggle
            label="Kategori Default"
            description="Dipakai sebagai kartu kontak cadangan saat tidak ada kategori yang cocok"
            checked={form.isDefault}
            onChange={(value) =>
              setForm((prev) => ({ ...prev, isDefault: value }))
            }
            disabled={saving}
          />
        </form>
      </Modal>

      <ConfirmDialog
        open={deleteTarget !== null}
        title="Hapus Kategori"
        message={`Kategori "${deleteTarget?.name ?? ""}" akan dihapus. Kategori yang masih memiliki dokumen atau FAQ tidak dapat dihapus.`}
        loading={deleting}
        onCancel={() => setDeleteTarget(null)}
        onConfirm={handleDelete}
      />
    </div>
  );
}
