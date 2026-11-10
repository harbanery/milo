import { http, unwrap } from "@/lib/http";
import type {
  ApiEnvelope,
  Contact,
  PortalConfig,
  QuickChat,
  WelcomeData,
} from "@/types";

export const portalService = {
  /** GET /v1/portal/quick-chats — public, ordered by sort_order. */
  quickChats() {
    return unwrap(
      http.get<QuickChat[], ApiEnvelope<QuickChat[]>>("/portal/quick-chats"),
    );
  },
  /** GET /v1/portal/contacts — public contact cards from active categories. */
  contacts() {
    return unwrap(http.get<Contact[], ApiEnvelope<Contact[]>>("/portal/contacts"));
  },
  /** GET /v1/portal/config — public {app_name, app_description}. */
  config() {
    return unwrap(http.get<PortalConfig, ApiEnvelope<PortalConfig>>("/portal/config"));
  },
  /** GET /v1/portal/welcome — authenticated opening messages + quick chats
   *  for a new conversation (DROID.md: texts served by the backend). */
  welcome() {
    return unwrap(http.get<WelcomeData, ApiEnvelope<WelcomeData>>("/portal/welcome"));
  },
};
