import AxeBuilder from "@axe-core/playwright";
import { expect, test, type Page } from "@playwright/test";
import { getProblem, submitAndWait } from "../support/api";
import { programs } from "../support/programs";

async function expectNoSeriousViolations(page: Page) {
  const { violations } = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
    .analyze();
  const serious = violations.filter(
    (v) => v.impact === "serious" || v.impact === "critical",
  );
  expect(
    serious.map(
      (v) =>
        `${v.id}: ${v.help} (${v.nodes.map((n) => n.target.join(" ")).join(", ")})`,
    ),
  ).toEqual([]);
}

test("the problem list has no serious accessibility violations", async ({
  page,
}) => {
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: "Problems", level: 1 }),
  ).toBeVisible();
  await expectNoSeriousViolations(page);
});

test("the problem page has no serious accessibility violations", async ({
  page,
}) => {
  await page.goto("/problems/reverse-string");
  await expect(page.locator(".monaco-editor").first()).toBeVisible({
    timeout: 30_000,
  });
  await expectNoSeriousViolations(page);
});

test("the submission page has no serious accessibility violations", async ({
  page,
  request,
}) => {
  const problem = await getProblem(request, "reverse-string");
  const result = await submitAndWait(request, {
    problem_id: problem.id,
    language_id: "python",
    source_code: programs.python.wrong_answer!,
  });
  await page.goto(`/submissions/${result.id}`);
  await expect(
    page.getByRole("heading", { name: "Test results" }),
  ).toBeVisible();
  await expectNoSeriousViolations(page);
});
