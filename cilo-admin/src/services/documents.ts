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

// The backend returns the document object directly (not wrapped), so no
// `{ document: ... }` unwrapping is needed here.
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
  return apiPost<DocumentItem>("/admin/documents", form);
}

export async function updateDocument(
  id: string,
  payload: Partial<DocumentPayload>
): Promise<DocumentItem> {
  return apiPut<DocumentItem>(`/admin/documents/${id}`, payload);
}

export function deleteDocument(id: string): Promise<void> {
  return apiDelete(`/admin/documents/${id}`);
}

/** POST /:id/reindex returns `{ document_id, status }`, not the document. */
export async function reindexDocument(
  id: string
): Promise<{ document_id: string; status: string }> {
  return apiPost<{ document_id: string; status: string }>(
    `/admin/documents/${id}/reindex`
  );
}
