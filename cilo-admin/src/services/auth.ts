import { apiPost } from "@/lib/http";
import type { LoginPayload, LoginResult } from "@/types";

export function loginAdmin(payload: LoginPayload): Promise<LoginResult> {
  return apiPost<LoginResult>("/auth/admin/login", payload);
}
