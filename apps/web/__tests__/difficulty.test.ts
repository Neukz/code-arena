import { expect, test } from "vitest";
import { difficultyClass } from "@/lib/difficulty";

test.each([
  ["easy", "green"],
  ["medium", "yellow"],
  ["hard", "red"],
  ["unknown", "zinc"],
])("difficultyClass(%s) uses %s", (difficulty, color) => {
  expect(difficultyClass(difficulty)).toContain(color);
});
