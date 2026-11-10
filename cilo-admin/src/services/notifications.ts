import { apiGet, apiPut } from "@/lib/http";
import type { Notification, PaginationMeta } from "@/types";

export interface NotificationListParams {
  unread?: "1" | "0";
  page?: number;
  page_size?: number;
}

export interface NotificationListResult {
  notifications: Notification[];
  meta: PaginationMeta | null;
}

export function listNotifications(
  params?: NotificationListParams
): Promise<NotificationListResult> {
  return apiGet<NotificationListResult>("/admin/notifications", params);
}

export function getUnreadCount(): Promise<number> {
  return apiGet<{ unread: number }>("/admin/notifications/unread-count").then(
    (result) => result.unread
  );
}

export function markNotificationRead(id: string): Promise<void> {
  return apiPut<void>(`/admin/notifications/${id}/read`);
}

export function markAllNotificationsRead(): Promise<void> {
  return apiPut<void>("/admin/notifications/read-all");
}
