import { http, unwrap } from "@/lib/http";
import type { ApiEnvelope, SessionPayload, SsoDevPayload, User } from "@/types";

export const authService = {
  /** Dev-mode SSO login: POST /v1/auth/sso with {email, name, ...}. */
  sso(payload: SsoDevPayload) {
    return unwrap(http.post<SessionPayload, ApiEnvelope<SessionPayload>>("/auth/sso", payload));
  },
  /** GET /v1/auth/me */
  me() {
    return unwrap(http.get<User, ApiEnvelope<User>>("/auth/me"));
  },
};
