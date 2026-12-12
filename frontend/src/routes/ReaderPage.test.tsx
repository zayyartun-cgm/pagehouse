import { screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { chapter, mockFetch, renderWithProviders } from "../test/utils";
import ReaderPage from "./ReaderPage";

const PATH = "/novels/:novelId/chapters/:index";

describe("ReaderPage", () => {
  it("renders sanitized chapter HTML", async () => {
    mockFetch({
      "GET /novels/1/chapters/2": chapter({
        content_html: `<p>Safe text</p><img src="x.png" onerror="alert(1)"><script>window.bad = 1</script>`,
      }),
    });
    const { container } = renderWithProviders(<ReaderPage />, { route: "/novels/1/chapters/2", path: PATH });

    expect(await screen.findByText("Safe text")).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Chapter 1" })).toBeInTheDocument();
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("img")).not.toHaveAttribute("onerror");
  });

  it("links to previous/next chapters and back to the novel", async () => {
    mockFetch({ "GET /novels/1/chapters/2": chapter() });
    renderWithProviders(<ReaderPage />, { route: "/novels/1/chapters/2", path: PATH });

    await screen.findByText("Hello");
    for (const link of screen.getAllByRole("link", { name: "← Previous" })) {
      expect(link).toHaveAttribute("href", "/novels/1/chapters/1");
    }
    for (const link of screen.getAllByRole("link", { name: "Next →" })) {
      expect(link).toHaveAttribute("href", "/novels/1/chapters/3");
    }
    expect(screen.getByRole("link", { name: "← Example Fiction" })).toHaveAttribute("href", "/novels/1");
  });

  it("hides navigation that does not exist", async () => {
    mockFetch({ "GET /novels/1/chapters/1": chapter({ index: 1, prev_index: null, next_index: null }) });
    renderWithProviders(<ReaderPage />, { route: "/novels/1/chapters/1", path: PATH });
    await screen.findByText("Hello");
    expect(screen.queryByRole("link", { name: "← Previous" })).toBeNull();
    expect(screen.queryByRole("link", { name: "Next →" })).toBeNull();
  });

  it("navigates with the arrow keys", async () => {
    const fetch = mockFetch({
      "GET /novels/1/chapters/2": chapter(),
      "GET /novels/1/chapters/3": chapter({ index: 3, title: "Chapter 2", content_html: "<p>Third</p>", prev_index: 2, next_index: null }),
      "GET /novels/1/chapters/1": chapter({ index: 1, title: "Prologue", content_html: "<p>First</p>", prev_index: null }),
    });
    const user = userEvent.setup();
    renderWithProviders(<ReaderPage />, { route: "/novels/1/chapters/2", path: PATH });
    await screen.findByText("Hello");

    await user.keyboard("{ArrowRight}");
    expect(await screen.findByText("Third")).toBeInTheDocument();
    expect(screen.getByTestId("location")).toHaveTextContent("/novels/1/chapters/3");

    await user.keyboard("{ArrowLeft}");
    await waitFor(() => expect(screen.getByTestId("location")).toHaveTextContent("/novels/1/chapters/2"));
    expect(fetch).toHaveBeenCalledWith("/api/v1/novels/1/chapters/3", expect.anything());
  });

  it("changes and remembers the font size", async () => {
    mockFetch({ "GET /novels/1/chapters/2": chapter() });
    const user = userEvent.setup();
    const { container } = renderWithProviders(<ReaderPage />, { route: "/novels/1/chapters/2", path: PATH });
    await screen.findByText("Hello");

    const body = () => container.querySelector(".chapter-body")!;
    expect(body()).toHaveStyle({ fontSize: "18px" });
    await user.click(screen.getByRole("button", { name: "A+" }));
    expect(body()).toHaveStyle({ fontSize: "20px" });
    expect(localStorage.getItem("reader.fontSize")).toBe("20");
    for (let i = 0; i < 10; i++) await user.click(screen.getByRole("button", { name: "A−" }));
    expect(body()).toHaveStyle({ fontSize: "14px" });
  });

  it("shows an error for chapters that are not downloaded", async () => {
    mockFetch({ "GET /novels/1/chapters/9": () => ({ status: 404, body: { detail: "Chapter not downloaded yet" } }) });
    renderWithProviders(<ReaderPage />, { route: "/novels/1/chapters/9", path: PATH });
    expect(await screen.findByText("Chapter not downloaded yet")).toBeInTheDocument();
  });
});
