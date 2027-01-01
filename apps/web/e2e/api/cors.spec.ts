import { expect, test } from "@playwright/test";
import { WEB_URL } from "../support/env";

const webOrigin = new URL(WEB_URL).origin;

test("the web origin may call the API", async ({ request }) => {
  const res = await request.get("/api/v1/problems", {
    headers: { origin: webOrigin },
  });
  expect(res.headers()["access-control-allow-origin"]).toBe(webOrigin);

  const preflight = await request.fetch("/api/v1/submissions", {
    method: "OPTIONS",
    headers: {
      origin: webOrigin,
      "access-control-request-method": "POST",
      "access-control-request-headers": "content-type",
    },
  });
  expect(preflight.status()).toBe(204);
  expect(preflight.headers()["access-control-allow-origin"]).toBe(webOrigin);
  expect(preflight.headers()["access-control-allow-methods"]).toContain("POST");
});

test("another origin may not", async ({ request }) => {
  const res = await request.get("/api/v1/problems", {
    headers: { origin: "https://evil.example" },
  });
  expect(res.headers()).not.toHaveProperty("access-control-allow-origin");
});
