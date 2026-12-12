import type { Chapter, Job, Novel, NovelDetail, Source } from "./types";

const BASE = "/api/v1";

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

interface Problem {
  detail?: string;
  errors?: { message: string; location?: string }[];
}

async function request<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(`${BASE}${path}`, {
    ...init,
    headers: { "Content-Type": "application/json", ...init?.headers },
  });
  if (!res.ok) {
    // The API returns RFC 9457 problem JSON: { title, status, detail, errors? }
    let message = res.statusText;
    try {
      const body: Problem = await res.json();
      message = body.detail ?? message;
      if (body.errors?.length) message += `: ${body.errors.map((e) => e.message).join("; ")}`;
    } catch {
      /* not JSON */
    }
    throw new ApiError(res.status, message);
  }
  return res.status === 204 ? (undefined as T) : res.json();
}

export const api = {
  sources: () => request<Source[]>("/sources"),

  novels: () => request<Novel[]>("/novels"),
  novel: (id: number) => request<NovelDetail>(`/novels/${id}`),
  deleteNovel: (id: number) => request<void>(`/novels/${id}`, { method: "DELETE" }),
  chapter: (novelId: number, index: number) =>
    request<Chapter>(`/novels/${novelId}/chapters/${index}`),
  updateNovel: (id: number) => request<Job>(`/novels/${id}/update`, { method: "POST" }),
  buildEpub: (id: number) => request<Job>(`/novels/${id}/epub`, { method: "POST" }),
  epubUrl: (id: number) => `${BASE}/novels/${id}/epub`,

  jobs: () => request<Job[]>("/jobs"),
  job: (id: string) => request<Job>(`/jobs/${id}`),
  // max_chapters is omitted (not null) when unset: the API validates it as an integer >= 1.
  crawl: (url: string, maxChapters?: number) =>
    request<Job>("/jobs", {
      method: "POST",
      body: JSON.stringify(maxChapters ? { url, max_chapters: maxChapters } : { url }),
    }),
  jobEventsUrl: (id: string) => `${BASE}/jobs/${id}/events`,
};
