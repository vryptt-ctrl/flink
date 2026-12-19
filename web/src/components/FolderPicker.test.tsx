import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { FolderPicker } from "./FolderPicker";
import { listFiles, type FilesResponse } from "@/lib/api";

vi.mock("@/lib/api", () => ({ listFiles: vi.fn() }));

const listFilesMock = vi.mocked(listFiles);

function emptyListing(path: string): FilesResponse {
  return {
    path,
    breadcrumb: [],
    folders: [],
    files: [],
    query: "",
    truncated: false,
    nextToken: "",
  };
}

function renderPicker(onChange = vi.fn()) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <FolderPicker value="docs" onChange={onChange} />
    </QueryClientProvider>,
  );
  return onChange;
}

describe("FolderPicker", () => {
  beforeEach(() => {
    listFilesMock.mockReset();
  });

  it("enters a subfolder", async () => {
    listFilesMock.mockResolvedValue({
      ...emptyListing("docs"),
      folders: [{ name: "sub", key: "docs/sub/" }],
    });
    const onChange = renderPicker();

    fireEvent.click(await screen.findByText("sub"));
    expect(onChange).toHaveBeenCalledWith("docs/sub");
  });

  it("navigates up to the parent", async () => {
    listFilesMock.mockResolvedValue(emptyListing("docs"));
    const onChange = renderPicker();

    await screen.findByText("No subfolders.");
    fireEvent.click(screen.getByText("← Up"));
    expect(onChange).toHaveBeenCalledWith("");
  });
});
