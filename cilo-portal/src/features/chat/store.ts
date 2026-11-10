import { create } from "zustand";
import { getApiErrorMessage } from "@/lib/http";
import { chatService } from "@/services/chat";
import type { ChatMessage, FeedbackRating } from "@/types";
import { generateId } from "@/utils/helpers";

/**
 * Active conversation state for the portal chat screen.
 * - sendMessage: optimistic user bubble -> POST /v1/chat -> assistant reply.
 * - loadConversation: hydrate history from GET /v1/chat/conversations/:id.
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
  rateMessage: (messageId: string, rating: FeedbackRating) => Promise<void>;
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
        { id: tempId, role: "user", content: text, feedback: null },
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
            role: "assistant",
            content: reply.answer,
            answered: reply.answered,
            source: reply.source ?? null,
            citations: reply.citations ?? [],
            fallback: reply.fallback ?? null,
            feedback: null,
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
          citations: message.citations ?? [],
          feedback: message.feedback ?? null,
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

  rateMessage: async (messageId, rating) => {
    const previous =
      get().messages.find((message) => message.id === messageId)?.feedback ?? null;
    // Optimistic highlight, reverted on failure.
    set((state) => ({
      messages: state.messages.map((message) =>
        message.id === messageId ? { ...message, feedback: rating } : message,
      ),
    }));
    try {
      await chatService.feedback({ message_id: messageId, rating });
    } catch (error) {
      set((state) => ({
        messages: state.messages.map((message) =>
          message.id === messageId ? { ...message, feedback: previous } : message,
        ),
        error: getApiErrorMessage(error, "Gagal mengirim penilaian."),
      }));
    }
  },

  clearError: () => set({ error: null }),
}));
