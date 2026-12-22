"use client";

import { useEffect } from "react";
import { useRouter } from "next/navigation";
import { Spinner } from "@/components/ui/Spinner";
import { ChatView } from "@/features/chat/components/ui/ChatView";
import { useMounted } from "@/features/web/hooks/useMounted";
import { useSession } from "@/features/web/hooks/useSession";

/**
 * Chat shell guard: after zustand persist hydration, redirect to /login
 * when there is no session token.
 */
export function ChatSection() {
  const router = useRouter();
  const mounted = useMounted();
  const token = useSession((state) => state.token);

  useEffect(() => {
    if (mounted && !token) router.replace("/login");
  }, [mounted, token, router]);

  if (!mounted || !token) {
    return (
      <div className="flex h-dvh flex-1 items-center justify-center bg-slate-50">
        <Spinner className="size-6 text-indigo-500" />
      </div>
    );
  }

  return <ChatView />;
}
