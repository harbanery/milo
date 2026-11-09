// Environment variables & shared constants (see docs/SPEC.md section 1).

export const API_URL =
  process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:3081/v1";

export const APP_NAME = process.env.NEXT_PUBLIC_APP_NAME ?? "Cilo Admin";

export const PAGE_SIZE = 10;
