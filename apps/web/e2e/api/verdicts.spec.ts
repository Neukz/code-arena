import { expect, test } from "@playwright/test";
import { getProblem, submitAndWait } from "../support/api";
import { languages, programs, type Outcome } from "../support/programs";

const smoke: Outcome[] = ["accepted", "wrong_answer"];

for (const language of languages) {
  test.describe(language, () => {
    for (const [outcome, source] of Object.entries(programs[language])) {
      const tag = smoke.includes(outcome as Outcome) ? ["@smoke"] : [];
      test(`reaches ${outcome}`, { tag }, async ({ request }) => {
        const problem = await getProblem(request, "reverse-string");
        const result = await submitAndWait(request, {
          problem_id: problem.id,
          language_id: language,
          source_code: source!,
        });

        expect(result.status, result.error_message).toBe("completed");
        expect(result.overall_verdict).toBe(outcome);
        expect(result.language_id).toBe(language);
        expect(result.completed_at).toBeTruthy();
        // reverse-string has one sample and one hidden case.
        expect(result.results).toHaveLength(2);
        expect(result.results[0].verdict).toBe(outcome);

        const first = result.results[0];
        if (outcome === "accepted" || outcome === "wrong_answer") {
          expect(first.execution_time_ms).toBeGreaterThanOrEqual(0);
          expect(first.memory_used_mb).toBeGreaterThan(0);
          expect(first.stdout?.trim()).toBe(
            outcome === "accepted" ? "olleh" : "hello",
          );
        }
        if (outcome === "memory_limit_exceeded") {
          expect(first.memory_used_mb).toBeGreaterThan(0);
        }
        if (outcome === "compile_error") {
          expect(first.stderr).toContain("undefinedFunction");
        }
      });
    }
  });
}
