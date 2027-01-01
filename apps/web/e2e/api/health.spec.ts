import { expect, test } from "@playwright/test";
import type { HealthResponse } from "@/types";

for (const path of ["/healthz", "/readyz"]) {
  test(
    `${path} reports a healthy stack`,
    { tag: "@smoke" },
    async ({ request }) => {
      const res = await request.get(path);
      expect(res.status()).toBe(200);
      expect(((await res.json()) as HealthResponse).status).toBeTruthy();
    },
  );
}
