import { expect, test } from "@playwright/test";
import { getProblem, submit, waitForResult } from "../support/api";
import { programs } from "../support/programs";

test("a burst of submissions all complete with the right verdicts", async ({
  request,
}) => {
  const problem = await getProblem(request, "reverse-string");
  const sources = Array.from({ length: 10 }, (_, i) =>
    i % 2 === 0 ? programs.python.accepted! : programs.python.wrong_answer!,
  );

  const ids = await Promise.all(
    sources.map((source_code) =>
      submit(request, {
        problem_id: problem.id,
        language_id: "python",
        source_code,
      }),
    ),
  );
  expect(new Set(ids).size).toBe(ids.length);

  const results = await Promise.all(
    ids.map((id) => waitForResult(request, id)),
  );
  results.forEach((result, i) => {
    expect(result.status).toBe("completed");
    expect(result.overall_verdict).toBe(
      i % 2 === 0 ? "accepted" : "wrong_answer",
    );
    // One result per test case, no duplicates from redelivery.
    const caseIds = result.results.map((r) => r.test_case_id);
    expect(caseIds).toHaveLength(2);
    expect(new Set(caseIds).size).toBe(2);
  });
});
