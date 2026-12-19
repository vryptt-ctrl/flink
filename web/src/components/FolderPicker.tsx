import { useQuery } from "@tanstack/react-query";
import { ChevronRight } from "lucide-react";
import { listFiles } from "@/lib/api";
import { parentPath } from "@/lib/files";
import { FolderIcon } from "@/components/FileIcon";
import { Skeleton } from "@/components/ui/skeleton";

export function FolderPicker({
  value,
  onChange,
}: {
  value: string;
  onChange: (path: string) => void;
}) {
  const listing = useQuery({
    queryKey: ["files", value, ""],
    queryFn: () => listFiles(value, ""),
  });

  const folders = listing.data?.folders ?? [];
  const segments = value.split("/").filter(Boolean);

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center gap-1 rounded-md border border-border bg-muted/30 px-2 py-1.5 text-sm">
        <button type="button" className="rounded px-1 py-0.5 hover:bg-muted" onClick={() => onChange("")}>
          Root
        </button>
        {segments.map((part, i) => {
          const target = segments.slice(0, i + 1).join("/");
          return (
            <span key={target} className="flex items-center gap-1">
              <ChevronRight className="size-3.5 text-muted-foreground" />
              <button
                type="button"
                className="rounded px-1 py-0.5 hover:bg-muted"
                onClick={() => onChange(target)}
              >
                {part}
              </button>
            </span>
          );
        })}
      </div>

      <div className="h-56 overflow-auto rounded-md border border-border">
        {value && (
          <button
            type="button"
            className="flex w-full items-center gap-2 border-b border-border px-3 py-1.5 text-left text-sm text-muted-foreground hover:bg-muted"
            onClick={() => onChange(parentPath(value))}
          >
            ← Up
          </button>
        )}

        {listing.isLoading && <Skeleton className="m-3 h-6" />}
        {listing.isError && (
          <p className="p-3 text-sm text-destructive">{(listing.error as Error).message}</p>
        )}

        {folders.map((folder) => (
          <button
            key={folder.key}
            type="button"
            className="flex w-full items-center gap-2 px-3 py-1.5 text-left text-sm hover:bg-muted"
            onClick={() => onChange(folder.key.replace(/\/+$/, ""))}
          >
            <FolderIcon className="size-4 text-brand" />
            <span className="truncate">{folder.name}</span>
            <ChevronRight className="ml-auto size-3.5 text-muted-foreground" />
          </button>
        ))}

        {!listing.isLoading && !listing.isError && folders.length === 0 && (
          <p className="p-3 text-sm text-muted-foreground">No subfolders.</p>
        )}
      </div>

      <p className="text-xs text-muted-foreground">
        Destination: <code>{value ? `/${value}` : "/"}</code>
      </p>
    </div>
  );
}
