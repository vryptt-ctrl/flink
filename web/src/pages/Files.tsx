import { useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useParams, useSearchParams, useLocation } from "react-router-dom";
import { useQueryClient, useInfiniteQuery } from "@tanstack/react-query";
import {
  ArrowDown,
  ArrowUp,
  ArrowUpDown,
  ChevronRight,
  Copy,
  Download,
  Eye,
  Grid3X3,
  List,
  MoreVertical,
  Move,
  Pencil,
  Plus,
  Search,
  Share2,
  Trash2,
} from "lucide-react";
import { toast } from "sonner";
import {
  copyItems,
  createFolder,
  createShare,
  deleteItems,
  downloadHref,
  downloadZip,
  listFiles,
  moveItems,
  renameItem,
  type FileItem,
  type FolderItem,
} from "@/lib/api";
import { copyText, cn, formatBytes, formatDate, mediaHeavy } from "@/lib/utils";
import { parentPath, sortFiles } from "@/lib/files";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Checkbox } from "@/components/ui/checkbox";
import { Label } from "@/components/ui/label";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { Skeleton } from "@/components/ui/skeleton";
import { FileKindIcon, FolderIcon } from "@/components/FileIcon";
import { FolderPicker } from "@/components/FolderPicker";
import { Uploader } from "@/components/Uploader";

type RenameTarget = { key: string; name: string };

