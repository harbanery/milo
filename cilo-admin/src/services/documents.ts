import { apiDelete, apiGetList, apiPost, apiPut } from "@/lib/http";
import type { DocumentItem } from "@/types";

export interface DocumentListParams {
  search?: string;
  category_id?: string;
  status?: string;
  page?: number;
  page_size?: number;
}

export interface DocumentPayload {
  title: string;
  category_id: string;
  version: string;
  description?: string;
}

export function listDocuments(
  params: DocumentListParams
): ReturnType<typeof apiGetList<DocumentItem>> {
  return apiGetList<DocumentItem>("/admin/documents", params);
}

export async function createDocument(
  input: DocumentPayload & { file: File }
): Promise<DocumentItem> {
  const form = new FormData();
  form.append("file", input.file);
  form.append("title", input.title);
  form.append("category_id", input.category_id);
  form.append("version", input.version);
  if (input.description) {
    form.append("description", input.description);
  }
  const result = await apiPost<{ document: DocumentItem }>(
    "/admin/documents",
    form
  );
  return result.document;
}

export async function updateDocument(
  id: string,
  payload: Partial<DocumentPayload>
): Promise<DocumentItem> {
  const result = await apiPut<{ document: DocumentItem }>(
    `/admin/documents/${id}`,
    payload
  );
  return result.document;
}

export function deleteDocument(id: string): Promise<void> {
  return apiDelete(`/admin/documents/${id}`);
}

export async function reindexDocument(id: string): Promise<DocumentItem> {
  const result = await apiPost<{ document: DocumentItem }>(
    `/admin/documents/${id}/reindex`
  );
  return result.document;
}
