import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { Uploader } from "./Uploader";

class FakeXHR {
  static instances: FakeXHR[] = [];

  uploadHandlers: Record<string, (event: unknown) => void> = {};
  handlers: Record<string, (event: unknown) => void> = {};
  status = 200;
  responseText = "";

  upload = {
    addEventListener: (type: string, callback: (event: unknown) => void) => {
      this.uploadHandlers[type] = callback;
    },
  };

  constructor() {
    FakeXHR.instances.push(this);
  }

  open() {}
  setRequestHeader() {}

  addEventListener(type: string, callback: (event: unknown) => void) {
    this.handlers[type] = callback;
  }

  send() {}

  abort() {
    this.handlers.abort?.({});
  }
}

function selectFile(container: HTMLElement, file: File) {
  const input = container.querySelector('input[type="file"]') as HTMLInputElement;
  fireEvent.change(input, { target: { files: [file] } });
}

describe("Uploader", () => {
  beforeEach(() => {
    FakeXHR.instances = [];
    vi.stubGlobal("XMLHttpRequest", FakeXHR);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("uploads a selected file and reports progress", async () => {
    const onUploaded = vi.fn();
    const { container } = render(<Uploader path="docs/" existing={[]} onUploaded={onUploaded} />);

    selectFile(container, new File(["hello world"], "notes.txt"));

    await waitFor(() => expect(FakeXHR.instances).toHaveLength(1));
    const xhr = FakeXHR.instances[0];

    await act(async () => {
      xhr.uploadHandlers.progress({ lengthComputable: true, loaded: 5, total: 10 });
    });
    expect(await screen.findByText(/50%/)).toBeInTheDocument();

    await act(async () => {
      xhr.handlers.load({});
    });

    await waitFor(() => expect(onUploaded).toHaveBeenCalled());
    expect(screen.getByText("Done", { exact: false })).toBeInTheDocument();
  });

  it("asks before overwriting an existing file", async () => {
    const onUploaded = vi.fn();
    const { container } = render(
      <Uploader path="" existing={["dup.txt"]} onUploaded={onUploaded} />,
    );

    selectFile(container, new File(["x"], "dup.txt"));

    expect(await screen.findByText("Overwrite existing files?")).toBeInTheDocument();
    expect(FakeXHR.instances).toHaveLength(0);

    fireEvent.click(screen.getByRole("button", { name: "Overwrite" }));

    await waitFor(() => expect(FakeXHR.instances).toHaveLength(1));
  });
});
