import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import App from "../App";
import { job, mockFetch, novel, renderWithProviders } from "../test/utils";
import JobsPage from "./JobsPage";
import LibraryPage from "./LibraryPage";
import SourcesPage from "./SourcesPage";

describe("LibraryPage", () => {
  it("lists novels with progress and links", async () => {
    mockFetch({
      "GET /novels": [novel(), novel({ id: 2, title: "Second", cover_url: "https://img.test/c.jpg", fetched_count: 0 })],
    });
    renderWithProviders(<LibraryPage />);

    const first = await screen.findByRole("link", { name: /Example Fiction/ });
    expect(first).toHaveAttribute("href", "/novels/1");
    expect(first).toHaveTextContent("2/3 chapters · NovelPhoenix");
    expect(screen.getByRole("link", { name: /Second/ }).querySelector("img")).toHaveAttribute("src", "https://img.test/c.jpg");
  });

  it("shows an empty state", async () => {
    mockFetch({ "GET /novels": [] });
    renderWithProviders(<LibraryPage />);
    expect(await screen.findByText(/No novels yet/)).toBeInTheDocument();
  });

  it("shows load errors", async () => {
    mockFetch({ "GET /novels": () => ({ status: 503, body: { detail: "database down" } }) });
    renderWithProviders(<LibraryPage />);
    expect(await screen.findByText("database down")).toBeInTheDocument();
  });
});

describe("JobsPage", () => {
  it("lists jobs with status, progress and novel link", async () => {
    mockFetch({
      "GET /jobs": [
        job({ id: "a", status: "failed", error: "HTTP 403", novel_id: null }),
        job({ id: "b", kind: "epub", status: "succeeded", novel_id: 4, message: "EPUB ready" }),
      ],
    });
    renderWithProviders(<JobsPage />);

    expect(await screen.findByText("HTTP 403")).toBeInTheDocument();
    expect(screen.getByText("failed")).toBeInTheDocument();
    expect(screen.getByText("EPUB ready")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "novel #4" })).toHaveAttribute("href", "/novels/4");
    expect(screen.getByText("https://novelphoenix.net/example-fiction.html")).toBeInTheDocument();
  });

  it("shows an empty state", async () => {
    mockFetch({ "GET /jobs": [] });
    renderWithProviders(<JobsPage />);
    expect(await screen.findByText("No jobs yet.")).toBeInTheDocument();
  });
});

describe("SourcesPage", () => {
  it("lists supported sources", async () => {
    mockFetch({
      "GET /sources": [
        { name: "NovelPhoenix", language: "en", base_urls: ["https://novelphoenix.net/"], supports_search: true },
        { name: "Other", language: "zh", base_urls: ["https://other.test/"], supports_search: false },
      ],
    });
    renderWithProviders(<SourcesPage />);

    expect(await screen.findByRole("cell", { name: "NovelPhoenix" })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "https://novelphoenix.net/" })).toHaveAttribute("href", "https://novelphoenix.net/");
    expect(screen.getByRole("cell", { name: "Yes" })).toBeInTheDocument();
    expect(screen.getByRole("cell", { name: "—" })).toBeInTheDocument();
  });
});

describe("App routing", () => {
  it.each([
    ["/", "Library"],
    ["/jobs", "Jobs"],
    ["/sources", "Supported sources"],
    ["/nope", "Page not found"],
  ])("%s renders %s inside the layout", async (route, heading) => {
    mockFetch({ "GET /novels": [], "GET /jobs": [], "GET /sources": [] });
    renderWithProviders(<App />, { route, path: "/*" });
    expect(await screen.findByRole("heading", { name: heading })).toBeInTheDocument();
    expect(screen.getByText("Pagehouse")).toBeInTheDocument();
  });
});
