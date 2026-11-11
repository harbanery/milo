import { create } from "zustand";
import { getApiErrorMessage } from "@/lib/http";
import { chatService } from "@/services/chat";
import type { ChatMessage } from "@/types";
import { generateId } from "@/utils/helpers";

/** Messages per page when replaying a conversation (DROID.md infinite scroll). */
export const DETAIL_PAGE_SIZE = 20;

/**
 * Active conversation state for the portal chat screen.
 * - sendMessage: optimistic user bubble (text and/or image preview) ->
 *   POST /v1/chat (JSON or multipart) -> assistant bubbles.
 * - loadConversation: hydrate the LATEST page of messages from
 *   GET /v1/chat/conversations/:id (page 1 is fetched first to learn the
 *   page count, then the last page).
 * - loadOlderMessages: infinite scroll upward — prepends the previous page
 *   and marks the anchor "preserve" so the view keeps its scroll position.
 * - deleteConversation: removes a conversation (DROID.md).
 *
 * The backend returns an ordered `bubbles` array (DROID.md): each element is
 * rendered as its own bubble by the message list.
 */
interface ChatState {
  conversationId: string | null;
  messages: ChatMessage[];
  sending: boolean;
  loadingConversation: boolean;
  loadingOlder: boolean;
  error: string | null;
  /** Oldest message page currently loaded (1-based, ascending pages). */
  detailPage: number;
  detailTotalPages: number;
  /** "bottom": scroll to the newest message; "preserve": keep position. */
  anchor: "bottom" | "preserve";
  sendMessage: (question: string, image?: File | null) => Promise<void>;
  loadConversation: (id: string) => Promise<void>;
  loadOlderMessages: () => Promise<void>;
  deleteConversation: (id: string) => Promise<void>;
  resetConversation: () => void;
  clearError: () => void;
}

export const useChatStore = create<ChatState>()((set, get) => ({
  conversationId: null,
  messages: [],
  sending: false,
  loadingConversation: false,
  loadingOlder: false,
  error: null,
  detailPage: 1,
  detailTotalPages: 1,
  anchor: "bottom",

  sendMessage: async (question, image) => {
    const text = question.trim();
    if ((!text && !image) || get().sending) return;

    const tempId = generateId();
    const previewUrl = image ? URL.createObjectURL(image) : null;
    set((state) => ({
      sending: true,
      error: null,
      anchor: "bottom",
      messages: [
        ...state.messages,
        {
          id: tempId,
          sender: "USER",
          text,
          image_url: previewUrl,
          bubbles: undefined,
        },
      ],
    }));

    try {
      const reply = image
        ? await chatService.sendWithImage({
            conversation_id: get().conversationId ?? undefined,
            message: text || undefined,
            image,
          })
        : await chatService.send({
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
      const first = await chatService.conversationDetail(id, 1, DETAIL_PAGE_SIZE);
      const totalPages = Math.max(1, first.meta?.total_pages ?? 1);
      let page = 1;
      let result = first;
      if (totalPages > 1) {
        page = totalPages;
        result = await chatService.conversationDetail(id, page, DETAIL_PAGE_SIZE);
      }
      set({
        loadingConversation: false,
        conversationId: id,
        messages: result.data.messages.map((message) => ({
          ...message,
          bubbles: message.bubbles ?? [],
          citations: message.citations ?? [],
        })),
        detailPage: page,
        detailTotalPages: totalPages,
        anchor: "bottom",
      });
    } catch (error) {
      set({
        loadingConversation: false,
        error: getApiErrorMessage(error, "Gagal memuat percakapan."),
      });
    }
  },

  loadOlderMessages: async () => {
    const {
      conversationId,
      detailPage,
      loadingOlder,
      loadingConversation,
      sending,
    } = get();
    if (!conversationId || loadingOlder || loadingConversation || sending) return;
    if (detailPage <= 1) return;

    set({ loadingOlder: true });
    try {
      const page = detailPage - 1;
      const result = await chatService.conversationDetail(
        conversationId,
        page,
        DETAIL_PAGE_SIZE,
      );
      set((state) => ({
        loadingOlder: false,
        detailPage: page,
        anchor: "preserve",
        messages: [
          ...result.data.messages.map((message) => ({
            ...message,
            bubbles: message.bubbles ?? [],
            citations: message.citations ?? [],
          })),
          ...state.messages,
        ],
      }));
    } catch (error) {
      set({
        loadingOlder: false,
        error: getApiErrorMessage(error, "Gagal memuat pesan sebelumnya."),
      });
    }
  },

  deleteConversation: async (id) => {
    await chatService.deleteConversation(id);
    if (get().conversationId === id) {
      set({
        conversationId: null,
        messages: [],
        error: null,
        detailPage: 1,
        detailTotalPages: 1,
        anchor: "bottom",
      });
    }
  },

  resetConversation: () => {
    set({
      conversationId: null,
      messages: [],
      error: null,
      detailPage: 1,
      detailTotalPages: 1,
      anchor: "bottom",
    });
  },

  clearError: () => set({ error: null }),
}));
