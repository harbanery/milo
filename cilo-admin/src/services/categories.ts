import { apiDelete, apiGetList, apiPost, apiPut } from "@/lib/http";
import type { Category } from "@/types";

export interface CategoryListParams {
  search?: string;
  page?: number;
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

/**
 * Every category across pages (filter dropdowns). page_size is owned by
 * system_settings now (DROID.md fix-list), so "fetch all" walks the pages
 * via meta.total_pages instead of sending a big page_size param.
 */
export async function listAllCategories(): Promise<Category[]> {
  const first = await listCategories({ page: 1 });
  const items = [...first.items];
  for (let page = 2; page <= (first.meta?.total_pages ?? 1); page += 1) {
    const next = await listCategories({ page });
    items.push(...next.items);
  }
  return items;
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
