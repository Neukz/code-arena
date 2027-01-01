import { expect, type Page } from "@playwright/test";

// The form is server-rendered, so its controls exist before React handles their
// events; Monaco renders only after hydration, so its presence means the form is live.
export async function waitForHydration(page: Page): Promise<void> {
  await expect(page.locator(".monaco-editor").first()).toBeVisible({
    timeout: 30_000,
  });
}

// Monaco loads asynchronously; this waits for it, then replaces its content.
// insertText behaves like a paste, so auto-closing brackets and auto-indent do not change the code.
export async function setEditorCode(page: Page, code: string): Promise<void> {
  await waitForHydration(page);
  await page.locator(".monaco-editor .view-lines").first().click();
  await page.keyboard.press("ControlOrMeta+A");
  await page.keyboard.press("Delete");
  await page.keyboard.insertText(code);
}

// The editor's visible text, with Monaco's non-breaking spaces normalized.
export async function editorText(page: Page): Promise<string> {
  const text = await page
    .locator(".monaco-editor .view-lines")
    .first()
    .innerText();
  return text.replace(/\u00a0/g, " ");
}

declare global {
  interface Window {
    monaco?: { editor: { getModels(): { getLanguageId(): string }[] } };
  }
}

// The language of the editor's model; @monaco-editor/react exposes Monaco as window.monaco.
export async function editorLanguage(page: Page): Promise<string | undefined> {
  return page.evaluate(() =>
    window.monaco?.editor.getModels()[0]?.getLanguageId(),
  );
}
