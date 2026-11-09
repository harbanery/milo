"use client";

import { useState } from "react";
import { ExternalLink, Phone } from "lucide-react";
import { Badge } from "@/components/ui/Badge";
import type { Citation } from "@/types";
import { cn, formatScore } from "@/utils/helpers";

/**
 * Citation chips below an assistant message:
 * - document/faq: "📄 {title}" -> collapsible panel (snippet, score, link).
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

  const openCitation = openIndex !== null ? citations[openIndex] : null;

  return (
    <div className="space-y-2.5">
      <div className="flex flex-wrap gap-2">
        {citations.map((citation, index) => {
          if (citation.source_type === "contact") {
            return (
              <button
                key={citation.id ?? index}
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
              key={citation.id ?? index}
              type="button"
              onClick={() => setOpenIndex(active ? null : index)}
              aria-expanded={active}
              title={citation.title}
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

      {openCitation && (
        <div className="space-y-2 rounded-xl border border-slate-200 bg-slate-50 p-3.5">
          <div className="flex items-start justify-between gap-2">
            <p className="min-w-0 text-sm font-semibold text-slate-800">
              {openCitation.title}
            </p>
            <Badge tone="indigo" className="shrink-0">
              Kecocokan {formatScore(openCitation.score)}
            </Badge>
          </div>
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
    </div>
  );
}
