import { act, render, screen, waitFor } from "@testing-library/react";
import { hydrateRoot } from "react-dom/client";
import { renderToString } from "react-dom/server";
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

test("shows the saved language and draft after hydrating server-rendered HTML", async () => {
  const twoLanguages: Language[] = [
    { id: "go", display_name: "Go", memory_limit_mb: 512, timeout_seconds: 30 },
    {
      id: "javascript",
      display_name: "JavaScript",
      memory_limit_mb: 256,
      timeout_seconds: 10,
    },
  ];
  const form = <SubmitForm problem={problem} languages={twoLanguages} />;
  // The server has no sessionStorage, so it renders the defaults.
  const serverHtml = renderToString(form);

  sessionStorage.setItem("codearena:language", "javascript");
  sessionStorage.setItem("codearena:draft:problem-1", "console.log(1)");
  const container = document.createElement("div");
  container.innerHTML = serverHtml;
  document.body.appendChild(container);
  await act(async () => {
    hydrateRoot(container, form, { onRecoverableError: () => {} });
  });

  expect(screen.getByRole("combobox")).toHaveValue("javascript");
  expect(screen.getByLabelText("code")).toHaveValue("console.log(1)");

  vi.mocked(createSubmission).mockResolvedValue({ submission_id: "sub-2" });
  await userEvent.setup().click(screen.getByRole("button", { name: "Submit" }));
  expect(createSubmission).toHaveBeenCalledWith({
    problem_id: "problem-1",
    language_id: "javascript",
    source_code: "console.log(1)",
  });
  container.remove();
});

test("keeps working with the latest values when sessionStorage cannot store them", async () => {
  const user = userEvent.setup();
  // A full or disabled storage: every write throws.
  const setItem = vi
    .spyOn(Storage.prototype, "setItem")
    .mockImplementation(() => {
      throw new DOMException("quota exceeded", "QuotaExceededError");
    });
  vi.mocked(createSubmission).mockResolvedValue({ submission_id: "sub-3" });
  const otherProblem = { ...problem, id: "problem-quota" };

  render(<SubmitForm problem={otherProblem} languages={languages} />);
  await user.type(screen.getByLabelText("code"), "print(2)");
  await user.click(screen.getByRole("button", { name: "Submit" }));

  expect(setItem).toHaveBeenCalled();
  expect(screen.getByLabelText("code")).toHaveValue("print(2)");
  expect(createSubmission).toHaveBeenCalledWith({
    problem_id: "problem-quota",
    language_id: "python",
    source_code: "print(2)",
  });
  setItem.mockRestore();
});
