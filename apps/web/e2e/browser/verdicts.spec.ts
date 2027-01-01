import { expect, test } from "@playwright/test";
import { getProblem, submit } from "../support/api";
import { programs } from "../support/programs";

// Each verdict's rendering is covered by the component tests; this checks that the
// status page renders a real failing result from the stack. The accepted case is the journey.
test("the status page shows a real wrong answer", async ({ page, request }) => {
  const problem = await getProblem(request, "reverse-string");
  const id = await submit(request, {
    problem_id: problem.id,
    language_id: "python",
    source_code: programs.python.wrong_answer!,
  });

  // The page polls on its own until the verdict arrives.
  await page.goto(`/submissions/${id}`);
  await expect(page.getByRole("heading", { name: "Test results" })).toBeVisible(
    { timeout: 200_000 },
  );
  await expect(page.getByText("Wrong answer", { exact: true })).toHaveCount(3);

  const sample = page.getByRole("listitem").filter({ hasText: "Sample 1" });
  await expect(sample).toContainText("olleh");
  await expect(sample.getByText("Your output:")).toBeVisible();

  const hidden = page.getByRole("listitem").filter({ hasText: "Hidden 1" });
  await expect(hidden.getByText("Input:")).toHaveCount(0);
  await expect(hidden.getByText("Your output:")).toHaveCount(0);
});
