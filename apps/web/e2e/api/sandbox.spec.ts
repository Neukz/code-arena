import { expect, test } from "@playwright/test";
import { getProblem, submitAndWait } from "../support/api";

// Each program tries a forbidden action, then prints the right answer,
// so it would be accepted if the action were allowed.
const attempts = {
  "open a network connection": `import socket
socket.create_connection(("1.1.1.1", 80), timeout=3)
print(input()[::-1])`,
  // /var/tmp is world-writable (1777) in every executor image, so only the read-only
  // root filesystem stops this write.
  "write outside /sandbox and /tmp": `open("/var/tmp/codearena-e2e", "w").write("x")
print(input()[::-1])`,
};

for (const [name, source] of Object.entries(attempts)) {
  test(`a submission cannot ${name}`, async ({ request }) => {
    const problem = await getProblem(request, "reverse-string");
    const result = await submitAndWait(request, {
      problem_id: problem.id,
      language_id: "python",
      source_code: source,
    });
    expect(result.status).toBe("completed");
    expect(result.overall_verdict).toBe("runtime_error");
  });
}
