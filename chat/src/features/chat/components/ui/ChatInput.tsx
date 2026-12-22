"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { ImagePlus, Send, X } from "lucide-react";
import { useChatStore } from "@/features/chat/store";

const ACCEPTED_IMAGE_TYPES = ["image/jpeg", "image/png", "image/webp"];
const MAX_IMAGE_SIZE = 5 * 1024 * 1024; // 5MB, mirrors the backend limit.

/**
 * Sticky bottom composer: auto-growing textarea, Enter sends, Shift+Enter
 * inserts a newline. An image can be attached (DROID.md chat upload image)
 * and sent with or without text.
 */
export function ChatInput() {
  const sending = useChatStore((state) => state.sending);
  const sendMessage = useChatStore((state) => state.sendMessage);
  const [value, setValue] = useState("");
  const [image, setImage] = useState<File | null>(null);
  const [imageError, setImageError] = useState<string | null>(null);
  const [previewUrl, setPreviewUrl] = useState<string | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const previewUrlRef = useRef<string | null>(null);

  // Event-driven preview lifecycle: create on pick, revoke the previous URL
  // on replace/clear, and release the last URL on unmount.
  const setPreview = (url: string | null) => {
    if (previewUrlRef.current) URL.revokeObjectURL(previewUrlRef.current);
    previewUrlRef.current = url;
    setPreviewUrl(url);
  };

  useEffect(
    () => () => {
      if (previewUrlRef.current) URL.revokeObjectURL(previewUrlRef.current);
    },
    [],
  );

  const resize = useCallback(() => {
    const el = textareaRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 160)}px`;
  }, []);

  useEffect(() => {
    resize();
  }, [value, resize]);

  const pickImage = (file: File | null) => {
    setImageError(null);
    if (!file) return;
    if (!ACCEPTED_IMAGE_TYPES.includes(file.type)) {
      setImageError("Format gambar tidak didukung (jpg, png, webp).");
      return;
    }
    if (file.size > MAX_IMAGE_SIZE) {
      setImageError("Ukuran gambar maksimal 5MB.");
      return;
    }
    setImage(file);
    setPreview(URL.createObjectURL(file));
  };

  const clearImage = () => {
    setImage(null);
    setPreview(null);
    if (fileInputRef.current) fileInputRef.current.value = "";
  };

  const submit = () => {
    const text = value.trim();
    if ((!text && !image) || sending) return;
    setValue("");
    const toSend = image;
    clearImage();
    void sendMessage(text, toSend);
  };

  return (
    <div className="border-t border-slate-200 bg-white/80 backdrop-blur">
      <form
        className="mx-auto w-full max-w-3xl px-4 py-3"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        {image && (
          <div className="mb-2 flex items-center gap-3 rounded-xl border border-slate-200 bg-slate-50 p-2">
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src={previewUrl ?? undefined}
              alt="Pratinjau gambar terlampir"
              className="size-12 rounded-lg object-cover"
            />
            <div className="min-w-0 flex-1">
              <p className="truncate text-sm font-medium text-slate-700">
                {image.name}
              </p>
              <p className="text-xs text-slate-400">
                Gambar akan dikirim bersama pesan
              </p>
            </div>
            <button
              type="button"
              onClick={clearImage}
              aria-label="Hapus gambar terlampir"
              className="rounded-lg p-1.5 text-slate-400 transition-colors hover:bg-slate-100 hover:text-slate-600"
            >
              <X className="size-4" aria-hidden />
            </button>
          </div>
        )}

        {imageError && (
          <p role="alert" className="mb-2 text-xs text-red-500">
            {imageError}
          </p>
        )}

        <div className="flex items-end gap-2 rounded-2xl border border-slate-200 bg-white p-2 shadow-sm transition-colors focus-within:border-indigo-300">
          <input
            ref={fileInputRef}
            type="file"
            accept={ACCEPTED_IMAGE_TYPES.join(",")}
            className="hidden"
            onChange={(event) => pickImage(event.target.files?.[0] ?? null)}
          />
          <button
            type="button"
            onClick={() => fileInputRef.current?.click()}
            disabled={sending}
            aria-label="Lampirkan gambar"
            className="flex size-10 shrink-0 items-center justify-center rounded-xl text-slate-400 transition-colors hover:bg-slate-100 hover:text-indigo-600 disabled:opacity-40"
          >
            <ImagePlus className="size-5" aria-hidden />
          </button>
          <textarea
            ref={textareaRef}
            rows={1}
            value={value}
            onChange={(event) => setValue(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && !event.shiftKey) {
                event.preventDefault();
                submit();
              }
            }}
            placeholder="Tulis pertanyaan Anda tentang kepegawaian…"
            aria-label="Pesan untuk Milo"
            className="max-h-40 min-h-10 flex-1 resize-none bg-transparent px-2 py-2 text-sm text-slate-900 placeholder:text-slate-400 focus:outline-none"
          />
          <button
            type="submit"
            disabled={sending || (!value.trim() && !image)}
            aria-label="Kirim pesan"
            className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-gradient-to-r from-indigo-500 to-violet-600 text-white shadow-sm shadow-indigo-500/25 transition-opacity hover:opacity-90 disabled:opacity-40"
          >
            <Send className="size-4.5" aria-hidden />
          </button>
        </div>
        <p className="mt-2 text-center text-[11px] text-slate-400">
          Tekan Enter untuk mengirim, Shift+Enter untuk baris baru. Anda juga
          bisa melampirkan gambar (jpg/png/webp, maks 5MB).
        </p>
      </form>
    </div>
  );
}
