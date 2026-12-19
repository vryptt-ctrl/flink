import { describe, expect, it } from "vitest";
import { parentPath, sortFiles } from "./files";
import type { FileItem } from "./api";

const item = (name: string, size: number, modified: string): FileItem => ({
  name,
  key: name,
  size,
  modified,
  kind: "",
});

describe("sortFiles", () => {
  const files = [
    item("b.txt", 20, "2026-01-02T00:00:00Z"),
    item("a.txt", 30, "2026-01-03T00:00:00Z"),
    item("c.txt", 10, "2026-01-01T00:00:00Z"),
  ];

  it("sorts by name ascending", () => {
    expect(sortFiles(files, "name", "asc").map((f) => f.name)).toEqual(["a.txt", "b.txt", "c.txt"]);
  });

  it("sorts by size descending", () => {
    expect(sortFiles(files, "size", "desc").map((f) => f.name)).toEqual(["a.txt", "b.txt", "c.txt"]);
  });

  it("sorts by modified ascending", () => {
    expect(sortFiles(files, "modified", "asc").map((f) => f.name)).toEqual(["c.txt", "b.txt", "a.txt"]);
  });

  it("does not mutate the input", () => {
    const before = files.map((f) => f.name);
    sortFiles(files, "size", "asc");
    expect(files.map((f) => f.name)).toEqual(before);
  });
});

describe("parentPath", () => {
  it("returns the parent path", () => {
    expect(parentPath("a/b/c")).toBe("a/b");
    expect(parentPath("a")).toBe("");
    expect(parentPath("")).toBe("");
  });
});
