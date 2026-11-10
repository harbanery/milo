import { http, unwrap } from "@/lib/http";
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
  /** POST /v1/chat — send a message, get ordered bubbles + citations. */
  send(payload: SendMessagePayload) {
    return unwrap(
      http.post<ChatResponse, ApiEnvelope<ChatResponse>>("/chat", payload),
    );
  },
  /** GET /v1/chat/conversations — current user's history. */
  conversations() {
    return unwrap(
      http.get<ConversationSummary[], ApiEnvelope<ConversationSummary[]>>(
        "/chat/conversations",
      ),
    );
  },
  /** GET /v1/chat/conversations/:id — full conversation with bubbles. */
  conversationDetail(id: string) {
    return unwrap(
      http.get<ConversationDetail, ApiEnvelope<ConversationDetail>>(
        `/chat/conversations/${id}`,
      ),
    );
  },
};
