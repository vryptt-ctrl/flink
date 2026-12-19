import { describe, expect, it } from "vitest";
import { formatBytes, mediaHeavy } from "./utils";

describe("formatBytes", () => {
  it("formats small sizes as bytes", () => {
    expect(formatBytes(0)).toBe("0 B");
    expect(formatBytes(1023)).toBe("1023 B");
  });

  it("formats larger sizes with units", () => {
    expect(formatBytes(1024)).toBe("1.0 KB");
    expect(formatBytes(1536)).toBe("1.5 KB");
    expect(formatBytes(2048)).toBe("2.0 KB");
    expect(formatBytes(5 * 1024 * 1024)).toBe("5.0 MB");
  });

  it("handles invalid values", () => {
    expect(formatBytes(-1)).toBe("—");
    expect(formatBytes(Number.NaN)).toBe("—");
  });
});

describe("mediaHeavy", () => {
  it("is false for empty folders", () => {
    expect(mediaHeavy([])).toBe(false);
  });

  it("is true when at least half the files are media", () => {
    expect(mediaHeavy([{ kind: "image" }, { kind: "text" }])).toBe(true);
    expect(mediaHeavy([{ kind: "video" }])).toBe(true);
  });

  it("is false when most files are not media", () => {
    expect(mediaHeavy([{ kind: "text" }, { kind: "text" }, { kind: "image" }])).toBe(false);
  });
});
