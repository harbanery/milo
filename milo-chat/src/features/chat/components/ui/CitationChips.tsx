"use client";

import { useState } from "react";
import { ExternalLink, Phone } from "lucide-react";
import { Badge } from "@/components/ui/Badge";
import type { Citation } from "@/types";
import { cn, formatScore } from "@/utils/helpers";

/** Build the human-readable citation label (document title or FAQ question).
 *  DROID.md fix-list !IMPORTANT: the position rides as the combined
 *  `location` value — the structured page_number/bab/pasal keys are taken
 *  out of the API response, so the chip never composes them itself. */
function citationLabel(citation: Citation): string {
  if (citation.source_type === "faq") {
    return citation.title;
  }
  const doc = citation.document_title || citation.title;
  const parts = [doc];
  if (citation.location) parts.push(citation.location);
  return parts.filter(Boolean).join(" · ");
}

/**
 * Citation chips below an assistant message:
 * - document: "📄 {title}" -> collapsible panel (snippet, score, link).
 * - faq: rendered as its OWN bubble (DROID.md item 3) instead of a chip
 *   sitting side-by-side with document chips, carrying the FAQ question as
 *   its title plus the answer snippet.
 * - contact: "Kartu Kontak" chip -> opens the contact modal.
 */
export function CitationChips({
  citations,
  onOpenContacts,
}: {
  citations: Citation[];
  onOpenContacts: () => void;
}) {
  const [openIndex, setOpenIndex] = useState<number | null>(null);
  if (citations.length === 0) return null;

  // Item 3: FAQ sources get their own bubble; documents/contacts stay chips.
  const chipItems = citations
    .map((citation, index) => ({ citation, index }))
    .filter(({ citation }) => citation.source_type !== "faq");
  const faqItems = citations.filter((citation) => citation.source_type === "faq");

  const openCitation =
    openIndex !== null
      ? chipItems.find(({ index }) => index === openIndex)?.citation ?? null
      : null;

  return (
    <div className="space-y-2.5">
      {chipItems.length > 0 && (
        <div className="flex flex-wrap gap-2">
          {chipItems.map(({ citation, index }) => {
            if (citation.source_type === "contact") {
              return (
                <button
                  key={`${citation.source_type}-${index}`}
                  type="button"
                  onClick={onOpenContacts}
                  className="inline-flex items-center gap-1.5 rounded-full border border-indigo-200 bg-indigo-50 px-3 py-1.5 text-xs font-medium text-indigo-700 transition-colors hover:bg-indigo-100"
                >
                  <Phone className="size-3.5" aria-hidden />
                  Kartu Kontak
                </button>
              );
            }
            const active = openIndex === index;
            return (
              <button
                key={`${citation.source_type}-${index}`}
                type="button"
                onClick={() => setOpenIndex(active ? null : index)}
                aria-expanded={active}
                title={citationLabel(citation)}
                className={cn(
                  "inline-flex max-w-full items-center gap-1.5 rounded-full border px-3 py-1.5 text-xs font-medium transition-colors",
                  active
                    ? "border-indigo-300 bg-indigo-50 text-indigo-700"
                    : "border-slate-200 bg-white text-slate-600 hover:border-indigo-200 hover:text-indigo-700",
                )}
              >
                <span aria-hidden>📄</span>
                <span className="truncate">{citation.title}</span>
              </button>
            );
          })}
        </div>
      )}

      {openCitation && (
        <div className="space-y-2 rounded-xl border border-slate-200 bg-slate-50 p-3.5">
          <div className="flex items-start justify-between gap-2">
            <p className="min-w-0 text-sm font-semibold text-slate-800">
              {citationLabel(openCitation)}
            </p>
            <Badge tone="indigo" className="shrink-0">
              Kecocokan {formatScore(openCitation.score)}
            </Badge>
          </div>
          <div className="flex flex-wrap items-center gap-2 text-xs text-slate-400">
            {openCitation.document_type && (
              <Badge tone="slate" className="shrink-0 uppercase">
                {openCitation.document_type}
              </Badge>
            )}
            {openCitation.document_version && (
              <span>Versi {openCitation.document_version}</span>
            )}
          </div>
          {openCitation.document_file_name && (
            <p className="break-all text-xs text-slate-400">
              {openCitation.document_file_name}
            </p>
          )}
          {openCitation.snippet && (
            <p className="text-sm leading-relaxed text-slate-600">
              {openCitation.snippet}
            </p>
          )}
          {openCitation.url && (
            <a
              href={openCitation.url}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex items-center gap-1.5 text-sm font-medium text-indigo-600 hover:text-indigo-700"
            >
              <ExternalLink className="size-3.5" aria-hidden />
              Buka dokumen
            </a>
          )}
        </div>
      )}

      {/* Item 3: each FAQ source is its own separate bubble. */}
      {faqItems.map((citation, index) => (
        <div
          key={`faq-${index}`}
          className="rounded-2xl rounded-tl-sm border border-amber-200 bg-amber-50/60 px-4 py-3 shadow-sm"
        >
          <div className="flex items-start justify-between gap-2">
            <p className="min-w-0 text-sm font-semibold text-slate-800">
              <span aria-hidden className="mr-1.5">
                ❓
              </span>
              {citation.title}
            </p>
            <Badge tone="indigo" className="shrink-0">
              Kecocokan {formatScore(citation.score)}
            </Badge>
          </div>
          <p className="mt-1 text-xs font-medium uppercase tracking-wider text-amber-600">
            FAQ
          </p>
          {citation.snippet && (
            <p className="mt-1.5 text-sm leading-relaxed text-slate-600">
              {citation.snippet}
            </p>
          )}
        </div>
      ))}
    </div>
  );
}
