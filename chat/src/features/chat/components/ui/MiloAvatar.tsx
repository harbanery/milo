import { Sparkles } from "lucide-react";
import { cn } from "@/utils/helpers";

/** Gradient Milo logo mark used next to assistant messages and in headers. */
export function MiloAvatar({ className }: { className?: string }) {
  return (
    <div
      className={cn(
        "flex shrink-0 items-center justify-center rounded-xl bg-gradient-to-br from-indigo-500 to-violet-600 text-white shadow-sm shadow-indigo-500/25",
        className ?? "size-9",
      )}
    >
      <Sparkles className="size-[50%]" aria-hidden />
    </div>
  );
}
