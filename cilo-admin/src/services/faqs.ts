import { apiDelete, apiGetList, apiPost, apiPut } from "@/lib/http";
import type { Faq } from "@/types";

export interface FaqListParams {
  search?: string;
  status?: string;
  page?: number;
  page_size?: number;
}

/** Mirrors faq.CreateFaqRequest / UpdateFaqRequest. */
export interface FaqPayload {
  question?: string;
  answer?: string;
  category_id?: string | null;
  status?: string;
}

export function listFaqs(
  params: FaqListParams
): ReturnType<typeof apiGetList<Faq>> {
  return apiGetList<Faq>("/admin/faqs", params);
}

export async function createFaq(payload: FaqPayload): Promise<void> {
  await apiPost<unknown>("/admin/faqs", payload);
}

export async function updateFaq(id: string, payload: FaqPayload): Promise<void> {
  await apiPut<unknown>(`/admin/faqs/${id}`, payload);
}

export function deleteFaq(id: string): Promise<void> {
  return apiDelete(`/admin/faqs/${id}`);
}
