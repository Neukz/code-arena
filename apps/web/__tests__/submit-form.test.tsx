import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, expect, test, vi } from "vitest";
import { SubmitForm } from "@/components/submit-form";
import { createSubmission } from "@/lib/api";
import type { Language, ProblemDetail } from "@/types";

const { push } = vi.hoisted(() => ({ push: vi.fn() }));

vi.mock("next/navigation", () => ({
  useRouter: () => ({ push }),
}));

vi.mock("@monaco-editor/react", () => ({
  default: ({
    value,
    onChange,
  }: {
    value: string;
    onChange: (value: string) => void;
  }) => (
    <textarea
      aria-label="code"
      value={value}
      onChange={(event) => onChange(event.target.value)}
    />
  ),
}));

vi.mock("@/lib/api", () => ({
  createSubmission: vi.fn(),
}));

const problem: ProblemDetail = {
  id: "problem-1",
  slug: "two-sum",
  title: "Two Sum",
  description: "Add two numbers.",
  difficulty: "easy",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
  test_cases: [],
};

const languages: Language[] = [
  {
    id: "python",
    display_name: "Python 3",
    memory_limit_mb: 256,
    timeout_seconds: 10,
  },
];

beforeEach(() => {
  sessionStorage.clear();
  push.mockReset();
  vi.mocked(createSubmission).mockReset();
});

test("disables submit while a submission is in flight", async () => {
  const user = userEvent.setup();
  let resolveSubmission: (value: { submission_id: string }) => void = () => {};
  vi.mocked(createSubmission).mockImplementation(
    () =>
      new Promise((resolve) => {
        resolveSubmission = resolve;
      }),
  );

  render(<SubmitForm problem={problem} languages={languages} />);

  await user.click(screen.getByRole("button", { name: "Submit" }));

  expect(screen.getByRole("button", { name: "Submitting..." })).toBeDisabled();

  resolveSubmission({ submission_id: "sub-1" });

  await waitFor(() => {
    expect(push).toHaveBeenCalledWith("/submissions/sub-1");
  });
  expect(screen.getByRole("button", { name: "Submit" })).toBeEnabled();
});

test("shows the API error and re-enables submit", async () => {
  const user = userEvent.setup();
  vi.mocked(createSubmission).mockRejectedValue(
    new Error("source_code exceeds maximum length"),
  );

  render(<SubmitForm problem={problem} languages={languages} />);

  await user.click(screen.getByRole("button", { name: "Submit" }));

  expect(
    await screen.findByText("source_code exceeds maximum length"),
  ).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Submit" })).toBeEnabled();
  expect(push).not.toHaveBeenCalled();
});
