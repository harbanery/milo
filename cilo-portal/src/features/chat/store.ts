import { create } from "zustand";
import { getApiErrorMessage } from "@/lib/http";
import { chatService } from "@/services/chat";
import type { ChatMessage } from "@/types";
import { generateId } from "@/utils/helpers";

/**
 * Active conversation state for the portal chat screen.
 * - sendMessage: optimistic user bubble -> POST /v1/chat -> assistant bubbles.
 * - loadConversation: hydrate history from GET /v1/chat/conversations/:id.
 *
 * The backend returns an ordered `bubbles` array (DROID.md): each element is
 * rendered as its own bubble by the message list.
 */
interface ChatState {
  conversationId: string | null;
  messages: ChatMessage[];
  sending: boolean;
  loadingConversation: boolean;
  error: string | null;
  sendMessage: (question: string) => Promise<void>;
  loadConversation: (id: string) => Promise<void>;
  resetConversation: () => void;
  clearError: () => void;
}

export const useChatStore = create<ChatState>()((set, get) => ({
  conversationId: null,
  messages: [],
  sending: false,
  loadingConversation: false,
  error: null,

  sendMessage: async (question) => {
    const text = question.trim();
    if (!text || get().sending) return;

    const tempId = generateId();
    set((state) => ({
      sending: true,
      error: null,
      messages: [
        ...state.messages,
        { id: tempId, sender: "USER", text, bubbles: undefined },
      ],
    }));

    try {
      const reply = await chatService.send({
        conversation_id: get().conversationId ?? undefined,
        message: text,
      });
      set((state) => ({
        sending: false,
        conversationId: reply.conversation_id,
        messages: [
          ...state.messages,
          {
            id: reply.message_id,
            sender: reply.sender ?? "BOT",
            text: reply.answer,
            source: reply.source ?? null,
            confidence: reply.confidence,
            unanswered: !reply.answered,
            bubbles: reply.bubbles ?? [],
            citations: reply.citations ?? [],
            created_at: reply.created_at,
          },
        ],
      }));
    } catch (error) {
      set((state) => ({
        sending: false,
        error: getApiErrorMessage(error, "Gagal mengirim pesan. Silakan coba lagi."),
        messages: state.messages.filter((message) => message.id !== tempId),
      }));
    }
  },

  loadConversation: async (id) => {
    if (get().loadingConversation) return;
    set({ loadingConversation: true, error: null });
    try {
      const detail = await chatService.conversationDetail(id);
      set({
        loadingConversation: false,
        conversationId: id,
        messages: detail.messages.map((message) => ({
          ...message,
          bubbles: message.bubbles ?? [],
          citations: message.citations ?? [],
        })),
      });
    } catch (error) {
      set({
        loadingConversation: false,
        error: getApiErrorMessage(error, "Gagal memuat percakapan."),
      });
    }
  },

  resetConversation: () => {
    set({ conversationId: null, messages: [], error: null });
  },

  clearError: () => set({ error: null }),
}));
