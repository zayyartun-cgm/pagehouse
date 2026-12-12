import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it } from "vitest";
import { installFakeEventSource, job, mockFetch, renderWithProviders } from "../../test/utils";
import AddNovelForm from "./AddNovelForm";

describe("AddNovelForm", () => {
  beforeEach(installFakeEventSource);

  it("starts a crawl with the URL and chapter limit, then shows progress", async () => {
    const fetch = mockFetch({ "POST /jobs": () => ({ status: 202, body: job({ status: "queued" }) }) });
    const user = userEvent.setup();
    renderWithProviders(<AddNovelForm />);

    const url = screen.getByPlaceholderText(/paste a novel url/i);
    await user.type(url, "https://novelphoenix.net/example.html");
    await user.type(screen.getByPlaceholderText("Max chapters"), "3");
    await user.click(screen.getByRole("button", { name: "Crawl" }));

    expect(JSON.parse(fetch.mock.calls[0][1]!.body as string)).toEqual({
      url: "https://novelphoenix.net/example.html",
      max_chapters: 3,
    });
    expect(await screen.findByText("Connecting…")).toBeInTheDocument();
    expect(url).toHaveValue("");
  });

  it("shows the API error", async () => {
    mockFetch({ "POST /jobs": () => ({ status: 422, body: { detail: "No source supports this URL" } }) });
    const user = userEvent.setup();
    renderWithProviders(<AddNovelForm />);

    await user.type(screen.getByPlaceholderText(/paste a novel url/i), "https://unknown.test/n");
    await user.click(screen.getByRole("button", { name: "Crawl" }));
    expect(await screen.findByText("No source supports this URL")).toBeInTheDocument();
  });

  it("does not submit an empty URL", async () => {
    const fetch = mockFetch({});
    const user = userEvent.setup();
    renderWithProviders(<AddNovelForm />);
    await user.click(screen.getByRole("button", { name: "Crawl" }));
    expect(fetch).not.toHaveBeenCalled();
  });
});
