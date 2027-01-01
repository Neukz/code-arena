import { afterEach, beforeEach, expect, test, vi } from "vitest";
import {
  ApiError,
  createSubmission,
  getProblem,
  listProblems,
} from "@/lib/api";

const fetchMock = vi.fn<typeof fetch>();

beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
  vi.unstubAllGlobals();
  fetchMock.mockReset();
});

function jsonResponse(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
}

test("turns the error envelope into an ApiError", async () => {
  fetchMock.mockResolvedValue(
    jsonResponse(404, {
      error: { code: "not_found", message: "problem not found" },
    }),
  );

  const err = await getProblem("missing").catch((e: unknown) => e);

  expect(err).toBeInstanceOf(ApiError);
  expect(err).toMatchObject({
    status: 404,
    code: "not_found",
    message: "problem not found",
  });
});

test("falls back to a generic error when the body is not the envelope", async () => {
  fetchMock.mockResolvedValue(new Response("Bad Gateway", { status: 502 }));

  const err = await getProblem("two-sum").catch((e: unknown) => e);

  expect(err).toMatchObject({
    status: 502,
    code: "unknown_error",
    message: "Request failed with status 502",
  });
});

test("encodes the slug in the path", async () => {
  fetchMock.mockResolvedValue(jsonResponse(200, { slug: "a/b" }));

  await getProblem("a/b");

  expect(String(fetchMock.mock.calls[0][0])).toMatch(
    /\/api\/v1\/problems\/a%2Fb$/,
  );
});

test("returns an empty list when the response has no data", async () => {
  fetchMock.mockResolvedValue(jsonResponse(200, {}));

  await expect(listProblems()).resolves.toEqual([]);
});

test("posts a submission as JSON", async () => {
  fetchMock.mockResolvedValue(jsonResponse(202, { submission_id: "sub-1" }));
  const request = {
    problem_id: "p",
    language_id: "python",
    source_code: "print(1)",
  };

  await expect(createSubmission(request)).resolves.toEqual({
    submission_id: "sub-1",
  });

  const [url, init] = fetchMock.mock.calls[0];
  expect(String(url)).toMatch(/\/api\/v1\/submissions$/);
  expect(init).toMatchObject({ method: "POST", body: JSON.stringify(request) });
  expect(init?.headers).toMatchObject({ "content-type": "application/json" });
});
