import type { Job } from "../../api/types";
import { useJobEvents } from "./useJobEvents";

const STATUS_STYLES: Record<Job["status"], string> = {
  queued: "bg-stone-200 text-stone-700 dark:bg-stone-800 dark:text-stone-300",
  running: "bg-sky-100 text-sky-800 dark:bg-sky-950 dark:text-sky-300",
  succeeded: "bg-emerald-100 text-emerald-800 dark:bg-emerald-950 dark:text-emerald-300",
  failed: "bg-rose-100 text-rose-800 dark:bg-rose-950 dark:text-rose-300",
};

export function StatusBadge({ status }: { status: Job["status"] }) {
  return (
    <span className={`rounded-full px-2 py-0.5 text-xs font-medium ${STATUS_STYLES[status]}`}>
      {status}
    </span>
  );
}

export function ProgressBar({ job }: { job: Job }) {
  const pct = job.total ? Math.round((job.progress / job.total) * 100) : 0;
  return (
    <div className="h-1.5 w-full overflow-hidden rounded-full bg-stone-200 dark:bg-stone-800">
      <div className="h-full bg-sky-500 transition-all" style={{ width: `${pct}%` }} />
    </div>
  );
}

/** Live progress card for a job that was just started. */
export default function JobProgress({ jobId }: { jobId: string }) {
  const job = useJobEvents(jobId);
  if (!job) return <p className="text-sm text-stone-500">Connecting…</p>;

  return (
    <div className="space-y-2 rounded-lg border border-stone-200 p-3 dark:border-stone-800">
      <div className="flex items-center justify-between gap-2 text-sm">
        <span className="truncate">{job.message ?? `${job.kind} job`}</span>
        <StatusBadge status={job.status} />
      </div>
      <ProgressBar job={job} />
      <div className="text-xs text-stone-500">
        {job.progress}/{job.total}
      </div>
      {job.error && <p className="text-sm text-rose-600">{job.error}</p>}
    </div>
  );
}
