# 0012. Problems do not cascade to submissions

- **Status:** Accepted
- **Date:** 2026-12-25
- **Introduced in:** #24

## Context

Rolling back the sample-problem migration failed once submissions existed, because `submissions.problem_id` references `problems` without `ON DELETE CASCADE`. Adding the cascade would fix the rollback, but it would apply to every future delete of a problem.

## Decision

Keep the foreign key without a cascade. A migration that removes problems deletes their submissions explicitly first; the submissions' results then cascade. Retiring a problem in the product should be a soft delete, not a `DELETE`.

## Alternatives considered

- **`ON DELETE CASCADE` on `submissions.problem_id`:** any delete of a problem, from a script or by mistake, would silently erase users' submission history.
- **Make the migration's `Down` refuse to run while submissions exist:** safest, but blocks the common case of rolling back a development database full of test submissions.

## Consequences

- Catalog rows cannot take user history with them; a problem delete fails loudly while it has submissions.
- Every migration that seeds problems must delete their submissions in its `Down`.
- The same rule already applies to test cases: a test case with results cannot be deleted.
