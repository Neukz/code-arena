import { notFound } from "next/navigation";
import { ApiError, getSubmission } from "@/lib/api";
import { SubmissionStatus } from "@/components/submission-status";
import type { SubmissionStatusResponse } from "@/types";

export const dynamic = "force-dynamic";

export default async function SubmissionPage({
  params,
}: {
  params: Promise<{ id: string }>;
}) {
  const { id } = await params;

  let submission: SubmissionStatusResponse;
  try {
    submission = await getSubmission(id);
  } catch (error) {
    if (error instanceof ApiError && error.status === 404) {
      notFound();
    }
    throw error;
  }

  return (
    <main className="mx-auto flex w-full max-w-7xl flex-1 flex-col px-6 py-8">
      <SubmissionStatus submissionId={id} initialData={submission} />
    </main>
  );
}
