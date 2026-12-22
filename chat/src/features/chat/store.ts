import { create } from "zustand";
import { getApiErrorMessage } from "@/lib/http";
import { chatService } from "@/services/chat";
import type { ChatMessage } from "@/types";
import { generateId } from "@/utils/helpers";

/**
 * Messages per window when replaying a conversation (DROID.md item 2: the
 * detail listing is cursor paginated — 10 messages per load).
 */
export const DETAIL_PAGE_SIZE = 10;

/**
 * DROID.md fix-list terbaru: the feedback prompt (bermanfaat/tidak
 * bermanfaat) appears when a BOT reply — ANSWERED or NOT (fallback) — sits
 * without any further user response for more than 2 minutes. Sending a new
 * message cancels the pending prompt; a fresh BOT reply restarts the timer.
 */
export const FEEDBACK_DELAY_MS = 120_000;

/** Pending 2-minute feedback timer (module scope: survives re-renders). */
let feedbackTimer: ReturnType<typeof setTimeout> | null = null;

function clearFeedbackTimer() {
  if (feedbackTimer) {
    clearTimeout(feedbackTimer);
    feedbackTimer = null;
  }
}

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
  /**
   * DROID.md fix-list terbaru: id of the BOT message (answered or
   * unanswered/fallback) whose feedback prompt is showing (null = hidden).
   * The prompt appears only after the user stays silent for
   * FEEDBACK_DELAY_MS.
   */
  feedbackPromptMessageId: string | null;
  /** Already-submitted ratings (messageId -> rating boolean, DROID.md
   *  fix-list: true = puas, false = tidak puas), incl. from history. */
  feedbackGiven: Record<string, boolean>;
  feedbackSubmitting: boolean;
  sendMessage: (question: string, image?: File | null) => Promise<void>;
  loadConversation: (id: string) => Promise<void>;
  loadOlderMessages: () => Promise<void>;
  deleteConversation: (id: string) => Promise<void>;
  submitFeedback: (messageId: string, rating: boolean) => Promise<void>;
  dismissFeedback: () => void;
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
  feedbackPromptMessageId: null,
  feedbackGiven: {},
  feedbackSubmitting: false,

  sendMessage: async (question, image) => {
    const text = question.trim();
    if ((!text && !image) || get().sending) return;

    // The user responded (DROID.md fix-list): a pending feedback prompt is
    // canceled and its timer cleared.
    clearFeedbackTimer();

    const tempId = generateId();
    const previewUrl = image ? URL.createObjectURL(image) : null;
    set((state) => ({
      sending: true,
      error: null,
      anchor: "bottom",
      feedbackPromptMessageId: null,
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
      // Boolean rating (DROID.md fix-list): false is a REAL vote — check
      // for presence, not truthiness.
      const alreadyRated = get().feedbackGiven[reply.message_id] !== undefined;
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
      // DROID.md fix-list terbaru: EVERY BOT reply arms the feedback timer
      // (answered and unanswered/fallback alike) — the prompt shows after
      // 2 minutes of user silence, unless the user sends another message
      // first.
      if (!alreadyRated) {
        const messageId = reply.message_id;
        clearFeedbackTimer();
        feedbackTimer = setTimeout(() => {
          feedbackTimer = null;
          // Skip when the state moved on (new conversation, deleted, rated).
          const current = get();
          if (
            current.feedbackGiven[messageId] !== undefined ||
            current.messages.every((message) => message.id !== messageId)
          ) {
            return;
          }
          set({ feedbackPromptMessageId: messageId });
        }, FEEDBACK_DELAY_MS);
      }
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
    // BigInt ids may arrive as numbers (DROID.md fix-list db campion) —
    // normalize so every store comparison and request field stays string.
    const conversationId = String(id);
    set({ loadingConversation: true, error: null });
    try {
      // No cursor (DROID.md item 2): the newest window loads directly —
      // there is no page count to discover first.
      const result = await chatService.conversationDetail(conversationId);
      clearFeedbackTimer();
      // DROID.md fix-list: replayed answers may already carry a stored
      // feedback rating — those must never prompt again (false counts).
      const rated: Record<string, boolean> = {};
      for (const message of result.messages) {
        if (message.feedback != null) {
          rated[message.id] = message.feedback;
        }
      }
      set({
        loadingConversation: false,
        conversationId,
        messages: result.messages.map((message) => ({
          ...message,
          bubbles: message.bubbles ?? [],
          citations: message.citations ?? [],
        })),
        // Older messages exist above the loaded window only when the first
        // window came back full WITHOUT the synthesized welcome — the
        // welcome (DROID.md conversations item 2) marks the transcript
        // start, so no older page can follow it.
        hasOlder:
          !hasWelcome(result.messages) &&
          result.messages.length >= DETAIL_PAGE_SIZE,
        anchor: "bottom",
        feedbackPromptMessageId: null,
        feedbackGiven: rated,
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
    // Cursor anchor (DROID.md item 2): the oldest REAL message currently
    // loaded — the synthesized welcome (nil id) is skipped.
    const oldestId = realMessages(messages).find((message) => message.id)?.id;
    if (!oldestId) return;

    set({ loadingOlder: true });
    try {
      const result = await chatService.conversationDetail(conversationId, oldestId);
      const known = new Set(messages.map((message) => message.id));
      const fetched = result.messages.filter((message) => !known.has(message.id));
      set((state) => ({
        loadingOlder: false,
        // A short cursor page means the top of the history is reached — and
        // so does the synthesized welcome (DROID.md conversations item 2).
        hasOlder:
          !hasWelcome(result.messages) &&
          result.messages.length >= DETAIL_PAGE_SIZE,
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
    await chatService.deleteConversation(String(id));
    if (get().conversationId === String(id)) {
      clearFeedbackTimer();
      set({
        conversationId: null,
        messages: [],
        error: null,
        hasOlder: false,
        anchor: "bottom",
        feedbackPromptMessageId: null,
        feedbackGiven: {},
      });
    }
  },

  submitFeedback: async (messageId, rating) => {
    if (get().feedbackSubmitting) return;
    set({ feedbackSubmitting: true });
    try {
      const result = await chatService.sendFeedback({
        message_id: messageId,
        rating,
      });
      clearFeedbackTimer();
      set((state) => ({
        feedbackSubmitting: false,
        feedbackPromptMessageId: null,
        feedbackGiven: { ...state.feedbackGiven, [messageId]: result.rating ?? rating },
      }));
    } catch (error) {
      set({
        feedbackSubmitting: false,
        error: getApiErrorMessage(error, "Gagal mengirim feedback. Silakan coba lagi."),
      });
    }
  },

  dismissFeedback: () => {
    clearFeedbackTimer();
    set({ feedbackPromptMessageId: null });
  },

  resetConversation: () => {
    clearFeedbackTimer();
    set({
      conversationId: null,
      messages: [],
      error: null,
      hasOlder: false,
      anchor: "bottom",
      feedbackPromptMessageId: null,
      feedbackGiven: {},
    });
  },

  clearError: () => set({ error: null }),
}));

/**
 * The welcome turn is synthesized by the backend (DROID.md conversations
 * item 2) — it is not a stored row, so it never counts toward cursor or
 * has-older logic.
 */
const realMessages = (messages: ChatMessage[]) =>
  messages.filter((message) => !message.is_welcome);

const hasWelcome = (messages: ChatMessage[]) =>
  messages.some((message) => message.is_welcome);
