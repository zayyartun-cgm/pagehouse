import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { api } from "../../api/client";
import { isFinished, type Job } from "../../api/types";

/** Live job state over Server-Sent Events. Refreshes novel queries when the job finishes. */
export function useJobEvents(jobId: string | null) {
  const [job, setJob] = useState<Job | null>(null);
  const queryClient = useQueryClient();

  useEffect(() => {
    setJob(null);
    if (!jobId) return;
    const source = new EventSource(api.jobEventsUrl(jobId));
    source.onmessage = (event) => {
      const next: Job = JSON.parse(event.data);
      setJob(next);
      if (isFinished(next)) {
        source.close();
        queryClient.invalidateQueries({ queryKey: ["novels"] });
        queryClient.invalidateQueries({ queryKey: ["jobs"] });
      }
    };
    source.addEventListener("error", () => source.close());
    return () => source.close();
  }, [jobId, queryClient]);

  return job;
}
