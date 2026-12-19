import { useCallback, useEffect, useRef, useState } from "react";
import { CloudUpload, RotateCcw, Upload, X } from "lucide-react";
import { toast } from "sonner";
import { uploadFile } from "@/lib/api";
import { formatBytes } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Progress } from "@/components/ui/progress";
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

type UploadStatus = "pending" | "uploading" | "done" | "error" | "canceled";

type UploadItem = {
  id: number;
  file: File;
  progress: number;
  status: UploadStatus;
  error?: string;
};

export function Uploader({
  path,
  existing,
  onUploaded,
}: {
  path: string;
  existing: string[];
  onUploaded: () => void;
}) {
  const inputRef = useRef<HTMLInputElement>(null);
  const nextID = useRef(0);
  const queue = useRef<{ id: number; file: File }[]>([]);
  const running = useRef(false);
  const abortRef = useRef<AbortController | null>(null);
  const pendingFiles = useRef<File[]>([]);
  const dragDepth = useRef(0);

  const [items, setItems] = useState<UploadItem[]>([]);
  const [busy, setBusy] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [confirmOpen, setConfirmOpen] = useState(false);

  const processQueue = useCallback(async () => {
    if (running.current) return;
    running.current = true;
    setBusy(true);

    let succeeded = 0;
    let failed = 0;

    while (queue.current.length > 0) {
      const next = queue.current.shift();
      if (!next) break;

      const controller = new AbortController();
      abortRef.current = controller;

      setItems((prev) => prev.map((it) => (it.id === next.id ? { ...it, status: "uploading" } : it)));
      try {
        await uploadFile(
          path,
          next.file,
          (fraction) => {
            setItems((prev) => prev.map((it) => (it.id === next.id ? { ...it, progress: fraction } : it)));
          },
          controller.signal,
        );
        succeeded++;
        setItems((prev) => prev.map((it) => (it.id === next.id ? { ...it, status: "done", progress: 1 } : it)));
      } catch (err) {
        const canceled = err instanceof DOMException && err.name === "AbortError";
        if (!canceled) failed++;
        setItems((prev) =>
          prev.map((it) =>
            it.id === next.id
              ? {
                  ...it,
                  status: canceled ? "canceled" : "error",
                  error: canceled ? undefined : err instanceof Error ? err.message : "upload failed",
                }
              : it,
          ),
        );
      }
      abortRef.current = null;
    }

    running.current = false;
    setBusy(false);

    if (failed === 0 && succeeded > 0) toast.success(`${succeeded} file(s) uploaded.`);
    if (failed > 0) toast.error(`${failed} of ${succeeded + failed} upload(s) failed.`);
    onUploaded();
  }, [path, onUploaded]);

  const enqueue = useCallback(
    (files: File[]) => {
      if (files.length === 0) return;
      const entries = files.map((file) => ({ id: ++nextID.current, file }));
      setItems((prev) => [
        ...prev,
        ...entries.map(({ id, file }) => ({ id, file, progress: 0, status: "pending" as UploadStatus })),
      ]);
      queue.current.push(...entries);
      void processQueue();
    },
    [processQueue],
  );

  const requestFiles = (files: File[]) => {
    if (files.length === 0) return;
    const names = new Set(existing);
    if (files.some((file) => names.has(file.name))) {
      pendingFiles.current = files;
      setConfirmOpen(true);
      return;
    }
    enqueue(files);
  };

  const cancelAll = () => {
    queue.current = [];
    abortRef.current?.abort();
    setItems((prev) => prev.map((it) => (it.status === "pending" ? { ...it, status: "canceled" } : it)));
  };

  const retry = (id: number) => {
    const item = items.find((it) => it.id === id);
    if (!item) return;
    setItems((prev) =>
      prev.map((it) => (it.id === id ? { ...it, status: "pending", error: undefined, progress: 0 } : it)),
    );
    queue.current.push({ id, file: item.file });
    void processQueue();
  };

  useEffect(() => {
    const onDragEnter = (e: DragEvent) => {
      if (!e.dataTransfer?.types.includes("Files")) return;
      dragDepth.current++;
      setDragging(true);
    };
    const onDragLeave = () => {
      dragDepth.current = Math.max(0, dragDepth.current - 1);
      if (dragDepth.current === 0) setDragging(false);
    };
    const onDragOver = (e: DragEvent) => {
      if (e.dataTransfer?.types.includes("Files")) e.preventDefault();
    };
    const onDrop = (e: DragEvent) => {
      e.preventDefault();
      dragDepth.current = 0;
      setDragging(false);
      const files = e.dataTransfer?.files;
      if (files && files.length > 0) requestFiles(Array.from(files));
    };

    window.addEventListener("dragenter", onDragEnter);
    window.addEventListener("dragleave", onDragLeave);
    window.addEventListener("dragover", onDragOver);
    window.addEventListener("drop", onDrop);
    return () => {
      window.removeEventListener("dragenter", onDragEnter);
      window.removeEventListener("dragleave", onDragLeave);
      window.removeEventListener("dragover", onDragOver);
      window.removeEventListener("drop", onDrop);
    };
  });

  const active = items.filter((it) => it.status !== "canceled");
  const totalBytes = active.reduce((sum, it) => sum + it.file.size, 0);
  const doneBytes = active.reduce((sum, it) => sum + it.file.size * it.progress, 0);
  const overall = totalBytes > 0 ? Math.round((doneBytes / totalBytes) * 100) : 0;

  const statusLabel = (it: UploadItem) => {
    switch (it.status) {
      case "done":
        return "Done";
      case "error":
        return "Failed";
      case "canceled":
        return "Canceled";
      case "uploading":
        return `${Math.round(it.progress * 100)}%`;
      default:
        return "Queued";
    }
  };

  return (
    <>
      <input
        ref={inputRef}
        id="upload-input"
        type="file"
        multiple
        className="hidden"
        onChange={(e) => {
          const files = e.target.files;
          if (files) requestFiles(Array.from(files));
          e.target.value = "";
        }}
      />
      <Button type="button" onClick={() => inputRef.current?.click()} disabled={busy}>
        <Upload /> <span className="hidden sm:inline">Upload</span>
      </Button>

      {dragging && (
        <div className="pointer-events-none fixed inset-0 z-40 grid place-items-center bg-brand-deep/30 backdrop-blur-[1px]">
          <div className="flex flex-col items-center gap-2 rounded-2xl border-2 border-dashed border-primary bg-card px-10 py-8 text-primary shadow-xl">
            <CloudUpload className="size-10" />
            <p className="font-medium">Drop files to upload</p>
          </div>
        </div>
      )}

      {items.length > 0 && (
        <div className="fixed inset-x-0 bottom-0 z-40 border-t border-border bg-card p-3 shadow-xl sm:inset-x-auto sm:bottom-4 sm:right-4 sm:w-96 sm:rounded-xl sm:border">
          <div className="mb-2 flex items-center justify-between gap-2">
            <p className="text-sm font-semibold">Uploads</p>
            {busy ? (
              <Button variant="ghost" size="sm" onClick={cancelAll}>
                Cancel
              </Button>
            ) : (
              <Button
                variant="ghost"
                size="icon"
                className="size-6"
                onClick={() => setItems([])}
                aria-label="Clear uploads"
              >
                <X />
              </Button>
            )}
          </div>

          <Progress value={overall} label={`Overall upload progress ${overall}%`} className="mb-2" />

          <ul className="max-h-56 space-y-2 overflow-auto">
            {items.map((it) => (
              <li key={it.id} className="space-y-1">
                <div className="flex items-center justify-between gap-2 text-xs">
                  <span className="truncate">{it.file.name}</span>
                  <span className="flex shrink-0 items-center gap-1 text-muted-foreground">
                    {formatBytes(it.file.size)} · {statusLabel(it)}
                    {it.status === "error" && (
                      <button
                        type="button"
                        className="ml-1 underline"
                        onClick={() => retry(it.id)}
                        aria-label={`Retry ${it.file.name}`}
                      >
                        <RotateCcw className="inline size-3" />
                      </button>
                    )}
                  </span>
                </div>
                <Progress value={it.progress * 100} label={`Uploading ${it.file.name}`} />
                {it.error && <p className="text-[11px] text-destructive">{it.error}</p>}
              </li>
            ))}
          </ul>
        </div>
      )}

      <AlertDialog open={confirmOpen} onOpenChange={setConfirmOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Overwrite existing files?</AlertDialogTitle>
            <AlertDialogDescription>
              Some selected files already exist in this folder. Uploading will replace them.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel
              onClick={() => {
                pendingFiles.current = [];
              }}
            >
              Cancel
            </AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                const files = pendingFiles.current;
                pendingFiles.current = [];
                enqueue(files);
              }}
            >
              Overwrite
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  );
}
