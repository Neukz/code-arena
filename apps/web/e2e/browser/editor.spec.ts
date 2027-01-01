import { expect, test } from "@playwright/test";
import {
  editorLanguage,
  editorText,
  setEditorCode,
  waitForHydration,
} from "../support/editor";

test.beforeEach(async ({ page }) => {
  await page.goto("/problems/reverse-string");
});

test("switching language switches the editor mode", async ({ page }) => {
  await waitForHydration(page);
  for (const language of ["go", "javascript", "python"]) {
    await page.getByLabel("Language").selectOption(language);
    await expect.poll(() => editorLanguage(page)).toBe(language);
  }
});

test("the draft and the language survive a reload", async ({ page }) => {
  await waitForHydration(page);
  await page.getByLabel("Language").selectOption("javascript");
  await setEditorCode(page, "console.log('draft kept');");
  await expect.poll(() => editorText(page)).toContain("draft kept");

  await page.reload();

  await expect(page.getByLabel("Language")).toHaveValue("javascript");
  await expect
    .poll(() => editorText(page), { timeout: 30_000 })
    .toContain("console.log('draft kept');");
});
