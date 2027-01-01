import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { SubmissionStatus } from "@/components/submission-status";
import { getSubmission } from "@/lib/api";
import type { SubmissionStatusResponse } from "@/types";

vi.mock("@/lib/api", () => ({
  getSubmission: vi.fn(),
}));

function submission(
  overrides: Partial<SubmissionStatusResponse> = {},
): SubmissionStatusResponse {
  return {
    id: "sub-1",
    problem_id: "problem-1",
    problem_slug: "two-sum",
    problem_title: "Two Sum",
    language_id: "python",
    status: "pending",
    results: [],
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    ...overrides,
  };
}

function renderStatus(initialData: SubmissionStatusResponse) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <SubmissionStatus
        submissionId={initialData.id}
        initialData={initialData}
      />
    </QueryClientProvider>,
  );
}

afterEach(() => {
  vi.useRealTimers();
  vi.mocked(getSubmission).mockReset();
});

test("shows Queued and polls while pending", async () => {
  vi.useFakeTimers();
  const pending = submission();
  vi.mocked(getSubmission).mockResolvedValue(pending);

  renderStatus(pending);

  expect(screen.getByText("Queued")).toBeInTheDocument();

  await vi.advanceTimersByTimeAsync(0);
  expect(getSubmission).toHaveBeenCalledTimes(1);

  await vi.advanceTimersByTimeAsync(1500);
  expect(getSubmission).toHaveBeenCalledTimes(2);
});

test("shows the verdict without a Completed badge and stops polling", async () => {
  vi.useFakeTimers();
  const completed = submission({
    status: "completed",
    overall_verdict: "wrong_answer",
    results: [
      {
        test_case_id: "tc-1",
        name: "Sample 1",
        verdict: "wrong_answer",
        input: "2 7 11 15\n9",
        expected_output: "0 1",
        stdout: "1 0",
      },
    ],
  });
  vi.mocked(getSubmission).mockResolvedValue(completed);

  renderStatus(completed);

  expect(screen.getAllByText("Wrong answer").length).toBeGreaterThan(0);
  expect(screen.queryByText("Completed")).not.toBeInTheDocument();
  expect(screen.getByText("Input:")).toBeInTheDocument();

  await vi.advanceTimersByTimeAsync(0);
  const callsAfterMount = vi.mocked(getSubmission).mock.calls.length;

  await vi.advanceTimersByTimeAsync(1500);
  expect(getSubmission).toHaveBeenCalledTimes(callsAfterMount);
});

test("shows Failed and the error message", () => {
  const failed = submission({
    status: "failed",
    error_message: "failed to enqueue job",
  });
  vi.mocked(getSubmission).mockResolvedValue(failed);

  renderStatus(failed);

  expect(screen.getByText("Failed")).toBeInTheDocument();
  expect(screen.getByText("failed to enqueue job")).toBeInTheDocument();
});

test("does not render input or output for a hidden test case", () => {
  const hidden = submission({
    status: "completed",
    overall_verdict: "accepted",
    results: [
      {
        test_case_id: "tc-hidden",
        name: "Hidden 1",
        verdict: "accepted",
      },
    ],
  });
  vi.mocked(getSubmission).mockResolvedValue(hidden);

  renderStatus(hidden);

  expect(screen.getByText("Hidden 1")).toBeInTheDocument();
  expect(screen.queryByText("Input:")).not.toBeInTheDocument();
  expect(screen.queryByText("Your output:")).not.toBeInTheDocument();
});

test("shows execution time and memory only when measured", () => {
  const completed = submission({
    status: "completed",
    overall_verdict: "time_limit_exceeded",
    results: [
      {
        test_case_id: "tc-1",
        name: "Hidden 1",
        verdict: "accepted",
        execution_time_ms: 42,
        memory_used_mb: 12,
      },
      {
        test_case_id: "tc-2",
        name: "Hidden 2",
        verdict: "time_limit_exceeded",
        execution_time_ms: 2000,
      },
    ],
  });
  vi.mocked(getSubmission).mockResolvedValue(completed);

  renderStatus(completed);

  expect(screen.getByText("42 ms")).toBeInTheDocument();
  expect(screen.getByText("12 MB")).toBeInTheDocument();
  expect(screen.getByText("2000 ms")).toBeInTheDocument();
  expect(screen.getAllByText(/MB$/)).toHaveLength(1);
});

test("keeps the last status when a refresh fails", async () => {
  vi.mocked(getSubmission).mockRejectedValue(new Error("network down"));

  renderStatus(submission());

  expect(
    await screen.findByText(/Failed to refresh status: network down/),
  ).toBeInTheDocument();
  expect(screen.getByText("Queued")).toBeInTheDocument();
});

test.each([
  ["accepted", "Accepted"],
  ["wrong_answer", "Wrong answer"],
  ["runtime_error", "Runtime error"],
  ["time_limit_exceeded", "Time limit exceeded"],
  ["memory_limit_exceeded", "Memory limit exceeded"],
  ["compile_error", "Compile error"],
  ["internal_error", "Internal error"],
])(
  "shows the %s verdict as %s, overall and per test case",
  (verdict, label) => {
    const completed = submission({
      status: "completed",
      overall_verdict: verdict,
      results: [
        {
          test_case_id: "tc-1",
          name: "Sample 1",
          verdict,
          input: "1",
          expected_output: "1",
          stdout: "",
        },
        { test_case_id: "tc-2", name: "Hidden 1", verdict },
      ],
    });
    vi.mocked(getSubmission).mockResolvedValue(completed);

    renderStatus(completed);

    expect(screen.getAllByText(label, { exact: true })).toHaveLength(3);
  },
);
