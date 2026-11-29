export const statuses = ["pending", "running", "completed", "failed"] as const;
export type SubmissionStatus = (typeof statuses)[number];

export function isTerminalStatus(status: string): boolean {
  return status === "completed" || status === "failed";
}

export function statusLabel(status: string): string {
  switch (status) {
    case "pending":
      return "Queued";
    case "running":
      return "Running";
    case "completed":
      return "Completed";
    case "failed":
      return "Failed";
    default:
      return status;
  }
}

export function statusClass(status: string): string {
  switch (status) {
    case "pending":
      return "text-zinc-700 bg-zinc-100 dark:bg-zinc-800 dark:text-zinc-300";
    case "running":
      return "text-blue-700 bg-blue-50 dark:bg-blue-950 dark:text-blue-300";
    case "completed":
      return "text-green-700 bg-green-50 dark:bg-green-950 dark:text-green-300";
    case "failed":
      return "text-red-700 bg-red-50 dark:bg-red-950 dark:text-red-300";
    default:
      return "text-zinc-700 bg-zinc-100 dark:bg-zinc-800 dark:text-zinc-300";
  }
}

export function verdictLabel(verdict: string): string {
  switch (verdict) {
    case "accepted":
      return "Accepted";
    case "wrong_answer":
      return "Wrong answer";
    case "runtime_error":
      return "Runtime error";
    case "time_limit_exceeded":
      return "Time limit exceeded";
    case "memory_limit_exceeded":
      return "Memory limit exceeded";
    case "compile_error":
      return "Compile error";
    case "internal_error":
      return "Internal error";
    default:
      return verdict;
  }
}

export function verdictClass(verdict: string): string {
  switch (verdict) {
    case "accepted":
      return "text-green-700 bg-green-50 dark:bg-green-950 dark:text-green-300";
    case "wrong_answer":
      return "text-orange-700 bg-orange-50 dark:bg-orange-950 dark:text-orange-300";
    default:
      return "text-red-700 bg-red-50 dark:bg-red-950 dark:text-red-300";
  }
}
