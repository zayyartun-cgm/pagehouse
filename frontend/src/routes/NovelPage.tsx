import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Link, useNavigate, useParams } from "react-router";
import { api } from "../api/client";
import Button from "../components/Button";
import JobProgress from "../features/jobs/JobProgress";

export default function NovelPage() {
  const novelId = Number(useParams().novelId);
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [jobId, setJobId] = useState<string | null>(null);

  const { data: novel, isLoading, error } = useQuery({
    queryKey: ["novels", novelId],
    queryFn: () => api.novel(novelId),
  });

  const update = useMutation({
    mutationFn: () => api.updateNovel(novelId),
    onSuccess: (job) => setJobId(job.id),
  });
  const epub = useMutation({
    mutationFn: () => api.buildEpub(novelId),
    onSuccess: (job) => setJobId(job.id),
  });
  const remove = useMutation({
    mutationFn: () => api.deleteNovel(novelId),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["novels"] });
      navigate("/");
    },
  });

  if (isLoading) return <p className="text-sm text-stone-500">Loading…</p>;
  if (error || !novel) return <p className="text-sm text-rose-600">{error?.message ?? "Not found"}</p>;

  const firstFetched = novel.chapters.find((c) => c.is_fetched);

  return (
    <div className="space-y-6">
      <div className="flex flex-col gap-6 sm:flex-row">
        <div className="aspect-[2/3] w-40 shrink-0 overflow-hidden rounded-md bg-stone-200 dark:bg-stone-800">
          {novel.cover_url && (
            <img src={novel.cover_url} alt="" referrerPolicy="no-referrer" className="h-full w-full object-cover" />
          )}
        </div>
        <div className="min-w-0 space-y-3">
          <h1 className="text-2xl font-semibold">{novel.title}</h1>
          <p className="text-sm text-stone-500">
            {novel.author ?? "Unknown author"} ·{" "}
            <a href={novel.url} target="_blank" rel="noreferrer" className="underline">
              {novel.source}
            </a>{" "}
            · {novel.fetched_count}/{novel.chapter_count} chapters downloaded
          </p>
          {novel.synopsis && (
            <p className="line-clamp-6 whitespace-pre-line text-sm text-stone-700 dark:text-stone-300">
              {novel.synopsis}
            </p>
          )}
          <div className="flex flex-wrap gap-2">
            {firstFetched && (
              <Link to={`/novels/${novel.id}/chapters/${firstFetched.index}`}>
                <Button>Start reading</Button>
              </Link>
            )}
            <Button variant="secondary" onClick={() => update.mutate()} disabled={update.isPending}>
              Update chapters
            </Button>
            <Button
              variant="secondary"
              onClick={() => epub.mutate()}
              disabled={epub.isPending || novel.fetched_count === 0}
            >
              Build EPUB
            </Button>
            {novel.has_epub && (
              <a href={api.epubUrl(novel.id)}>
                <Button variant="secondary">Download EPUB</Button>
              </a>
            )}
            <Button
              variant="danger"
              onClick={() => confirm(`Delete "${novel.title}"?`) && remove.mutate()}
            >
              Delete
            </Button>
          </div>
          {jobId && <JobProgress jobId={jobId} />}
        </div>
      </div>

      <section>
        <h2 className="mb-2 font-semibold">Chapters</h2>
        <ol className="divide-y divide-stone-200 rounded-md border border-stone-200 dark:divide-stone-800 dark:border-stone-800">
          {novel.chapters.map((c) => (
            <li key={c.index} className="flex items-center gap-3 px-3 py-2 text-sm">
              <span className="w-10 text-right text-stone-400">{c.index}</span>
              {c.is_fetched ? (
                <Link to={`/novels/${novel.id}/chapters/${c.index}`} className="hover:underline">
                  {c.title}
                </Link>
              ) : (
                <span className="text-stone-400" title="Not downloaded yet">
                  {c.title}
                </span>
              )}
            </li>
          ))}
        </ol>
      </section>
    </div>
  );
}
