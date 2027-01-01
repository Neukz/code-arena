import { expect, test } from "@playwright/test";
import { getProblem, submit, waitForResult } from "../support/api";
import { programs } from "../support/programs";

const order = ["pending", "running", "completed"];

test("a submission moves forward from pending to completed", async ({
  request,
}) => {
  const problem = await getProblem(request, "reverse-string");
  const id = await submit(request, {
    problem_id: problem.id,
    language_id: "python",
    source_code: programs.python.accepted!,
  });

  const seen: string[] = [];
  const result = await waitForResult(request, id, (status) =>
    seen.push(status),
  );

  expect(result.status).toBe("completed");
  expect(result.id).toBe(id);
  // The first states can pass between polls; whatever was seen must never go backwards.
  const ranks = seen.map((s) => order.indexOf(s));
  expect(ranks, `statuses seen: ${seen.join(", ")}`).not.toContain(-1);
  expect(ranks).toEqual([...ranks].sort((a, b) => a - b));
  expect(new Date(result.completed_at!).getTime()).toBeGreaterThanOrEqual(
    new Date(result.created_at).getTime(),
  );
});
