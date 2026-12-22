import { MiloAvatar } from "./MiloAvatar";

/** Animated bouncing-dots bubble shown while POST /v1/chat is in flight. */
export function TypingIndicator() {
  return (
    <div className="flex items-end gap-3">
      <MiloAvatar className="size-8" />
      <div
        className="flex items-center gap-1.5 rounded-2xl rounded-tl-sm border border-slate-200 bg-white px-4 py-4 shadow-sm"
        aria-label="Milo sedang mengetik"
      >
        {[0, 1, 2].map((index) => (
          <span
            key={index}
            className="typing-dot"
            style={{ animationDelay: `${index * 0.15}s` }}
          />
        ))}
      </div>
    </div>
  );
}
