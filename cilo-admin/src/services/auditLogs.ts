import { apiGetList } from "@/lib/http";
import type { AuditLog } from "@/types";

export interface AuditLogListParams {
  module?: string;
  action?: string;
  /** Backend accepts ?result= (alias ?status=). */
  result?: string;
  start?: string;
  end?: string;
  page?: number;
  page_size?: number;
}

export function listAuditLogs(
  params: AuditLogListParams
): ReturnType<typeof apiGetList<AuditLog>> {
  return apiGetList<AuditLog>("/admin/audit-logs", params);
}
