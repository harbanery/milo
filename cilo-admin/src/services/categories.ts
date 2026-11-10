import { apiDelete, apiGetList, apiPost, apiPut } from "@/lib/http";
import type { Category } from "@/types";

export interface CategoryListParams {
  search?: string;
  page?: number;
  page_size?: number;
}

/** Mirrors category.CreateCategoryRequest / UpdateCategoryRequest. */
export interface CategoryPayload {
  code?: string;
  name?: string;
  contact_name?: string;
  phone?: string;
  service_hours?: string;
  description?: string;
  status?: string;
  color?: string;
  icon?: string;
  is_default?: boolean;
}

export function listCategories(
  params?: CategoryListParams
): ReturnType<typeof apiGetList<Category>> {
  return apiGetList<Category>("/admin/categories", params);
}

export async function createCategory(payload: CategoryPayload): Promise<void> {
  await apiPost<unknown>("/admin/categories", payload);
}

export async function updateCategory(
  id: string,
  payload: CategoryPayload
): Promise<void> {
  await apiPut<unknown>(`/admin/categories/${id}`, payload);
}

export function deleteCategory(id: string): Promise<void> {
  return apiDelete(`/admin/categories/${id}`);
}
