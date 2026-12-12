import { describe, expect, it, vi } from "vitest";
import { job, mockFetch } from "../test/utils";
import { api, ApiError } from "./client";
import { isFinished } from "./types";

describe("api client", () => {
  it("returns parsed JSON on success", async () => {
    mockFetch({ "GET /novels": [{ id: 1 }] });
    await expect(api.novels()).resolves.toEqual([{ id: 1 }]);
  });

  it("returns undefined for 204 responses", async () => {
    const fn = mockFetch({ "DELETE /novels/5": () => ({ status: 204 }) });
    await expect(api.deleteNovel(5)).resolves.toBeUndefined();
    expect(fn).toHaveBeenCalledWith("/api/v1/novels/5", expect.objectContaining({ method: "DELETE" }));
  });

  it("throws ApiError with the problem detail", async () => {
    mockFetch({ "GET /novels/9": () => ({ status: 404, body: { title: "Not Found", status: 404, detail: "Novel not found" } }) });
    const err = await api.novel(9).catch((e) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err.status).toBe(404);
    expect(err.message).toBe("Novel not found");
  });

  it("appends validation error messages", async () => {
    mockFetch({
      "POST /jobs": () => ({
        status: 422,
        body: { detail: "validation failed", errors: [{ message: "expected number >= 1" }, { message: "bad url" }] },
      }),
    });
    await expect(api.crawl("x")).rejects.toThrow("validation failed: expected number >= 1; bad url");
  });

  it("falls back to statusText when the error body is not JSON", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => new Response("oops", { status: 502, statusText: "Bad Gateway" })));
    await expect(api.jobs()).rejects.toThrow("Bad Gateway");
  });

  it("omits max_chapters from the crawl body when not set", async () => {
    const fn = mockFetch({ "POST /jobs": () => ({ status: 202, body: job() }) });
    await api.crawl("https://a.test/n");
    await api.crawl("https://a.test/n", 5);
    expect(JSON.parse(fn.mock.calls[0][1]!.body as string)).toEqual({ url: "https://a.test/n" });
    expect(JSON.parse(fn.mock.calls[1][1]!.body as string)).toEqual({ url: "https://a.test/n", max_chapters: 5 });
  });

  it("sends JSON headers and builds URLs", async () => {
    const fn = mockFetch({ "POST /novels/3/epub": () => ({ status: 202, body: job() }) });
    await api.buildEpub(3);
    expect(fn.mock.calls[0][1]!.headers).toMatchObject({ "Content-Type": "application/json" });
    expect(api.epubUrl(3)).toBe("/api/v1/novels/3/epub");
    expect(api.jobEventsUrl("abc")).toBe("/api/v1/jobs/abc/events");
  });
});

describe("isFinished", () => {
  it.each([
    ["queued", false],
    ["running", false],
    ["succeeded", true],
    ["failed", true],
  ] as const)("%s -> %s", (status, expected) => {
    expect(isFinished(job({ status }))).toBe(expected);
  });
});
