import { useMutation } from "@tanstack/react-query";
import { useState, type FormEvent } from "react";
import { api } from "../../api/client";
import Button from "../../components/Button";
import JobProgress from "../jobs/JobProgress";

export default function AddNovelForm() {
  const [url, setUrl] = useState("");
  const [limit, setLimit] = useState("");
  const crawl = useMutation({
    mutationFn: () => api.crawl(url.trim(), limit ? Number(limit) : undefined),
    onSuccess: () => setUrl(""),
  });

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (url.trim()) crawl.mutate();
  };

  return (
    <div className="space-y-3">
      <form onSubmit={submit} className="flex flex-col gap-2 sm:flex-row">
        <input
          type="url"
          required
          value={url}
          onChange={(e) => setUrl(e.target.value)}
          placeholder="Paste a novel URL, e.g. https://novelphoenix.net/corpse-retriever.html"
          className="flex-1 rounded-md border border-stone-300 bg-white px-3 py-1.5 text-sm dark:border-stone-700 dark:bg-stone-900"
        />
        <input
          type="number"
          min={1}
          value={limit}
          onChange={(e) => setLimit(e.target.value)}
          placeholder="Max chapters"
          title="Optional: only download this many chapters"
          className="w-full rounded-md border border-stone-300 bg-white px-3 py-1.5 text-sm sm:w-36 dark:border-stone-700 dark:bg-stone-900"
        />
        <Button type="submit" disabled={crawl.isPending}>
          {crawl.isPending ? "Starting…" : "Crawl"}
        </Button>
      </form>
      {crawl.error && <p className="text-sm text-rose-600">{crawl.error.message}</p>}
      {crawl.data && <JobProgress jobId={crawl.data.id} />}
    </div>
  );
}
