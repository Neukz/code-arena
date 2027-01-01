import { test } from "@playwright/test";
import { expectError, getProblem } from "../support/api";

test("an invalid submission is rejected with a 400 error envelope", async ({
  request,
}) => {
  const problem = await getProblem(request, "reverse-string");
  const res = await request.post("/api/v1/submissions", {
    data: { problem_id: problem.id, language_id: "python", source_code: "" },
  });
  await expectError(res, 400, "bad_request");
});

test("an unknown submission returns a 404 error envelope", async ({
  request,
}) => {
  const res = await request.get(
    "/api/v1/submissions/00000000-0000-4000-8000-000000000000",
  );
  await expectError(res, 404, "not_found");
});
