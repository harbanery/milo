/**
 * Environment variables and constants.
 * NEXT_PUBLIC_* values are injected at Docker build time (ARG), with local defaults.
 */
export const API_URL =
  process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:3081/v1";

export const APP_NAME = process.env.NEXT_PUBLIC_APP_NAME ?? "Cilo";

/** localStorage key for the persisted auth session (zustand persist). */
export const AUTH_STORAGE_KEY = "cilo-portal-auth";
