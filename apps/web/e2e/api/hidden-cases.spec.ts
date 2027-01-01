import { expect, test } from "@playwright/test";
import { getProblem, submitAndWait } from "../support/api";
import { programs } from "../support/programs";

test("a hidden test case's input and output appear nowhere in the response", async ({
  request,
}) => {
  const problem = await getProblem(request, "reverse-string");
  // A wrong answer would show the expected output if the case were not hidden.
  const result = await submitAndWait(request, {
    problem_id: problem.id,
    language_id: "python",
    source_code: programs.python.wrong_answer!,
  });

  expect(result.results.find((r) => r.name === "Hidden 1")?.verdict).toBe(
    "wrong_answer",
  );
  // The hidden case's input is "world" and its expected output "dlrow".
  const body = JSON.stringify(result);
  expect(body).not.toContain("world");
  expect(body).not.toContain("dlrow");
});
