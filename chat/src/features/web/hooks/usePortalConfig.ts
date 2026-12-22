"use client";

import { useEffect, useState } from "react";
import { portalService } from "@/services/portal";
import type { PortalConfig } from "@/types";
import { APP_NAME } from "@/utils/config/variables";

/**
 * Fetch the public portal config (app_name/app_description) once per mount,
 * falling back to NEXT_PUBLIC_APP_NAME when the API is unreachable.
 */
export function usePortalConfig() {
  const [config, setConfig] = useState<PortalConfig | null>(null);

  useEffect(() => {
    let active = true;
    portalService
      .config()
      .then((data) => {
        if (active && data) setConfig(data);
      })
      .catch(() => {
        // Silent: header/login fall back to NEXT_PUBLIC_APP_NAME.
      });
    return () => {
      active = false;
    };
  }, []);

  return {
    appName: config?.app_name ?? APP_NAME,
    appDescription: config?.app_description ?? null,
  };
}
