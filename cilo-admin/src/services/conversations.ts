import { apiGet, apiGetList } from "@/lib/http";
import type { Conversation, ConversationDetail } from "@/types";

export interface ConversationListParams {
  search?: string;
  page?: number;
  page_size?: number;
}

export function listConversations(
  params: ConversationListParams
): ReturnType<typeof apiGetList<Conversation>> {
  return apiGetList<Conversation>("/admin/conversations", params);
}

export function getConversationDetail(id: string): Promise<ConversationDetail> {
  return apiGet<ConversationDetail>(`/admin/conversations/${id}`);
}
