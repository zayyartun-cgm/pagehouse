import { useQuery } from "@tanstack/react-query";
import { api } from "../api/client";

export default function SourcesPage() {
  const { data: sources, isLoading, error } = useQuery({ queryKey: ["sources"], queryFn: api.sources });

  return (
    <div className="space-y-4">
      <h1 className="text-xl font-semibold">Supported sources</h1>
      {isLoading && <p className="text-sm text-stone-500">Loading…</p>}
      {error && <p className="text-sm text-rose-600">{error.message}</p>}
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="text-stone-500">
            <tr>
              <th className="py-2 pr-4 font-medium">Name</th>
              <th className="py-2 pr-4 font-medium">Language</th>
              <th className="py-2 pr-4 font-medium">URL</th>
              <th className="py-2 font-medium">Search</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-stone-200 dark:divide-stone-800">
            {sources?.map((s) => (
              <tr key={s.name}>
                <td className="py-2 pr-4">{s.name}</td>
                <td className="py-2 pr-4">{s.language}</td>
                <td className="py-2 pr-4">
                  {s.base_urls.map((u) => (
                    <a key={u} href={u} target="_blank" rel="noreferrer" className="block underline">
                      {u}
                    </a>
                  ))}
                </td>
                <td className="py-2">{s.supports_search ? "Yes" : "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
