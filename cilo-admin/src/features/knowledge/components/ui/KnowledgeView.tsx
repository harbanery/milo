"use client";

import { useState } from "react";
import { FileText, MessageCircleQuestion } from "lucide-react";
import { DocumentsSection } from "./DocumentsSection";
import { FaqsSection } from "./FaqsSection";
import { cn } from "@/utils/helpers";

type KnowledgeTab = "documents" | "faqs";

export function KnowledgeView() {
  const [tab, setTab] = useState<KnowledgeTab>("documents");

  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-xl font-semibold text-slate-900">Knowledge Base</h1>
        <p className="text-sm text-slate-500">
          Kelola dokumen dan FAQ sebagai sumber jawaban chatbot
        </p>
      </div>
      <div className="inline-flex rounded-xl border border-slate-200 bg-white p-1 shadow-sm">
        <button
          type="button"
          onClick={() => setTab("documents")}
          className={cn(
            "inline-flex items-center gap-2 rounded-lg px-4 py-2 text-sm font-medium transition-colors",
            tab === "documents"
              ? "bg-indigo-500 text-white"
              : "text-slate-600 hover:bg-slate-50"
          )}
        >
          <FileText className="h-4 w-4" />
          Dokumen
        </button>
        <button
          type="button"
          onClick={() => setTab("faqs")}
          className={cn(
            "inline-flex items-center gap-2 rounded-lg px-4 py-2 text-sm font-medium transition-colors",
            tab === "faqs"
              ? "bg-indigo-500 text-white"
              : "text-slate-600 hover:bg-slate-50"
          )}
        >
          <MessageCircleQuestion className="h-4 w-4" />
          FAQ
        </button>
      </div>
      {/* Both sections stay mounted so filters/state survive tab switches. */}
      <div className={tab === "documents" ? "" : "hidden"}>
        <DocumentsSection />
      </div>
      <div className={tab === "faqs" ? "" : "hidden"}>
        <FaqsSection />
      </div>
    </div>
  );
}
