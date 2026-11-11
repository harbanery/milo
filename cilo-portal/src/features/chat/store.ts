import { create } from "zustand";
import { getApiErrorMessage } from "@/lib/http";
import { chatService } from "@/services/chat";
import type { Bubble, ChatMessage } from "@/types";
import { generateId } from "@/utils/helpers";

/**
 * Messages per window when replaying a conversation (DROID.md item 2: the
 * detail listing is cursor paginated — 10 messages per load).
 */
export const DETAIL_PAGE_SIZE = 10;

/**
 * Active conversation state for the portal chat screen.
 * - sendMessage: optimistic user bubble (text and/or image preview) ->
 *   POST /v1/chat (JSON or multipart) -> assistant bubbles.
 * - loadConversation: hydrate the newest window of messages from
 *   GET /v1/chat/conversations/:id (no cursor = the 10 newest messages).
 * - loadOlderMessages: infinite scroll upward (DROID.md item 2) — requests
 *   the 10 messages strictly older than the oldest loaded message via the
 *   last_message_id cursor, so messages arriving mid-scroll can never shift
 *   the window or create duplicates; prepends them and marks the anchor
 *   "preserve" so the view keeps its scroll position.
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
  /** True while older messages remain above the loaded window. */
  hasOlder: boolean;
  /** "bottom": scroll to the newest message; "preserve": keep position. */
  anchor: "bottom" | "preserve";
  sendMessage: (question: string, image?: File | null) => Promise<void>;
  /** Open a quick-chat CATEGORY as topic bubbles (DROID.md conversations
   *  item 1): the backend serves the reply, rendered as bot bubbles. */
  openTopic: (categoryId: string) => Promise<void>;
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
  hasOlder: false,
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

  /**
   * Open a quick-chat CATEGORY as topic bubbles (DROID.md conversations
   * item 1): no user message is sent — the backend reply (greeting bubble +
   * "Kamu dapat menanyakan ... :" bubble with chips, or text-only bubbles
   * when the category has no quick chats) is appended as a BOT turn.
   */
  openTopic: async (categoryId) => {
    if (!categoryId || get().sending) return;

    set({ sending: true, error: null, anchor: "bottom" });
    try {
      const topic = await chatService.topic(categoryId);
      const bubbles = topic.bubbles ?? [];
      set((state) => ({
        sending: false,
        messages: [
          ...state.messages,
          {
            id: generateId(),
            sender: "BOT",
            text: bubbles.map(bubblePlainText).filter(Boolean).join("\n\n"),
            bubbles,
            citations: [],
          },
        ],
      }));
    } catch (error) {
      set({
        sending: false,
        error: getApiErrorMessage(error, "Gagal membuka topik. Silakan coba lagi."),
      });
    }
  },

  loadConversation: async (id) => {
    if (get().loadingConversation) return;
    set({ loadingConversation: true, error: null });
    try {
      // No cursor (DROID.md item 2): the newest window loads directly —
      // there is no page count to discover first.
      const result = await chatService.conversationDetail(id);
      set({
        loadingConversation: false,
        conversationId: id,
        messages: result.data.messages.map((message) => ({
          ...message,
          bubbles: message.bubbles ?? [],
          citations: message.citations ?? [],
        })),
        // Older messages exist above the loaded window only when the first
        // window came back full.
        hasOlder: result.data.messages.length >= DETAIL_PAGE_SIZE,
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
      messages,
      hasOlder,
      loadingOlder,
      loadingConversation,
      sending,
    } = get();
    if (!conversationId || !hasOlder || loadingOlder || loadingConversation || sending) return;
    // Cursor anchor (DROID.md item 2): the oldest message currently loaded.
    const oldestId = messages.find((message) => message.id)?.id;
    if (!oldestId) return;

    set({ loadingOlder: true });
    try {
      const result = await chatService.conversationDetail(conversationId, oldestId);
      const known = new Set(messages.map((message) => message.id));
      const fetched = result.data.messages.filter((message) => !known.has(message.id));
      set((state) => ({
        loadingOlder: false,
        // A short cursor page means the top of the history is reached.
        hasOlder: result.data.messages.length >= DETAIL_PAGE_SIZE,
        anchor: "preserve",
        messages: [
          ...fetched.map((message) => ({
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
        hasOlder: false,
        anchor: "bottom",
      });
    }
  },

  resetConversation: () => {
    set({
      conversationId: null,
      messages: [],
      error: null,
      hasOlder: false,
      anchor: "bottom",
    });
  },

  clearError: () => set({ error: null }),
}));

/** Plain-text form of one bubble — the plain-text fallback of a BOT turn. */
function bubblePlainText(bubble: Bubble): string {
  return bubble.text ?? "";
}
