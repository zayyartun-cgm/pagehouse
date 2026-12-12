import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router";
import { api } from "../api/client";
import AddNovelForm from "../features/library/AddNovelForm";

export default function LibraryPage() {
  const { data: novels, isLoading, error } = useQuery({ queryKey: ["novels"], queryFn: api.novels });

  return (
    <div className="space-y-6">
      <section className="space-y-2">
        <h1 className="text-xl font-semibold">Library</h1>
        <AddNovelForm />
      </section>

      {isLoading && <p className="text-sm text-stone-500">Loading…</p>}
      {error && <p className="text-sm text-rose-600">{error.message}</p>}
      {novels?.length === 0 && (
        <p className="text-sm text-stone-500">No novels yet. Paste a URL above to start crawling.</p>
      )}

      <ul className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4">
        {novels?.map((n) => (
          <li key={n.id}>
            <Link to={`/novels/${n.id}`} className="group block space-y-2">
              <div className="aspect-[2/3] overflow-hidden rounded-md bg-stone-200 dark:bg-stone-800">
                {n.cover_url && (
                  <img
                    src={n.cover_url}
                    alt=""
                    loading="lazy"
                    referrerPolicy="no-referrer"
                    className="h-full w-full object-cover transition group-hover:scale-105"
                  />
                )}
              </div>
              <div>
                <p className="line-clamp-2 text-sm font-medium">{n.title}</p>
                <p className="text-xs text-stone-500">
                  {n.fetched_count}/{n.chapter_count} chapters · {n.source}
                </p>
              </div>
            </Link>
          </li>
        ))}
      </ul>
    </div>
  );
}
