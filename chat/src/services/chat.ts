import { http, unwrap } from "@/lib/http";
import type {
  ApiEnvelope,
  ChatResponse,
  ConversationDetail,
  ConversationHistory,
  FeedbackPayload,
  FeedbackResult,
} from "@/types";

export interface SendMessagePayload {
  conversation_id?: string;
  message: string;
}

export const chatService = {
  /** POST /v1/chat — send a text message, get ordered bubbles + citations. */
  send(payload: SendMessagePayload) {
    return unwrap(
      http.post<ChatResponse, ApiEnvelope<ChatResponse>>("/chat", payload),
    );
  },

  /**
   * POST /v1/chat (multipart) — send a message with an image attachment and
   * optional text (DROID.md chat upload image).
   */
  sendWithImage(payload: {
    conversation_id?: string;
    message?: string;
    image: File;
  }) {
    const form = new FormData();
    if (payload.conversation_id) {
      form.append("conversation_id", payload.conversation_id);
    }
    if (payload.message?.trim()) {
      form.append("message", payload.message.trim());
    }
    form.append("image", payload.image);
    return unwrap(
      http.post<ChatResponse, ApiEnvelope<ChatResponse>>("/chat", form),
    );
  },

  /**
   * GET /v1/chat/conversations — one page of the user's history
   * (DROID.md infinite scroll; page_size comes from system_settings, so
   * only `page` is sent). The payload nests the pagination meta inside
   * data (api-mobile.md): {"conversations": [...], "meta": {...}}.
   *
   * DROID.md fix-list (db campion): ids are BIGINT — the API serializes
   * them as JSON numbers, so they are normalized to strings here to keep
   * the store comparisons (id === conversationId) and the string-typed
   * request fields (conversation_id, message_id) consistent.
   */
  conversations(page = 1) {
    return unwrap(
      http.get<ConversationHistory, ApiEnvelope<ConversationHistory>>(
        "/chat/conversations",
        { params: { page } },
      ),
    ).then((data) => ({
      ...data,
      conversations: data.conversations.map((item) => ({
        ...item,
        id: String(item.id),
      })),
    }));
  },

  /**
   * GET /v1/chat/conversations/:id — one ascending window (10 messages) of
   * the conversation transcript (DROID.md item 2: cursor pagination; the
   * page/page_size params are taken out). Without a cursor the 10 newest
   * messages load; passing the OLDEST loaded message's id via
   * lastMessageId loads the 10 messages strictly older than it.
   * BigInt ids are normalized to strings (see conversations()).
   */
  conversationDetail(id: string | number, lastMessageId?: string | number) {
    return unwrap(
      http.get<ConversationDetail, ApiEnvelope<ConversationDetail>>(
        `/chat/conversations/${id}`,
        {
          params: lastMessageId
            ? { last_message_id: lastMessageId }
            : undefined,
        },
      ),
    ).then((data) => ({
      ...data,
      conversation: { ...data.conversation, id: String(data.conversation.id) },
      messages: data.messages.map((message) => ({
        ...message,
        id: String(message.id),
      })),
    }));
  },

  /** DELETE /v1/chat/conversations/:id — remove a conversation (DROID.md). */
  deleteConversation(id: string) {
    return unwrap(
      http.delete<null, ApiEnvelope<null>>(`/chat/conversations/${id}`),
    );
  },

  /**
   * POST /v1/chat/feedback — rate a bot answer puas/tidak puas
   * (DROID.md fix-list: boolean rating — true = puas, false = tidak
   * puas; the aggregated kepuasan shows on the admin dashboard).
   */
  sendFeedback(payload: FeedbackPayload) {
    return unwrap(
      http.post<FeedbackResult, ApiEnvelope<FeedbackResult>>(
        "/chat/feedback",
        // BigInt message ids may arrive as numbers — the API field is a
        // string, so normalize (DROID.md fix-list db campion).
        { ...payload, message_id: String(payload.message_id) },
      ),
    );
  },
};
