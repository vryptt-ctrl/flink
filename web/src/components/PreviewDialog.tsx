import { useQuery } from "@tanstack/react-query";
import { useNavigate, useSearchParams } from "react-router-dom";
import { ArrowLeft, Download } from "lucide-react";
import { downloadHref, getPreview, type PreviewResponse } from "@/lib/api";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogTitle } from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";

function fileName(key: string) {
  return key.split("/").pop() ?? key;
}

function PreviewContent({ objectKey }: { objectKey: string }) {
  const query = useQuery({
    queryKey: ["preview", objectKey],
    queryFn: () => getPreview(objectKey),
    enabled: objectKey !== "",
  });

  if (query.isLoading) return <Skeleton className="h-64 w-full" />;
  if (query.isError) return <p className="text-sm text-destructive">{(query.error as Error).message}</p>;
  if (!query.data) return null;
  return <PreviewBody data={query.data} name={fileName(objectKey)} />;
}

export function PreviewDialog() {
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const key = searchParams.get("key") ?? "";
  const name = fileName(key);

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) navigate(-1);
      }}
    >
      <DialogContent className="flex h-[90vh] w-[96vw] max-w-6xl flex-col gap-0 p-0">
        <div className="flex items-center gap-3 border-b border-border px-5 py-3 pr-12">
          <DialogTitle className="truncate text-sm font-semibold">{name}</DialogTitle>
          <div className="ml-auto flex shrink-0 items-center gap-2">
            <Button asChild variant="outline" size="sm">
              <a href={downloadHref(key)}>
                <Download /> Download
              </a>
            </Button>
          </div>
        </div>

        <div className="min-h-0 flex-1 overflow-auto p-5">
          <PreviewContent objectKey={key} />
        </div>
      </DialogContent>
    </Dialog>
  );
}

export function PreviewPage() {
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const key = searchParams.get("key") ?? "";
  const name = fileName(key);

  const parent = key.includes("/") ? key.slice(0, key.lastIndexOf("/")) : "";
  const goBack = () =>
    navigate(parent ? `/files/${parent.split("/").map(encodeURIComponent).join("/")}/` : "/files/");

  return (
    <div className="mx-auto max-w-6xl space-y-4">
      <div className="flex flex-wrap items-center gap-3">
        <Button variant="outline" onClick={goBack}>
          <ArrowLeft /> Back
        </Button>
        <h1 className="truncate text-lg font-semibold">{name}</h1>
        <Button asChild className="ml-auto">
          <a href={downloadHref(key)}>
            <Download /> Download
          </a>
        </Button>
      </div>

      <div className="rounded-xl border border-border bg-card p-4">
        <PreviewContent objectKey={key} />
      </div>
    </div>
  );
}

function PreviewBody({ data, name }: { data: PreviewResponse; name: string }) {
  switch (data.kind) {
    case "image":
      return <img src={data.url} alt={name} className="mx-auto max-h-full object-contain" />;
    case "video":
      return <video src={data.url} controls className="mx-auto max-h-full w-full" />;
    case "audio":
      return <audio src={data.url} controls className="w-full" />;
    case "pdf":
      return (
        <iframe
          src={data.url}
          title={name}
          className="h-[70vh] w-full rounded-lg border border-border"
        />
      );
    case "text":
      return (
        <>
          <pre className="overflow-auto whitespace-pre-wrap break-words rounded-lg bg-brand-deep p-4 text-xs leading-relaxed text-emerald-50">
            {data.text}
          </pre>
          {data.truncated && (
            <p className="mt-2 text-xs text-muted-foreground">
              Preview truncated because the file is large; download it to see the full content.
            </p>
          )}
        </>
      );
    default:
      return <p className="text-sm text-muted-foreground">This file type cannot be previewed.</p>;
  }
}
