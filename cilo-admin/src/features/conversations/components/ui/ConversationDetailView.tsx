"use client";

import { useEffect, useState, type ReactNode } from "react";
import { useParams, useRouter } from "next/navigation";
import { ArrowLeft } from "lucide-react";
import { Badge, StatusBadge } from "@/components/ui/Badge";
import { Button } from "@/components/ui/Button";
import { EmptyState } from "@/components/ui/EmptyState";
import { Notice } from "@/components/ui/Notice";
import { Spinner } from "@/components/ui/Spinner";
import { getErrorMessage } from "@/lib/http";
import { getConversationDetail } from "@/services/conversations";
import type { Citation, ConversationDetail } from "@/types";
import { formatTanggal } from "@/utils/helpers";

const sourceTypeLabels: Record<string, string> = {
  document: "Dokumen",
  faq: "FAQ",
};

// cilo.messages.source enum.
const messageSourceLabels: Record<string, string> = {
  SHORTCUT: "Pintasan",
  CACHE: "Cache",
  FAQ: "FAQ",
  RAG: "RAG",
  FALLBACK: "Fallback",
};

// DROID.md fix-list: LLM-1 bolds key words with markdown **bold** — the
// markers are rendered as <strong> instead of showing up verbatim.
const BOLD_PATTERN = /\*\*([^*]+)\*\*/g;

function renderInline(text: string): ReactNode[] {
  const nodes: ReactNode[] = [];
  let last = 0;
  let key = 0;
  for (const match of text.matchAll(BOLD_PATTERN)) {
    const start = match.index ?? 0;
    if (start > last) {
      nodes.push(text.slice(last, start));
    }
    nodes.push(
      <strong key={`b-${key++}`} className="font-semibold text-slate-900">
        {match[1]}
      </strong>,
    );
    last = start + match[0].length;
  }
  if (last < text.length) {
    nodes.push(text.slice(last));
  }
  return nodes;
}

// DROID.md fix-list !IMPORTANT: the citation position is the combined
// `location` value served by the API — page, bab, and pasal merged into
// one line ("Hal. 2 Pasal 1 ayat (3) huruf a dan b, ..."), so the view
// never composes the structured parts itself.
function citationLocation(citation: Citation): string {
  return citation.location ?? "";
}

function CitationList({ citations }: { citations: Citation[] }) {
  if (citations.length === 0) return null;
  return (
    <div className="mt-2 space-y-2 border-l-2 border-indigo-200 pl-3">
      <p className="text-[11px] font-semibold uppercase tracking-wide text-slate-400">
        Sumber Jawaban
      </p>
      {citations.map((citation, index) => (
        <div key={`${citation.source_id}-${citation.position}-${index}`} className="text-xs">
          <p className="font-medium text-slate-700">
            [{index + 1}] {citation.document_title || "Tanpa Judul"}
            {citation.document_version ? (
              <span className="ml-2 font-normal text-slate-400">
                {citation.document_version}
              </span>
            ) : null}
          </p>
          <p className="mt-0.5 text-[11px] text-slate-400">
            {citation.document_type ? `${citation.document_type.toUpperCase()} · ` : ""}
            {sourceTypeLabels[citation.source_type] ?? citation.source_type}
            {citationLocation(citation) ? ` · ${citationLocation(citation)}` : ""}
          </p>
          {citation.document_file_name ? (
            <p className="mt-0.5 break-all text-[11px] text-slate-400">
              {citation.document_file_name}
            </p>
          ) : null}
          {citation.snippet ? (
            <p className="mt-0.5 line-clamp-3 text-slate-500">
              {citation.snippet}
            </p>
          ) : null}
          {/* DROID.md fix-list terbaru ("apabila dokumen sama maka digabung
              dan menggunakan snippets"): per-posisi kutipan di balik chip
              gabungan satu dokumen — halaman/label pasalnya masing-masing. */}
          {citation.snippets && citation.snippets.length > 0 ? (
            <ul className="mt-1 space-y-1 border-l border-slate-200 pl-2">
              {citation.snippets.map((part, partIndex) => {
                const meta = [part.page ? `Hal. ${part.page}` : null, part.label ?? null]
                  .filter(Boolean)
                  .join(" · ");
                return (
                  <li key={partIndex} className="line-clamp-2 text-[11px] text-slate-400">
                    {meta ? `${meta} — ` : ""}
                    {part.text}
                  </li>
                );
              })}
            </ul>
          ) : null}
        </div>
      ))}
    </div>
  );
}

