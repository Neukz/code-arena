// Base URLs of the stack under test; the defaults match docker compose up.
export const API_URL = process.env.E2E_API_URL ?? "http://localhost:8080";
export const WEB_URL = process.env.E2E_WEB_URL ?? "http://localhost:3000";
