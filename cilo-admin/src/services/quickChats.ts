import { apiDelete, apiGetList, apiPost, apiPut } from "@/lib/http";
import type { QuickChat, QuickChatCategory } from "@/types";

export interface QuickChatListParams {
  page?: number;
  page_size?: number;
}

/** Mirrors quickchat.CreateQuickChatRequest / UpdateQuickChatRequest. */
export interface QuickChatPayload {
  category_id?: string | null;
  /** Instant-reply command; must start with "/" and be unique when non-empty. */
  shortcut?: string;
  title?: string;
  message?: string;
  status?: string;
  usage_count?: number;
}

// GET /admin/quick-chats returns a plain array (no pagination meta).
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

/** Mirrors quickchat.CreateQuickChatCategoryRequest. */
export interface QuickChatCategoryPayload {
  name: string;
  sort_order: number;
}

// Quick chat categories (Master Chat Cepat tags).
export function listQuickChatCategories(): ReturnType<
  typeof apiGetList<QuickChatCategory>
> {
  return apiGetList<QuickChatCategory>("/admin/quick-chat-categories");
}

export async function createQuickChatCategory(
  payload: QuickChatCategoryPayload
): Promise<void> {
  await apiPost<unknown>("/admin/quick-chat-categories", payload);
}

export async function updateQuickChatCategory(
  id: string,
  payload: QuickChatCategoryPayload
): Promise<void> {
  await apiPut<unknown>(`/admin/quick-chat-categories/${id}`, payload);
}

export function deleteQuickChatCategory(id: string): Promise<void> {
  return apiDelete(`/admin/quick-chat-categories/${id}`);
}
