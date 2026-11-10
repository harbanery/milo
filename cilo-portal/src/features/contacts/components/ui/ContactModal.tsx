"use client";

import { useEffect, useState } from "react";
import { Phone, UserRound } from "lucide-react";
import { EmptyState } from "@/components/ui/EmptyState";
import { Modal } from "@/components/ui/Modal";
import { Spinner } from "@/components/ui/Spinner";
import { getApiErrorMessage } from "@/lib/http";
import { portalService } from "@/services/portal";
import type { Contact } from "@/types";

/**
 * "Kartu Kontak" — contact cards from GET /v1/portal/contacts.
 * Opened from the header button or via a contact citation chip.
 */
export function ContactModal({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const [contacts, setContacts] = useState<Contact[]>([]);
  const [status, setStatus] = useState<"loading" | "ready" | "error">("loading");
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    let active = true;
    const load = async () => {
      try {
        const data = await portalService.contacts();
        if (!active) return;
        setContacts(data ?? []);
        setError(null);
        setStatus("ready");
      } catch (err) {
        if (!active) return;
        setError(getApiErrorMessage(err, "Gagal memuat daftar kontak."));
        setStatus("error");
      }
    };
    void load();
    return () => {
      active = false;
    };
  }, [open]);

  return (
    <Modal
      open={open}
      onClose={onClose}
      title="Kartu Kontak"
      description="Hubungi tim terkait untuk bantuan lebih lanjut."
    >
      {status === "loading" ? (
        <div className="flex justify-center py-8">
          <Spinner className="size-6 text-indigo-500" />
        </div>
      ) : error ? (
        <EmptyState
          icon={<Phone className="size-6" />}
          title="Gagal memuat kontak"
          description={error}
        />
      ) : contacts.length === 0 ? (
        <EmptyState
          icon={<Phone className="size-6" />}
          title="Belum ada kontak"
          description="Daftar kontak akan tampil di sini."
        />
      ) : (
        <div className="grid gap-3 sm:grid-cols-2">
          {contacts.map((contact) => (
            <div
              key={contact.id}
              className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm"
            >
              <div className="flex items-center gap-3">
                <div className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-indigo-50 text-indigo-600">
                  <UserRound className="size-5" aria-hidden />
                </div>
                <div className="min-w-0">
                  <p className="truncate text-sm font-semibold text-slate-900">
                    {contact.name}
                  </p>
                  {contact.contact_name && (
                    <p className="truncate text-xs text-slate-500">
                      {contact.contact_name}
                    </p>
                  )}
                  {contact.description && (
                    <p className="truncate text-xs text-slate-400">
                      {contact.description}
                    </p>
                  )}
                </div>
              </div>
              {contact.service_hours && (
                <p className="mt-3 text-xs text-slate-500">
                  {contact.service_hours}
                </p>
              )}
              {contact.phone && (
                <a
                  href={`tel:${contact.phone}`}
                  className="mt-3 flex items-center gap-2 rounded-xl bg-slate-50 px-3 py-2 text-sm font-medium text-indigo-600 transition-colors hover:bg-indigo-50"
                >
                  <Phone className="size-4" aria-hidden />
                  {contact.phone}
                </a>
              )}
            </div>
          ))}
        </div>
      )}
    </Modal>
  );
}
