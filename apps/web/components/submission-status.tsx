"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { getSubmission } from "@/lib/api";
import {
  isTerminalStatus,
  statusClass,
  statusLabel,
  verdictClass,
  verdictLabel,
} from "@/lib/verdict";
import type { SubmissionStatusResponse } from "@/types";

const POLL_INTERVAL_MS = 1500;

export function SubmissionStatus({
  submissionId,
  initialData,
}: {
  submissionId: string;
  initialData: SubmissionStatusResponse;
}) {
  const { data, isError, error } = useQuery({
    queryKey: ["submission", submissionId],
    queryFn: () => getSubmission(submissionId),
    initialData,
    refetchInterval: (query) =>
      isTerminalStatus(query.state.data?.status ?? "")
        ? false
        : POLL_INTERVAL_MS,
  });

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-3">
        <Link
          href={`/problems/${data.problem_slug}`}
          className="text-sm font-medium text-zinc-600 hover:text-zinc-900 dark:text-zinc-400 dark:hover:text-zinc-50"
        >
          &larr; Back to problem
        </Link>
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <h1 className="text-2xl font-bold tracking-tight text-zinc-900 dark:text-zinc-50">
          <Link
            href={`/problems/${data.problem_slug}`}
            className="hover:underline"
          >
            {data.problem_title}
          </Link>
        </h1>
        {!data.overall_verdict && (
          <span
            className={`rounded-full px-2 py-0.5 text-xs font-medium ${statusClass(data.status)}`}
          >
            {statusLabel(data.status)}
          </span>
        )}
        {data.overall_verdict && (
          <span
            className={`rounded-full px-2 py-0.5 text-xs font-medium ${verdictClass(data.overall_verdict)}`}
          >
            {verdictLabel(data.overall_verdict)}
          </span>
        )}
      </div>

      {isError && (
        <div className="rounded-lg border border-red-200 bg-red-50 p-3 text-sm text-red-800 dark:border-red-900 dark:bg-red-950/50 dark:text-red-200">
          Failed to refresh status:{" "}
          {error instanceof Error ? error.message : "Unknown error"}
        </div>
      )}

      {data.status === "failed" && data.error_message && (
        <div className="rounded-lg border border-red-200 bg-red-50 p-4 dark:border-red-900 dark:bg-red-950/50">
          <h2 className="text-sm font-semibold text-red-800 dark:text-red-200">
            Error
          </h2>
          <pre className="mt-2 overflow-x-auto text-xs text-red-700 dark:text-red-300">
            <code>{data.error_message}</code>
          </pre>
        </div>
      )}

      {data.results.length > 0 && (
        <div className="space-y-4">
          <h2 className="text-lg font-semibold text-zinc-900 dark:text-zinc-50">
            Test results
          </h2>
          <ul className="space-y-4">
            {data.results.map((result) => (
              <li
                key={result.test_case_id}
                className="rounded-lg border border-zinc-200 bg-zinc-50 p-4 dark:border-zinc-800 dark:bg-zinc-900"
              >
                <div className="flex flex-wrap items-center gap-3">
                  <p className="text-sm font-medium text-zinc-900 dark:text-zinc-50">
                    {result.name}
                  </p>
                  <span
                    className={`rounded-full px-2 py-0.5 text-xs font-medium ${verdictClass(result.verdict)}`}
                  >
                    {verdictLabel(result.verdict)}
                  </span>
                  {result.execution_time_ms !== undefined && (
                    <span className="text-xs text-zinc-500 dark:text-zinc-400">
                      {result.execution_time_ms} ms
                    </span>
                  )}
                  {result.memory_used_mb !== undefined && (
                    <span className="text-xs text-zinc-500 dark:text-zinc-400">
                      {result.memory_used_mb} MB
                    </span>
                  )}
                </div>
                {result.input !== undefined && (
                  <div className="mt-2 grid gap-3 lg:grid-cols-3">
                    <pre className="overflow-x-auto rounded bg-white p-3 text-xs dark:bg-black">
                      <code>
                        <strong>Input:</strong>
                        {"\n"}
                        {result.input}
                      </code>
                    </pre>
                    <pre className="overflow-x-auto rounded bg-white p-3 text-xs dark:bg-black">
                      <code>
                        <strong>Expected:</strong>
                        {"\n"}
                        {result.expected_output}
                      </code>
                    </pre>
                    <pre className="overflow-x-auto rounded bg-white p-3 text-xs dark:bg-black">
                      <code>
                        <strong>Your output:</strong>
                        {"\n"}
                        {result.stdout}
                      </code>
                    </pre>
                  </div>
                )}
                {result.stderr !== undefined && result.stderr !== "" && (
                  <pre className="mt-2 overflow-x-auto rounded bg-white p-3 text-xs dark:bg-black">
                    <code>
                      <strong>Stderr:</strong>
                      {"\n"}
                      {result.stderr}
                    </code>
                  </pre>
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
    </div>
  );
}
