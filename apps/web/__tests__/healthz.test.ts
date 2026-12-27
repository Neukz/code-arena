import { expect, test } from "vitest";
import { GET } from "@/app/healthz/route";

test("reports ok without calling the API", async () => {
  const res = GET();

  expect(res.status).toBe(200);
  await expect(res.json()).resolves.toEqual({ status: "ok" });
});
