import { act, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { FakeEventSource, installFakeEventSource, job, renderWithProviders } from "../../test/utils";
import JobProgress, { ProgressBar, StatusBadge } from "./JobProgress";

describe("StatusBadge and ProgressBar", () => {
  it("shows the status text", () => {
    render(<StatusBadge status="failed" />);
    expect(screen.getByText("failed")).toBeInTheDocument();
  });

  it.each([
    [1, 4, "25%"],
    [4, 4, "100%"],
    [0, 0, "0%"],
  ])("progress %i/%i -> %s", (progress, total, width) => {
    const { container } = render(<ProgressBar job={job({ progress, total })} />);
    expect(container.querySelector(".bg-sky-500")).toHaveStyle({ width });
  });
});

describe("JobProgress", () => {
  beforeEach(installFakeEventSource);

  it("connects to the job's event stream and shows updates", () => {
    renderWithProviders(<JobProgress jobId="abc" />);
    expect(screen.getByText("Connecting…")).toBeInTheDocument();

    const es = FakeEventSource.instances[0];
    expect(es.url).toBe("/api/v1/jobs/abc/events");

    act(() => es.emit(job({ message: "Downloading 4 chapters", progress: 2, total: 4 })));
    expect(screen.getByText("Downloading 4 chapters")).toBeInTheDocument();
    expect(screen.getByText("2/4")).toBeInTheDocument();
    expect(screen.getByText("running")).toBeInTheDocument();
    expect(es.closed).toBe(false);
  });

  it("closes the stream and refreshes data when the job finishes", () => {
    const { queryClient } = renderWithProviders(<JobProgress jobId="abc" />);
    const invalidate = vi.spyOn(queryClient, "invalidateQueries");
    const es = FakeEventSource.instances[0];

    act(() => es.emit(job({ status: "failed", error: "HTTP 403", message: null })));
    expect(screen.getByText("HTTP 403")).toBeInTheDocument();
    expect(screen.getByText("crawl job")).toBeInTheDocument();
    expect(es.closed).toBe(true);
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["novels"] });
    expect(invalidate).toHaveBeenCalledWith({ queryKey: ["jobs"] });
  });

  it("closes the stream on error and on unmount", () => {
    const { unmount } = renderWithProviders(<JobProgress jobId="abc" />);
    const es = FakeEventSource.instances[0];
    es.fail();
    expect(es.closed).toBe(true);

    renderWithProviders(<JobProgress jobId="def" />);
    const second = FakeEventSource.instances[1];
    unmount();
    expect(second.closed).toBe(false);
  });
});