export function ConversationDetailView() {
  const router = useRouter();
  const params = useParams<{ id: string }>();
  const id = params?.id;
  const [detail, setDetail] = useState<ConversationDetail | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const [reloadKey, setReloadKey] = useState(0);

  useEffect(() => {
    if (!id) return;
    let active = true;
    getConversationDetail(id)
      .then((result) => {
        if (!active) return;
        setDetail(result);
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
  }, [id, reloadKey]);

  function refresh() {
    setError(null);
    setLoading(true);
    setReloadKey((key) => key + 1);
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-semibold text-slate-900">
            Detail Percakapan
          </h1>
          <p className="text-sm text-slate-500">Transkrip percakapan lengkap</p>
        </div>
        <Button variant="secondary" size="sm" onClick={() => router.push("/conversations")}>
          <ArrowLeft className="h-3.5 w-3.5" />
          Kembali
        </Button>
      </div>

      {loading ? (
        <div className="flex items-center justify-center rounded-2xl border border-slate-200 bg-white py-24 shadow-sm">
          <Spinner className="h-8 w-8" />
        </div>
      ) : error ? (
        <div className="rounded-2xl border border-slate-200 bg-white p-4 shadow-sm">
          <Notice type="error" message={error} />
          <div className="flex justify-center">
            <Button variant="secondary" size="sm" onClick={refresh}>
              Coba Lagi
            </Button>
          </div>
        </div>
      ) : detail ? (
        <>
          <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
            <h2 className="text-base font-semibold text-slate-900">
              {detail.conversation.code || "Percakapan"}
            </h2>
            <div className="mt-3 flex flex-wrap items-center gap-2 text-xs text-slate-500">
              <Badge tone="indigo">
                {detail.conversation.user_name ??
                  detail.conversation.nik ??
                  "Pengguna"}
              </Badge>
              <StatusBadge status={detail.conversation.status} />
              <span className="rounded-full bg-slate-100 px-2.5 py-0.5 font-medium text-slate-600">
                {detail.conversation.total_messages} pesan
              </span>
              {detail.conversation.user_nik ? (
                <span className="rounded-full bg-slate-100 px-2.5 py-0.5 font-medium text-slate-600">
                  NIK {detail.conversation.user_nik}
                </span>
              ) : null}
              <span>
                Dibuat {formatTanggal(detail.conversation.created_at)}
              </span>
              {detail.conversation.started_at ? (
                <>
                  <span>&middot;</span>
                  <span>
                    Mulai {formatTanggal(detail.conversation.started_at)}
                  </span>
                </>
              ) : null}
              {detail.conversation.ended_at ? (
                <>
                  <span>&middot;</span>
                  <span>
                    Selesai {formatTanggal(detail.conversation.ended_at)}
                  </span>
                </>
              ) : null}
            </div>
          </div>

          <div className="rounded-2xl border border-slate-200 bg-white p-5 shadow-sm">
            {detail.messages.length === 0 ? (
              <EmptyState
                title="Belum ada pesan"
                description="Transkrip percakapan masih kosong."
              />
            ) : (
              <div className="space-y-5">
                {detail.messages.map((message) => {
                  const isUser = message.sender === "USER";
                  return (
                    <div
                      key={message.id}
                      className={`flex flex-col ${isUser ? "items-end" : "items-start"}`}
                    >
                      <div
                        className={`max-w-[85%] whitespace-pre-wrap rounded-2xl px-4 py-2.5 text-sm leading-relaxed sm:max-w-[75%] ${
                          isUser
                            ? "rounded-br-md bg-indigo-500 text-white"
                            : "rounded-bl-md border border-slate-200 bg-white text-slate-700"
                        }`}
                      >
                        {renderInline(message.text)}
                      </div>
                      <div className="mt-1 flex flex-wrap items-center gap-2 text-[10px] text-slate-400">
                        <span>{formatTanggal(message.created_at)}</span>
                        {!isUser && message.source ? (
                          <span className="rounded-full bg-slate-100 px-2 py-0.5 font-medium text-slate-500">
                            {messageSourceLabels[message.source] ?? message.source}
                          </span>
                        ) : null}
                        {!isUser && message.confidence > 0 ? (
                          <span>
                            keyakinan {Math.round(message.confidence * 100)}%
                          </span>
                        ) : null}
                        {!isUser && message.latency_ms > 0 ? (
                          <span>{message.latency_ms} ms</span>
                        ) : null}
                        {!isUser && message.api_call ? (
                          <span>
                            {message.tokens_in > 0 || message.tokens_out > 0
                              ? `${message.tokens_in}→${message.tokens_out} token`
                              : "panggilan API"}
                          </span>
                        ) : null}
                        {!isUser && message.cache_hit ? (
                          <span className="text-sky-600">cache</span>
                        ) : null}
                        {!isUser ? (
                          message.unanswered ? (
                            <span className="text-amber-600">Tidak terjawab</span>
                          ) : (
                            <span className="text-emerald-600">Terjawab</span>
                          )
                        ) : null}
                        {/* DROID.md fix-list terbaru: "untuk detail conversation
                            tampilkan feedback yang diisi, jika di message tidak
                            ada, maka tidak tampilkan di response" — badge hanya
                            muncul untuk pesan BOT yang sudah dinilai. */}
                        {!isUser && message.feedback !== undefined ? (
                          message.feedback ? (
                            <span className="rounded-full bg-emerald-50 px-2 py-0.5 font-medium text-emerald-600">
                              Puas
                            </span>
                          ) : (
                            <span className="rounded-full bg-rose-50 px-2 py-0.5 font-medium text-rose-600">
                              Tidak Puas
                            </span>
                          )
                        ) : null}
                        {!isUser && message.feedback !== undefined && message.feedback_note ? (
                          <span className="italic">
                            Catatan: {message.feedback_note}
                          </span>
                        ) : null}
                      </div>
                      {!isUser && message.citations && message.citations.length > 0 ? (
                        <div className="w-full max-w-[85%] sm:max-w-[75%]">
                          <CitationList citations={message.citations} />
                        </div>
                      ) : null}
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        </>
      ) : null}
    </div>
  );
}
