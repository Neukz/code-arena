import { expect, test } from "@playwright/test";

for (const path of [
  "/problems/no-such-problem",
  "/submissions/00000000-0000-4000-8000-000000000000",
]) {
  test(`${path} shows the not-found page`, async ({ page }) => {
    const res = await page.goto(path);
    expect(res?.status()).toBe(404);
    await expect(page.getByText("This page could not be found.")).toBeVisible();
  });
}

test("a submission the API rejects shows its error on the form", async ({
  page,
}) => {
  await page.goto("/problems/reverse-string");
  await expect(page.locator(".monaco-editor").first()).toBeVisible({
    timeout: 30_000,
  });
  // An empty editor: the API rejects the submission.
  await page.getByRole("button", { name: "Submit" }).click();

  await expect(page.getByText("source_code is required")).toBeVisible();
  await expect(page).toHaveURL(/\/problems\/reverse-string$/);
  await expect(page.getByRole("button", { name: "Submit" })).toBeEnabled();
});
