import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { api } from "../api/client";
import { ProgressBar, StatusBadge } from "../features/jobs/JobProgress";

export default function JobsPage() {
  const { data: jobs, isLoading, error } = useQuery({
    queryKey: ["jobs"],
    queryFn: api.jobs,
    refetchInterval: 3000,
  });

  return (
    <div className="space-y-4">
      <h1 className="text-xl font-semibold">Jobs</h1>
      {isLoading && <p className="text-sm text-stone-500">Loading…</p>}
      {error && <p className="text-sm text-rose-600">{error.message}</p>}
      {jobs?.length === 0 && <p className="text-sm text-stone-500">No jobs yet.</p>}
      <ul className="space-y-2">
        {jobs?.map((job) => (
          <li
            key={job.id}
            className="space-y-2 rounded-lg border border-stone-200 p-3 text-sm dark:border-stone-800"
          >
            <div className="flex items-center justify-between gap-2">
              <span className="truncate">
                <span className="font-medium">{job.kind}</span>{" "}
                {job.novel_id ? (
                  <Link to={`/novels/${job.novel_id}`} className="underline">
                    novel #{job.novel_id}
                  </Link>
                ) : (
                  <span className="text-stone-500">{job.url}</span>
                )}
              </span>
              <StatusBadge status={job.status} />
            </div>
            <ProgressBar job={job} />
            <div className="flex justify-between text-xs text-stone-500">
              <span className="truncate">{job.error ?? job.message}</span>
              <span>{new Date(job.created_at).toLocaleString()}</span>
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
}
