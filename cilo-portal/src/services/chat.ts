import { http, unwrap, unwrapWithMeta } from "@/lib/http";
import type {
  ApiEnvelope,
  ChatResponse,
  ConversationDetail,
  ConversationSummary,
  TopicResponse,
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
   * GET /v1/chat/topics/:categoryId — the backend-served bot reply for a
   * picked quick-chat CATEGORY chip (DROID.md conversations item 1): two
   * bubbles; the second carries the category's quick chats as chips when it
   * has any, otherwise both are text only.
   */
  topic(categoryId: string) {
    return unwrap(
      http.get<TopicResponse, ApiEnvelope<TopicResponse>>(
        `/chat/topics/${categoryId}`,
      ),
    );
  },

  /**
   * GET /v1/chat/conversations — one page of the user's history
   * (DROID.md infinite scroll).
   */
  conversations(page = 1, pageSize = 10) {
    return unwrapWithMeta(
      http.get<ConversationSummary[], ApiEnvelope<ConversationSummary[]>>(
        "/chat/conversations",
        { params: { page, page_size: pageSize } },
      ),
    );
  },

  /**
   * GET /v1/chat/conversations/:id — one ascending window (10 messages) of
   * the conversation transcript (DROID.md item 2: cursor pagination; the
   * page/page_size params are taken out). Without a cursor the 10 newest
   * messages load; passing the OLDEST loaded message's id via
   * lastMessageId loads the 10 messages strictly older than it.
   */
  conversationDetail(id: string, lastMessageId?: string) {
    return unwrapWithMeta(
      http.get<ConversationDetail, ApiEnvelope<ConversationDetail>>(
        `/chat/conversations/${id}`,
        {
          params: lastMessageId
            ? { last_message_id: lastMessageId }
            : undefined,
        },
      ),
    );
  },

  /** DELETE /v1/chat/conversations/:id — remove a conversation (DROID.md). */
  deleteConversation(id: string) {
    return unwrap(
      http.delete<null, ApiEnvelope<null>>(`/chat/conversations/${id}`),
    );
  },
};
