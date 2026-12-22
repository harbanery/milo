import { LoaderCircle } from "lucide-react";
import { cn } from "@/utils/helpers";

export function Spinner({ className }: { className?: string }) {
  return <LoaderCircle className={cn("animate-spin", className ?? "size-5")} aria-hidden />;
}
