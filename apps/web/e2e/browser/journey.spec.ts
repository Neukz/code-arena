import { expect, test } from "@playwright/test";
import { setEditorCode, waitForHydration } from "../support/editor";
import { programs } from "../support/programs";

test(
  "solve a problem from the problem list to an accepted verdict",
  { tag: "@core" },
  async ({ page }) => {
    await page.goto("/");
    await expect(
      page.getByRole("heading", { name: "Problems", level: 1 }),
    ).toBeVisible();
    await page.getByRole("link", { name: /Reverse String/ }).click();

    await expect(page).toHaveURL(/\/problems\/reverse-string$/);
    await expect(
      page.getByRole("heading", { name: "Reverse String", level: 1 }),
    ).toBeVisible();
    await expect(
      page.getByText("Read a single string from stdin"),
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Sample test cases" }),
    ).toBeVisible();
    await expect(page.getByText("Sample 1")).toBeVisible();

    await waitForHydration(page);
    await page.getByLabel("Language").selectOption("python");
    await setEditorCode(page, programs.python.accepted!);
    await page.getByRole("button", { name: "Submit" }).click();

    await expect(page).toHaveURL(/\/submissions\/[0-9a-f-]{36}$/);
    await expect(
      page.getByRole("heading", { name: "Reverse String", level: 1 }),
    ).toBeVisible();
    await expect(
      page.getByRole("heading", { name: "Test results" }),
    ).toBeVisible({ timeout: 200_000 });
    // The overall verdict plus one per test case.
    await expect(page.getByText("Accepted", { exact: true })).toHaveCount(3);
    const sample = page.getByRole("listitem").filter({ hasText: "Sample 1" });
    await expect(sample.getByText("Your output:")).toBeVisible();
    await expect(sample).toContainText("olleh");
    await expect(sample).toContainText(/\d+ ms/);
    await expect(sample).toContainText(/\d+ MB/);
  },
);
