import type { FileItem } from "./api";

export type SortField = "name" | "size" | "modified";
export type SortDir = "asc" | "desc";

export function sortFiles(files: FileItem[], field: SortField, dir: SortDir): FileItem[] {
  const list = [...files];
  list.sort((a, b) => {
    let cmp = 0;
    if (field === "size") cmp = a.size - b.size;
    else if (field === "modified") cmp = a.modified.localeCompare(b.modified);
    else cmp = a.name.localeCompare(b.name);
    return dir === "asc" ? cmp : -cmp;
  });
  return list;
}

export function parentPath(path: string): string {
  const trimmed = path.replace(/\/+$/, "");
  const i = trimmed.lastIndexOf("/");
  return i >= 0 ? trimmed.slice(0, i) : "";
}