export default function Files() {
  const params = useParams();
  const path = (params["*"] ?? "").replace(/^\/+|\/+$/g, "");
  const [searchParams, setSearchParams] = useSearchParams();
  const query = searchParams.get("q") ?? "";
  const navigate = useNavigate();
  const queryClient = useQueryClient();

  const [search, setSearch] = useState(query);
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [newFolderOpen, setNewFolderOpen] = useState(false);
  const [renameTarget, setRenameTarget] = useState<RenameTarget | null>(null);
  const [transferMode, setTransferMode] = useState<"copy" | "move" | null>(null);
  const [deleteOpen, setDeleteOpen] = useState(false);
  const [shareTarget, setShareTarget] = useState<FileItem | null>(null);
  const [viewOverride, setViewOverride] = useState<"table" | "grid" | null>(null);
  const [dropTarget, setDropTarget] = useState<string | null>(null);
  const dragKeys = useRef<string[]>([]);
  const lastClicked = useRef<string | null>(null);
  const shiftPressed = useRef(false);
  const location = useLocation();

  const filesQuery = useInfiniteQuery({
    queryKey: ["files", path, query],
    queryFn: ({ pageParam }) => listFiles(path, query, pageParam),
    initialPageParam: "",
    getNextPageParam: (last) => last.nextToken || undefined,
  });

  const data = useMemo(() => {
    const pages = filesQuery.data?.pages ?? [];
    const folders = new Map<string, FolderItem>();
    const files = new Map<string, FileItem>();
    for (const page of pages) {
      for (const folder of page.folders) if (!folders.has(folder.key)) folders.set(folder.key, folder);
      for (const file of page.files) if (!files.has(file.key)) files.set(file.key, file);
    }
    return {
      breadcrumb: pages[0]?.breadcrumb ?? [{ name: "Root", path: "" }],
      folders: [...folders.values()],
      files: [...files.values()],
      truncated: pages.some((page) => page.truncated),
    };
  }, [filesQuery.data]);

  const sortBy = (searchParams.get("sort") ?? "name") as "name" | "size" | "modified";
  const sortDir: "asc" | "desc" = searchParams.get("dir") === "desc" ? "desc" : "asc";

  const sortedFiles = useMemo(
    () => sortFiles(data.files, sortBy, sortDir),
    [data.files, sortBy, sortDir],
  );

  useEffect(() => setSearch(query), [query]);
  useEffect(() => setSelected(new Set()), [path, query]);
  useEffect(() => {
    const stored = localStorage.getItem(`flink:view:${path}`);
    setViewOverride(stored === "grid" || stored === "table" ? stored : null);
  }, [path]);

  useEffect(() => {
    const down = (e: KeyboardEvent) => {
      if (e.key === "Shift") shiftPressed.current = true;
    };
    const up = (e: KeyboardEvent) => {
      if (e.key === "Shift") shiftPressed.current = false;
    };
    window.addEventListener("keydown", down);
    window.addEventListener("keyup", up);
    return () => {
      window.removeEventListener("keydown", down);
      window.removeEventListener("keyup", up);
    };
  }, []);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      if (document.querySelector('[role="dialog"]')) return;
      setSelected(new Set());
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, []);

  const autoGrid = data ? mediaHeavy(data.files) : false;
  const view = viewOverride ?? (autoGrid ? "grid" : "table");

  const setView = (next: "table" | "grid") => {
    setViewOverride(next);
    localStorage.setItem(`flink:view:${path}`, next);
  };

  const setSort = (field: "name" | "size" | "modified") => {
    const next = new URLSearchParams(searchParams);
    if (sortBy === field) {
      if (sortDir === "asc") {
        next.set("dir", "desc");
      } else {
        next.delete("sort");
        next.delete("dir");
      }
    } else {
      next.set("sort", field);
      next.delete("dir");
    }
    setSearchParams(next);
  };

  const goTo = (target: string) => {
    const clean = target.replace(/^\/+|\/+$/g, "");
    navigate(clean ? `/files/${clean.split("/").map(encodeURIComponent).join("/")}/` : "/files/");
  };

  const refresh = () => queryClient.invalidateQueries({ queryKey: ["files"] });

  const run = async (action: Promise<{ notice?: string } | void>) => {
    try {
      const result = await action;
      if (result && "notice" in result && result.notice) toast.success(result.notice);
      void refresh();
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Operation failed.");
    }
  };

  const orderedKeys = useMemo(
    () => [...(data?.folders.map((f) => f.key) ?? []), ...sortedFiles.map((f) => f.key)],
    [data?.folders, sortedFiles],
  );
  const allSelected = orderedKeys.length > 0 && orderedKeys.every((key) => selected.has(key));
  const someSelected = selected.size > 0 && !allSelected;

  const toggleOne = (key: string) => {
    if (shiftPressed.current && lastClicked.current) {
      const start = orderedKeys.indexOf(lastClicked.current);
      const end = orderedKeys.indexOf(key);
      if (start >= 0 && end >= 0) {
        const [from, to] = start < end ? [start, end] : [end, start];
        setSelected((prev) => {
          const next = new Set(prev);
          for (let i = from; i <= to; i++) next.add(orderedKeys[i]);
          return next;
        });
        lastClicked.current = key;
        return;
      }
    }

    lastClicked.current = key;
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };

  const toggleAll = (checked: boolean) => {
    setSelected(checked ? new Set(orderedKeys) : new Set());
  };

  const openPreview = (key: string) =>
    navigate(`/files/preview?key=${encodeURIComponent(key)}`, {
      state: { backgroundLocation: location },
    });

  const openRename = (item: { key: string; name: string }) =>
    setRenameTarget({ key: item.key, name: item.name });

  const openDelete = (key?: string) => {
    if (key) setSelected(new Set([key]));
    setDeleteOpen(true);
  };

  const startDrag = (e: React.DragEvent, key: string) => {
    e.dataTransfer.effectAllowed = "move";
    e.dataTransfer.setData("text/plain", key);
    dragKeys.current = selected.has(key) ? [...selected] : [key];
  };

  const folderDropProps = (folderKey: string) => ({    onDragOver: (e: React.DragEvent) => {
      if (dragKeys.current.length === 0) return;
      e.preventDefault();
      e.dataTransfer.dropEffect = "move";
      setDropTarget(folderKey);
    },
    onDragLeave: () => setDropTarget((current) => (current === folderKey ? null : current)),
    onDrop: (e: React.DragEvent) => {
      e.preventDefault();
      const keys = dragKeys.current;
      dragKeys.current = [];
      setDropTarget(null);
      if (keys.length > 0) {
        void run(moveItems(keys, folderKey)).then(() => setSelected(new Set()));
      }
    },
  });

  const emptyState = (
    <div className="flex flex-col items-center gap-2 text-sm text-muted-foreground">
      <p>{query ? `No files match "${query}".` : "This folder is empty."}</p>
      {!query && (
        <button
          type="button"
          className="font-medium text-primary hover:underline"
          onClick={() => document.getElementById("upload-input")?.click()}
        >
          Upload files
        </button>
      )}
    </div>
  );

  const rowMenu = (item: FolderItem | FileItem, isFile: boolean) => (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon" className="size-8" aria-label={`Actions for ${item.name}`}>
          <MoreVertical className="size-4" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {isFile && (
          <DropdownMenuItem onSelect={() => openPreview(item.key)}>
            <Eye /> Preview
          </DropdownMenuItem>
        )}
        {isFile && (
          <DropdownMenuItem asChild>
            <a href={downloadHref(item.key)}>
              <Download /> Download
            </a>
          </DropdownMenuItem>
        )}
        <DropdownMenuItem onSelect={() => openRename(item)}>
          <Pencil /> Rename
        </DropdownMenuItem>
        <DropdownMenuItem
          onSelect={() => {
            setSelected(new Set([item.key]));
            setTransferMode("copy");
          }}
        >
          <Copy /> Copy
        </DropdownMenuItem>
        <DropdownMenuItem
          onSelect={() => {
            setSelected(new Set([item.key]));
            setTransferMode("move");
          }}
        >
          <Move /> Move
        </DropdownMenuItem>
        {isFile && (
          <DropdownMenuItem onSelect={() => setShareTarget(item as FileItem)}>
            <Share2 /> Share
          </DropdownMenuItem>
        )}
        <DropdownMenuSeparator />
        <DropdownMenuItem variant="destructive" onSelect={() => openDelete(item.key)}>
          <Trash2 /> Delete
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  );

  return (
    <div className="mx-auto max-w-6xl space-y-4">
      <nav aria-label="Breadcrumb" className="flex flex-wrap items-center gap-1 text-sm">
        {path && (
          <button
            type="button"
            aria-label="Go up one level"
            className="mr-1 rounded px-1.5 py-0.5 hover:bg-muted"
            onClick={() => goTo(parentPath(path))}
          >
            ↑
          </button>
        )}
        {(data?.breadcrumb ?? [{ name: "Root", path: "" }]).map((crumb, i, crumbs) => (
          <span key={crumb.path} className="flex items-center gap-1">
            {i > 0 && <ChevronRight className="size-3.5 text-muted-foreground" />}
            <button
              type="button"
              className="rounded px-1 py-0.5 hover:bg-muted"
              aria-current={i === crumbs.length - 1 ? "page" : undefined}
              onClick={() => goTo(crumb.path)}
            >
              {crumb.name}
            </button>
          </span>
        ))}
      </nav>

      <div className="flex flex-wrap items-center gap-2">
        <form
          className="flex min-w-64 flex-1 gap-2"
          onSubmit={(e) => {
            e.preventDefault();
            const next = new URLSearchParams(searchParams);
            if (search.trim()) next.set("q", search.trim());
            else next.delete("q");
            setSearchParams(next);
          }}
        >
          <div className="relative flex-1">
            <Search className="pointer-events-none absolute left-3 top-2.5 size-4 text-muted-foreground" />
            <Input
              className="pl-9"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder="Search files in this folder..."
            />
          </div>
          <Button type="submit" variant="outline">
            Search
          </Button>
          {query && (
            <Button
              type="button"
              variant="ghost"
              onClick={() => {
                setSearch("");
                setSearchParams({});
              }}
            >
              Clear
            </Button>
          )}
        </form>

        <Uploader path={path} existing={data.files.map((f) => f.name)} onUploaded={() => void refresh()} />
        <Button type="button" variant="outline" onClick={() => setNewFolderOpen(true)}>
          <Plus /> <span className="hidden sm:inline">New folder</span>
        </Button>

        <div className="flex rounded-md border border-border p-0.5" role="group" aria-label="View mode">
          <Button
            variant={view === "table" ? "secondary" : "ghost"}
            size="sm"
            className="h-7 px-2"
            onClick={() => setView("table")}
            aria-label="Table view"
          >
            <List />
          </Button>
          <Button
            variant={view === "grid" ? "secondary" : "ghost"}
            size="sm"
            className="h-7 px-2"
            onClick={() => setView("grid")}
            aria-label="Grid view"
          >
            <Grid3X3 />
          </Button>
        </div>
      </div>

      {selected.size > 0 && (
        <div className="sticky top-0 z-20 flex flex-wrap items-center gap-2 rounded-xl border border-border bg-secondary/90 px-3 py-2 text-sm shadow-sm backdrop-blur">
          <span className="font-medium">{selected.size} selected</span>
          <span className="hidden text-xs text-muted-foreground sm:inline">Esc to clear · Shift-click for range</span>
          <div className="ml-auto flex flex-wrap gap-2">
            <Button size="sm" variant="outline" onClick={() => setTransferMode("copy")}>
              Copy
            </Button>
            <Button size="sm" variant="outline" onClick={() => setTransferMode("move")}>
              Move
            </Button>
            <Button size="sm" variant="outline" onClick={() => void run(downloadZip([...selected]))}>
              Download ZIP
            </Button>
            <Button size="sm" variant="destructive" onClick={() => setDeleteOpen(true)}>
              Delete
            </Button>
            <Button size="sm" variant="ghost" onClick={() => setSelected(new Set())}>
              Clear
            </Button>
          </div>
        </div>
      )}

      {filesQuery.isError && (
        <div className="flex items-center gap-3 rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
          <span className="flex-1">{(filesQuery.error as Error).message}</span>
          <button type="button" className="font-medium underline" onClick={() => void filesQuery.refetch()}>
            Retry
          </button>
        </div>
      )}

      {filesQuery.isLoading ? (
        <div className="space-y-2">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : view === "table" ? (
        <>
        <div className="space-y-2 md:hidden">
          {data?.folders.map((folder) => (
            <div
              key={folder.key}
              draggable
              onDragStart={(e) => startDrag(e, folder.key)}
              {...folderDropProps(folder.key)}
              className={cn(
                "flex items-center gap-2 rounded-xl border border-border bg-card px-3 py-2.5",
                dropTarget === folder.key && "bg-secondary/40 outline outline-1 outline-primary",
              )}
            >
              <Checkbox
                checked={selected.has(folder.key)}
                onCheckedChange={() => toggleOne(folder.key)}
                aria-label={`Select ${folder.name}`}
              />
              <button
                type="button"
                className="flex min-w-0 flex-1 items-center gap-2 text-left"
                onClick={() => goTo(folder.key)}
              >
                <FolderIcon className="size-4 shrink-0 text-brand" />
                <span className="truncate text-sm font-medium">{folder.name}</span>
              </button>
              {rowMenu(folder, false)}
            </div>
          ))}
          {sortedFiles.map((file) => (
            <div
              key={file.key}
              draggable
              onDragStart={(e) => startDrag(e, file.key)}
              className="flex items-center gap-2 rounded-xl border border-border bg-card px-3 py-2.5"
            >
              <Checkbox
                checked={selected.has(file.key)}
                onCheckedChange={() => toggleOne(file.key)}
                aria-label={`Select ${file.name}`}
              />
              <button
                type="button"
                className="flex min-w-0 flex-1 flex-col text-left"
                onClick={() => openPreview(file.key)}
              >
                <span className="flex items-center gap-2 truncate text-sm font-medium">
                  <FileKindIcon kind={file.kind} className="size-4 shrink-0 text-brand-dark" />
                  {file.name}
                </span>
                <span className="text-xs text-muted-foreground">
                  {formatBytes(file.size)} · {formatDate(file.modified)}
                </span>
              </button>
              {rowMenu(file, true)}
            </div>
          ))}
          {data && data.folders.length === 0 && sortedFiles.length === 0 && (
            <div className="rounded-xl border border-dashed border-border p-8 text-center">
              {emptyState}
            </div>
          )}
        </div>

        <div className="hidden overflow-hidden rounded-xl border border-border bg-card md:block">
          <table className="w-full text-sm">
            <thead className="bg-muted/60 text-left text-xs uppercase tracking-wide text-muted-foreground">
              <tr>
                <th className="w-10 px-3 py-2">
                  <Checkbox
                    checked={allSelected ? true : someSelected ? "indeterminate" : false}
                    onCheckedChange={(checked) => toggleAll(checked === true)}
                    aria-label="Select all"
                  />
                </th>
                <th className="px-3 py-2 font-medium">
                  <button
                    type="button"
                    className="inline-flex items-center gap-1 hover:text-foreground"
                    onClick={() => setSort("name")}
                  >
                    Name
                    {sortBy === "name" ? (
                      sortDir === "asc" ? <ArrowUp className="size-3.5" /> : <ArrowDown className="size-3.5" />
                    ) : (
                      <ArrowUpDown className="size-3.5 opacity-50" />
                    )}
                  </button>
                </th>
                <th className="hidden px-3 py-2 font-medium sm:table-cell">
                  <button
                    type="button"
                    className="inline-flex items-center gap-1 hover:text-foreground"
                    onClick={() => setSort("size")}
                  >
                    Size
                    {sortBy === "size" ? (
                      sortDir === "asc" ? <ArrowUp className="size-3.5" /> : <ArrowDown className="size-3.5" />
                    ) : (
                      <ArrowUpDown className="size-3.5 opacity-50" />
                    )}
                  </button>
                </th>
                <th className="hidden px-3 py-2 font-medium md:table-cell">
                  <button
                    type="button"
                    className="inline-flex items-center gap-1 hover:text-foreground"
                    onClick={() => setSort("modified")}
                  >
                    Modified
                    {sortBy === "modified" ? (
                      sortDir === "asc" ? <ArrowUp className="size-3.5" /> : <ArrowDown className="size-3.5" />
                    ) : (
                      <ArrowUpDown className="size-3.5 opacity-50" />
                    )}
                  </button>
                </th>
                <th className="w-12 px-3 py-2" />
              </tr>
            </thead>
            <tbody>
              {data?.folders.map((folder) => (
                <tr
                  key={folder.key}
                  draggable
                  onDragStart={(e) => startDrag(e, folder.key)}
                  {...folderDropProps(folder.key)}
                  className={cn(
                    "border-t border-border hover:bg-muted/40",
                    dropTarget === folder.key && "bg-secondary/40 outline outline-1 outline-primary",
                  )}
                >
                  <td className="px-3 py-2">
                    <Checkbox
                      checked={selected.has(folder.key)}
                      onCheckedChange={() => toggleOne(folder.key)}
                      aria-label={`Select ${folder.name}`}
                    />
                  </td>
                  <td className="px-3 py-2">
                    <button
                      type="button"
                      className="flex items-center gap-2 font-medium hover:underline"
                      onClick={() => goTo(folder.key)}
                    >
                      <FolderIcon className="size-4 text-brand" /> {folder.name}
                    </button>
                  </td>
                  <td className="hidden px-3 py-2 text-muted-foreground sm:table-cell">—</td>
                  <td className="hidden px-3 py-2 text-muted-foreground md:table-cell">—</td>
                  <td className="px-3 py-2 text-right">{rowMenu(folder, false)}</td>
                </tr>
              ))}
              {sortedFiles.map((file) => (
                <tr
                  key={file.key}
                  draggable
                  onDragStart={(e) => startDrag(e, file.key)}
                  className="border-t border-border hover:bg-muted/40"
                >
                  <td className="px-3 py-2">
                    <Checkbox
                      checked={selected.has(file.key)}
                      onCheckedChange={() => toggleOne(file.key)}
                      aria-label={`Select ${file.name}`}
                    />
                  </td>
                  <td className="px-3 py-2">
                    <button
                      type="button"
                      className="flex items-center gap-2 font-medium hover:underline"
                      onClick={() => openPreview(file.key)}
                    >
                      <FileKindIcon kind={file.kind} className="size-4 text-brand-dark" /> {file.name}
                    </button>
                  </td>
                  <td className="hidden px-3 py-2 text-muted-foreground sm:table-cell">
                    {formatBytes(file.size)}
                  </td>
                  <td className="hidden px-3 py-2 text-muted-foreground md:table-cell">
                    {formatDate(file.modified)}
                  </td>
                  <td className="px-3 py-2 text-right">{rowMenu(file, true)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {data && data.folders.length === 0 && sortedFiles.length === 0 && (
            <div className="px-4 py-10 text-center">{emptyState}</div>
          )}
        </div>
        </>
      ) : (
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5">
          {data?.folders.map((folder) => (
            <div
              key={folder.key}
              draggable
              onDragStart={(e) => startDrag(e, folder.key)}
              {...folderDropProps(folder.key)}
              className={cn(
                "group relative rounded-xl border border-border bg-card p-3",
                dropTarget === folder.key && "bg-secondary/40 outline outline-1 outline-primary",
              )}
            >
              <Checkbox
                className="absolute left-2 top-2 z-10"
                checked={selected.has(folder.key)}
                onCheckedChange={() => toggleOne(folder.key)}
                aria-label={`Select ${folder.name}`}
              />
              <button
                type="button"
                className="flex w-full flex-col items-center gap-2 py-2 text-center"
                onClick={() => goTo(folder.key)}
              >
                <FolderIcon className="size-10 text-brand" />
                <span className="w-full truncate text-xs font-medium">{folder.name}</span>
                <span className="text-[11px] text-muted-foreground">Folder</span>
              </button>
              <div className="absolute right-1 top-1 opacity-0 transition-opacity focus-within:opacity-100 group-hover:opacity-100">
                {rowMenu(folder, false)}
              </div>
            </div>
          ))}
          {sortedFiles.map((file) => (
            <div
              key={file.key}
              draggable
              onDragStart={(e) => startDrag(e, file.key)}
              className="group relative rounded-xl border border-border bg-card p-3"
            >
              <Checkbox
                className="absolute left-2 top-2 z-10"
                checked={selected.has(file.key)}
                onCheckedChange={() => toggleOne(file.key)}
                aria-label={`Select ${file.name}`}
              />
              <button
                type="button"
                className="flex w-full flex-col items-center gap-2 py-2 text-center"
                onClick={() => openPreview(file.key)}
              >
                <FileKindIcon kind={file.kind} className="size-10 text-brand-dark" />
                <span className="w-full truncate text-xs font-medium">{file.name}</span>
                <span className="text-[11px] text-muted-foreground">{formatBytes(file.size)}</span>
              </button>
              <div className="absolute right-1 top-1 opacity-100 transition-opacity focus-within:opacity-100 md:opacity-0 md:group-hover:opacity-100">
                {rowMenu(file, true)}
              </div>
            </div>
          ))}
          {data && data.folders.length === 0 && sortedFiles.length === 0 && (
            <div className="col-span-full py-10 text-center">{emptyState}</div>
          )}
        </div>
      )}

      {filesQuery.hasNextPage && (
        <div className="flex justify-center">
          <Button
            variant="outline"
            onClick={() => void filesQuery.fetchNextPage()}
            disabled={filesQuery.isFetchingNextPage}
          >
            {filesQuery.isFetchingNextPage ? "Loading…" : "Load more"}
          </Button>
        </div>
      )}

      {data.truncated && (
        <p className="text-xs text-muted-foreground">
          List truncated because it is too large; open a subfolder to see the rest.
        </p>
      )}

      <TextPromptDialog
        open={newFolderOpen}
        onOpenChange={setNewFolderOpen}
        title="New folder"
        placeholder="Folder name"
        submitLabel="Create"
        onSubmit={(name) => {
          setNewFolderOpen(false);
          void run(createFolder(path, name));
        }}
      />

      <TextPromptDialog
        open={renameTarget !== null}
        onOpenChange={(open) => !open && setRenameTarget(null)}
        title="Rename"
        placeholder="New name"
        defaultValue={renameTarget?.name ?? ""}
        submitLabel="Rename"
        onSubmit={(name) => {
          if (!renameTarget) return;
          const target = renameTarget;
          setRenameTarget(null);
          void run(renameItem(path, target.key, name));
        }}
      />

      <TransferDialog
        mode={transferMode}
        count={selected.size}
        onOpenChange={(open) => !open && setTransferMode(null)}
        onSubmit={(dest) => {
          const keys = [...selected];
          const mode = transferMode;
          setTransferMode(null);
          if (mode === "move") void run(moveItems(keys, dest));
          else void run(copyItems(keys, dest));
        }}
      />

      <AlertDialog open={deleteOpen} onOpenChange={setDeleteOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Move {selected.size} item(s) to trash?</AlertDialogTitle>
            <AlertDialogDescription>
              They can be restored later from the Trash page.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                const keys = [...selected];
                setDeleteOpen(false);
                setSelected(new Set());
                void run(deleteItems(keys));
              }}
            >
              Delete
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <ShareDialog target={shareTarget} onOpenChange={(open) => !open && setShareTarget(null)} />
    </div>
  );
}

function TextPromptDialog({
  open,
  onOpenChange,
  title,
  placeholder,
  defaultValue = "",
  submitLabel,
  onSubmit,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  title: string;
  placeholder: string;
  defaultValue?: string;
  submitLabel: string;
  onSubmit: (value: string) => void;
}) {
  const [value, setValue] = useState(defaultValue);

  useEffect(() => {
    if (open) setValue(defaultValue);
  }, [open, defaultValue]);

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
        </DialogHeader>
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            const trimmed = value.trim();
            if (trimmed) onSubmit(trimmed);
          }}
        >
          <Input
            autoFocus
            value={value}
            onChange={(e) => setValue(e.target.value)}
            placeholder={placeholder}
          />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              Cancel
            </Button>
            <Button type="submit">{submitLabel}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}

function TransferDialog({
  mode,
  count,
  onOpenChange,
  onSubmit,
}: {
  mode: "copy" | "move" | null;
  count: number;
  onOpenChange: (open: boolean) => void;
  onSubmit: (dest: string) => void;
}) {
  const [dest, setDest] = useState("");

  useEffect(() => {
    if (mode) setDest("");
  }, [mode]);

  return (
    <Dialog open={mode !== null} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>
            {mode === "move" ? "Move" : "Copy"} {count} item(s)
          </DialogTitle>
          <DialogDescription>Choose the destination folder.</DialogDescription>
        </DialogHeader>
        <FolderPicker value={dest} onChange={setDest} />
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button onClick={() => onSubmit(dest)}>
            {mode === "move" ? "Move here" : "Copy here"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function ShareDialog({
  target,
  onOpenChange,
}: {
  target: FileItem | null;
  onOpenChange: (open: boolean) => void;
}) {
  const [expires, setExpires] = useState("24h");
  const [link, setLink] = useState("");
  const [pending, setPending] = useState(false);

  useEffect(() => {
    setLink("");
    setExpires("24h");
  }, [target]);

  const create = async () => {
    if (!target) return;
    setPending(true);
    try {
      const result = await createShare(target.key, expires);
      const url = `${window.location.origin}/s/${result.token}`;
      setLink(url);
      if (await copyText(url)) toast.success("Share link created and copied.");
      else toast.success("Share link created.");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to create share link.");
    } finally {
      setPending(false);
    }
  };

  return (
    <Dialog open={target !== null} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle className="truncate">Share {target?.name}</DialogTitle>
          <DialogDescription>
            Anyone with the link can download the file until it expires.
          </DialogDescription>
        </DialogHeader>

        {link ? (
          <div className="flex gap-2">
            <Input readOnly value={link} />
            <Button
              type="button"
              onClick={async () => {
                if (await copyText(link)) toast.success("Copied.");
                else toast.error("Copy failed.");
              }}
            >
              Copy
            </Button>
          </div>
        ) : (
          <div className="space-y-4">
            <div className="space-y-1.5">
              <Label htmlFor="share-expires">Link lifetime</Label>
              <select
                id="share-expires"
                aria-label="Link lifetime"
                className="h-9 w-full rounded-md border border-input bg-card px-3 text-sm"
                value={expires}
                onChange={(e) => setExpires(e.target.value)}
              >
                <option value="1h">1 hour</option>
                <option value="24h">1 day</option>
                <option value="168h">7 days</option>
                <option value="720h">30 days</option>
              </select>
            </div>
            <DialogFooter>
              <Button variant="outline" onClick={() => onOpenChange(false)}>
                Cancel
              </Button>
              <Button onClick={() => void create()} disabled={pending}>
                Create link
              </Button>
            </DialogFooter>
          </div>
        )}
      </DialogContent>
    </Dialog>
  );
}
