import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import type { ReactElement } from "react";
import { MemoryRouter, Route, Routes, useLocation } from "react-router";
import { vi } from "vitest";
import type { Chapter, Job, Novel, NovelDetail } from "../api/types";

/** Shows the current path so tests can assert on navigation. */
export function LocationDisplay() {
  return <div data-testid="location">{useLocation().pathname}</div>;
}

/** Renders `ui` at `route`, matched by `path`, with a fresh QueryClient. */
export function renderWithProviders(
  ui: ReactElement,
  { route = "/", path = "/" }: { route?: string; path?: string } = {},
) {
  const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const result = render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[route]}>
        <Routes>
          <Route path={path} element={ui} />
          <Route path="*" element={<div>other page</div>} />
        </Routes>
        <LocationDisplay />
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return { ...result, queryClient };
}

type Handler = (init?: RequestInit) => { status?: number; body?: unknown };

/**
 * Replaces fetch with a router keyed by "METHOD /path" (path without /api/v1).
 * Unknown requests fail the test with a 500.
 */
export function mockFetch(routes: Record<string, Handler | unknown>) {
  const fn = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const url = new URL(String(input), "http://localhost");
    const key = `${init?.method ?? "GET"} ${url.pathname.replace(/^\/api\/v1/, "")}${url.search}`;
    const route = routes[key];
    if (route === undefined) {
      return new Response(JSON.stringify({ detail: `unmocked ${key}` }), { status: 500 });
    }
    const { status = 200, body } =
      typeof route === "function" ? (route as Handler)(init) : { status: 200, body: route };
    if (status === 204) return new Response(null, { status });
    return new Response(JSON.stringify(body), {
      status,
      headers: { "Content-Type": "application/json" },
    });
  });
  vi.stubGlobal("fetch", fn);
  return fn;
}

/** Minimal EventSource stand-in; tests push messages with `emit`. */
export class FakeEventSource {
  static instances: FakeEventSource[] = [];
  onmessage: ((e: MessageEvent) => void) | null = null;
  closed = false;
  private listeners: Record<string, (() => void)[]> = {};

  constructor(public url: string) {
    FakeEventSource.instances.push(this);
  }
  addEventListener(type: string, cb: () => void) {
    (this.listeners[type] ??= []).push(cb);
  }
  close() {
    this.closed = true;
  }
  emit(data: unknown) {
    this.onmessage?.(new MessageEvent("message", { data: JSON.stringify(data) }));
  }
  fail() {
    this.listeners.error?.forEach((cb) => cb());
  }
}

export function installFakeEventSource() {
  FakeEventSource.instances = [];
  vi.stubGlobal("EventSource", FakeEventSource);
}

// ---- fixtures ------------------------------------------------------------

export const novel = (over: Partial<Novel> = {}): Novel => ({
  id: 1,
  url: "https://novelphoenix.net/example-fiction.html",
  source: "NovelPhoenix",
  title: "Example Fiction",
  author: "Jane Writer",
  cover_url: null,
  synopsis: "A synopsis.",
  language: "en",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
  chapter_count: 3,
  fetched_count: 2,
  has_epub: false,
  ...over,
});

export const novelDetail = (over: Partial<NovelDetail> = {}): NovelDetail => ({
  ...novel(),
  chapters: [
    { index: 1, title: "Prologue", url: "https://x.test/1", is_fetched: true },
    { index: 2, title: "Chapter 1", url: "https://x.test/2", is_fetched: true },
    { index: 3, title: "Chapter 2", url: "https://x.test/3", is_fetched: false },
  ],
  ...over,
});

export const chapter = (over: Partial<Chapter> = {}): Chapter => ({
  novel_id: 1,
  novel_title: "Example Fiction",
  index: 2,
  title: "Chapter 1",
  url: "https://x.test/2",
  content_html: "<p>Hello</p>",
  prev_index: 1,
  next_index: 3,
  ...over,
});

export const job = (over: Partial<Job> = {}): Job => ({
  id: "11111111-1111-1111-1111-111111111111",
  kind: "crawl",
  status: "running",
  url: "https://novelphoenix.net/example-fiction.html",
  novel_id: null,
  options: {},
  progress: 1,
  total: 4,
  message: "Downloading 4 chapters",
  error: null,
  created_at: "2026-01-01T00:00:00Z",
  started_at: null,
  finished_at: null,
  ...over,
});
