import { http, unwrap } from "@/lib/http";
import type {
  ApiEnvelope,
  ChatResponse,
  ConversationDetail,
  ConversationSummary,
  FeedbackPayload,
} from "@/types";

export interface SendMessagePayload {
  conversation_id?: string;
  message: string;
}

export const chatService = {
  /** POST /v1/chat — send a message, get the RAG answer with citations. */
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
  /** GET /v1/chat/conversations/:id — full conversation with citations. */
  conversationDetail(id: string) {
    return unwrap(
      http.get<ConversationDetail, ApiEnvelope<ConversationDetail>>(
        `/chat/conversations/${id}`,
      ),
    );
  },
  /** POST /v1/chat/feedback {message_id, rating}. */
  feedback(payload: FeedbackPayload) {
    return unwrap(
      http.post<unknown, ApiEnvelope<unknown>>("/chat/feedback", payload),
    );
  },
};
