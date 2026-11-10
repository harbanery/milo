import { apiDelete, apiGetList, apiPost, apiPut } from "@/lib/http";
import type { QuickChat } from "@/types";

export interface QuickChatListParams {
  page?: number;
  page_size?: number;
}

export interface QuickChatPayload {
  label: string;
  prompt: string;
  /** Optional instant-reply command; must start with "/" and be unique. */
  shortcut: string;
  /** Required when shortcut is filled: the template answer to serve. */
  answer: string;
  sort_order: number;
  status: string;
}

export function listQuickChats(
  params?: QuickChatListParams
): ReturnType<typeof apiGetList<QuickChat>> {
  return apiGetList<QuickChat>("/admin/quick-chats", params);
}

export async function createQuickChat(
  payload: QuickChatPayload
): Promise<void> {
  await apiPost<unknown>("/admin/quick-chats", payload);
}

export async function updateQuickChat(
  id: string,
  payload: QuickChatPayload
): Promise<void> {
  await apiPut<unknown>(`/admin/quick-chats/${id}`, payload);
}

export function deleteQuickChat(id: string): Promise<void> {
  return apiDelete(`/admin/quick-chats/${id}`);
}
