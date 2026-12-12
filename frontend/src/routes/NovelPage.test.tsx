import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
  FakeEventSource,
  installFakeEventSource,
  job,
  mockFetch,
  novelDetail,
  renderWithProviders,
} from "../test/utils";
import NovelPage from "./NovelPage";

const PATH = "/novels/:novelId";

describe("NovelPage", () => {
  beforeEach(installFakeEventSource);

  it("shows novel info and the chapter list", async () => {
    mockFetch({ "GET /novels/1": novelDetail() });
    renderWithProviders(<NovelPage />, { route: "/novels/1", path: PATH });

    expect(await screen.findByRole("heading", { name: "Example Fiction" })).toBeInTheDocument();
    expect(screen.getByText(/2\/3 chapters downloaded/)).toBeInTheDocument();
    expect(screen.getByText("A synopsis.")).toBeInTheDocument();

    const list = screen.getByRole("list");
    expect(within(list).getByRole("link", { name: "Prologue" })).toHaveAttribute("href", "/novels/1/chapters/1");
    expect(within(list).queryByRole("link", { name: "Chapter 2" })).toBeNull(); // not downloaded
    expect(within(list).getByTitle("Not downloaded yet")).toHaveTextContent("Chapter 2");

    expect(screen.getByRole("link", { name: "Start reading" })).toHaveAttribute("href", "/novels/1/chapters/1");
    expect(screen.queryByRole("link", { name: "Download EPUB" })).toBeNull();
  });

  it("offers the EPUB download when it exists", async () => {
    mockFetch({ "GET /novels/1": novelDetail({ has_epub: true }) });
    renderWithProviders(<NovelPage />, { route: "/novels/1", path: PATH });
    expect(await screen.findByRole("link", { name: "Download EPUB" })).toHaveAttribute("href", "/api/v1/novels/1/epub");
  });

  it("disables Build EPUB when nothing is downloaded", async () => {
    mockFetch({
      "GET /novels/1": novelDetail({
        fetched_count: 0,
        chapters: [{ index: 1, title: "Prologue", url: "u", is_fetched: false }],
      }),
    });
    renderWithProviders(<NovelPage />, { route: "/novels/1", path: PATH });
    expect(await screen.findByRole("button", { name: "Build EPUB" })).toBeDisabled();
    expect(screen.queryByRole("link", { name: "Start reading" })).toBeNull();
  });

  it.each([
    ["Update chapters", "POST /novels/1/update"],
    ["Build EPUB", "POST /novels/1/epub"],
  ])("%s starts a job and follows its progress", async (button, route) => {
    mockFetch({ "GET /novels/1": novelDetail(), [route]: () => ({ status: 202, body: job({ id: "job-1" }) }) });
    const user = userEvent.setup();
    renderWithProviders(<NovelPage />, { route: "/novels/1", path: PATH });

    await user.click(await screen.findByRole("button", { name: button }));
    expect(await screen.findByText("Connecting…")).toBeInTheDocument();
    expect(FakeEventSource.instances[0].url).toBe("/api/v1/jobs/job-1/events");
  });

  it("deletes after confirmation and returns to the library", async () => {
    const fetch = mockFetch({ "GET /novels/1": novelDetail(), "DELETE /novels/1": () => ({ status: 204 }) });
    const confirm = vi.spyOn(window, "confirm");
    const user = userEvent.setup();
    renderWithProviders(<NovelPage />, { route: "/novels/1", path: PATH });
    const del = await screen.findByRole("button", { name: "Delete" });

    confirm.mockReturnValueOnce(false);
    await user.click(del);
    expect(fetch).not.toHaveBeenCalledWith("/api/v1/novels/1", expect.objectContaining({ method: "DELETE" }));

    confirm.mockReturnValueOnce(true);
    await user.click(del);
    expect(await screen.findByTestId("location")).toHaveTextContent(/^\/$/);
  });

  it("shows an error for a missing novel", async () => {
    mockFetch({ "GET /novels/7": () => ({ status: 404, body: { detail: "Novel not found" } }) });
    renderWithProviders(<NovelPage />, { route: "/novels/7", path: PATH });
    expect(await screen.findByText("Novel not found")).toBeInTheDocument();
  });
});
