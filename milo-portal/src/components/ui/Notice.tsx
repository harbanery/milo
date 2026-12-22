"use client";

import { CircleCheck, CircleX } from "lucide-react";

export function Notice({
  type,
  message,
  onClose,
}: {
  type: "success" | "error";
  message: string;
  onClose?: () => void;
}) {
  return (
    <div
      role="status"
      className={`mb-4 flex items-start justify-between gap-3 rounded-xl border px-4 py-3 text-sm ${
        type === "success"
          ? "border-emerald-200 bg-emerald-50 text-emerald-700"
          : "border-rose-200 bg-rose-50 text-rose-700"
      }`}
    >
      <span className="flex items-center gap-2">
        {type === "success" ? (
          <CircleCheck className="h-4 w-4 shrink-0" />
        ) : (
          <CircleX className="h-4 w-4 shrink-0" />
        )}
        {message}
      </span>
      {onClose ? (
        <button
          type="button"
          onClick={onClose}
          className="shrink-0 text-xs underline underline-offset-2"
        >
          Tutup
        </button>
      ) : null}
    </div>
  );
}
