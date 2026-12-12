// Hand-written to match the JSON from backend/internal/store and internal/api.
// Once the API is running you can generate exact types from its OpenAPI spec
// with `npm run gen:api` (writes src/api/schema.d.ts).

export type JobStatus = "queued" | "running" | "succeeded" | "failed";
export type JobKind = "crawl" | "epub";

export interface Source {
  name: string;
  language: string;
  base_urls: string[];
  supports_search: boolean;
}

export interface Novel {
  id: number;
  url: string;
  source: string;
  title: string;
  author: string | null;
  cover_url: string | null;
  synopsis: string | null;
  language: string;
  created_at: string;
  updated_at: string;
  chapter_count: number;
  fetched_count: number;
  has_epub: boolean;
}

export interface ChapterSummary {
  index: number;
  title: string;
  url: string;
  is_fetched: boolean;
}

export interface NovelDetail extends Novel {
  chapters: ChapterSummary[];
}

export interface Chapter {
  novel_id: number;
  novel_title: string;
  index: number;
  title: string;
  url: string;
  content_html: string;
  prev_index: number | null;
  next_index: number | null;
}

export interface Job {
  id: string;
  kind: JobKind;
  status: JobStatus;
  url: string | null;
  novel_id: number | null;
  options: Record<string, unknown>;
  progress: number;
  total: number;
  message: string | null;
  error: string | null;
  created_at: string;
  started_at: string | null;
  finished_at: string | null;
}

export const isFinished = (job: Job) => job.status === "succeeded" || job.status === "failed";
