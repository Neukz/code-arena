import { expect, type APIRequestContext } from "@playwright/test";
import type {
  CreateSubmissionRequest,
  CreateSubmissionResponse,
  ErrorResponse,
  ProblemDetail,
  SubmissionStatusResponse,
} from "@/types";
import { API_URL } from "./env";

export async function getProblem(
  request: APIRequestContext,
  slug: string,
): Promise<ProblemDetail> {
  const res = await request.get(`${API_URL}/api/v1/problems/${slug}`);
  expect(res.status(), `GET problem ${slug}`).toBe(200);
  return (await res.json()) as ProblemDetail;
}

export async function submit(
  request: APIRequestContext,
  body: CreateSubmissionRequest,
): Promise<string> {
  const res = await request.post(`${API_URL}/api/v1/submissions`, {
    data: body,
  });
  expect(res.status(), `POST submission: ${await res.text()}`).toBe(202);
  return ((await res.json()) as CreateSubmissionResponse).submission_id;
}

export async function getSubmission(
  request: APIRequestContext,
  id: string,
): Promise<SubmissionStatusResponse> {
  const res = await request.get(`${API_URL}/api/v1/submissions/${id}`);
  expect(res.status(), `GET submission ${id}`).toBe(200);
  return (await res.json()) as SubmissionStatusResponse;
}

const terminal = new Set(["completed", "failed"]);

// Polls until the submission is completed or failed; onStatus sees every status observed.
export async function waitForResult(
  request: APIRequestContext,
  id: string,
  onStatus?: (status: string) => void,
): Promise<SubmissionStatusResponse> {
  let last: SubmissionStatusResponse | undefined;
  await expect
    .poll(
      async () => {
        last = await getSubmission(request, id);
        onStatus?.(last.status);
        return terminal.has(last.status);
      },
      {
        message: `submission ${id} did not finish`,
        timeout: 200_000,
        intervals: [250, 500, 1000],
      },
    )
    .toBe(true);
  return last!;
}

export async function submitAndWait(
  request: APIRequestContext,
  body: CreateSubmissionRequest,
): Promise<SubmissionStatusResponse> {
  return waitForResult(request, await submit(request, body));
}

export async function expectError(
  res: { status(): number; json(): Promise<unknown> },
  status: number,
  code: string,
): Promise<ErrorResponse> {
  expect(res.status()).toBe(status);
  const body = (await res.json()) as ErrorResponse;
  expect(body.error.code).toBe(code);
  expect(body.error.message).toBeTruthy();
  return body;
}
