import { expect, test } from "@playwright/test";
import type { ListLanguagesResponse, ListProblemsResponse } from "@/types";
import { expectError, getProblem } from "../support/api";

test("the problem list contains the seeded problems", async ({ request }) => {
  const res = await request.get("/api/v1/problems");
  expect(res.status()).toBe(200);
  const { data } = (await res.json()) as ListProblemsResponse;
  expect(data.map((p) => p.slug)).toEqual(
    expect.arrayContaining(["two-sum", "reverse-string"]),
  );
  for (const p of data) {
    expect(["easy", "medium", "hard"]).toContain(p.difficulty);
  }
});

test("problem detail returns the seeded problem", async ({ request }) => {
  const problem = await getProblem(request, "two-sum");
  expect(problem.title).toBe("Two Sum");
  expect(problem.description).toContain("target");
  expect(problem.test_cases[0]).toMatchObject({
    name: "Sample 1",
    input: "2 7 11 15\n9",
    expected_output: "0 1",
  });
});

test("the language list contains every supported language with its limits", async ({
  request,
}) => {
  const res = await request.get("/api/v1/languages");
  expect(res.status()).toBe(200);
  const { data } = (await res.json()) as ListLanguagesResponse;
  expect(data.map((l) => l.id)).toEqual(
    expect.arrayContaining(["python", "javascript", "go"]),
  );
  for (const lang of data) {
    expect(lang.display_name).toBeTruthy();
    expect(lang.memory_limit_mb).toBeGreaterThan(0);
    expect(lang.timeout_seconds).toBeGreaterThan(0);
  }
});

test("an unknown problem slug returns 404", async ({ request }) => {
  await expectError(
    await request.get("/api/v1/problems/no-such-problem"),
    404,
    "not_found",
  );
});
