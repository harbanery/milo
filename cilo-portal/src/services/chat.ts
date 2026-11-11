import { http, unwrap, unwrapWithMeta } from "@/lib/http";
import type {
  ApiEnvelope,
  ChatResponse,
  ConversationDetail,
  ConversationSummary,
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
   * GET /v1/chat/conversations/:id — one ascending page of the conversation
   * messages (DROID.md infinite scroll). Passing lastIdMessage (item 10)
   * switches to cursor mode: the page_size messages strictly older than that
   * message, immune to offset shifts when new messages arrive mid-scroll.
   */
  conversationDetail(id: string, page = 1, pageSize = 20, lastIdMessage?: string) {
    return unwrapWithMeta(
      http.get<ConversationDetail, ApiEnvelope<ConversationDetail>>(
        `/chat/conversations/${id}`,
        {
          params: lastIdMessage
            ? { page_size: pageSize, last_id_message: lastIdMessage }
            : { page, page_size: pageSize },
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
