import { useSearchParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { listAudit } from "@/lib/api";
import { formatDate } from "@/lib/utils";
import { PageHeader } from "@/components/PageHeader";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";

export default function AdminAudit() {
  const [searchParams, setSearchParams] = useSearchParams();
  const parsed = Number(searchParams.get("page") ?? "1");
  const page = Number.isFinite(parsed) && parsed > 0 ? parsed : 1;

  const auditQuery = useQuery({ queryKey: ["audit", page], queryFn: () => listAudit(page) });
  const data = auditQuery.data;

  const go = (next: number) => {
    const params = new URLSearchParams(searchParams);
    if (next > 1) params.set("page", String(next));
    else params.delete("page");
    setSearchParams(params);
  };

  return (
    <div className="space-y-4">
      <PageHeader
        title="Audit log"
        description={`Page ${data?.page ?? page} of ${data?.pages ?? 1}`}
      />

      {auditQuery.isError && (
        <p className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
          {(auditQuery.error as Error).message}
        </p>
      )}

      {auditQuery.isLoading ? (
        <div className="space-y-2">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : (
        <div className="overflow-hidden rounded-xl border border-border bg-card">
          <table className="w-full text-sm">
            <thead className="bg-muted/60 text-left text-xs uppercase tracking-wide text-muted-foreground">
              <tr>
                <th className="px-3 py-2 font-medium">Time</th>
                <th className="px-3 py-2 font-medium">User</th>
                <th className="px-3 py-2 font-medium">Action</th>
                <th className="hidden px-3 py-2 font-medium md:table-cell">Detail</th>
                <th className="hidden px-3 py-2 font-medium lg:table-cell">IP</th>
              </tr>
            </thead>
            <tbody>
              {data?.entries.map((entry) => (
                <tr key={`${entry.time}-${entry.action}-${entry.detail}`} className="border-t border-border hover:bg-muted/40">
                  <td className="whitespace-nowrap px-3 py-2 text-muted-foreground">
                    {formatDate(entry.time)}
                  </td>
                  <td className="px-3 py-2">{entry.user}</td>
                  <td className="px-3 py-2 font-mono text-xs">{entry.action}</td>
                  <td className="hidden max-w-72 truncate px-3 py-2 text-muted-foreground md:table-cell">
                    {entry.detail}
                  </td>
                  <td className="hidden px-3 py-2 text-muted-foreground lg:table-cell">{entry.ip}</td>
                </tr>
              ))}
              {data && data.entries.length === 0 && (
                <tr>
                  <td colSpan={5} className="px-4 py-10 text-center text-sm text-muted-foreground">
                    No activity recorded yet.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}

      <div className="flex gap-2">
        <Button variant="outline" disabled={page <= 1} onClick={() => go(page - 1)}>
          ← Previous
        </Button>
        <Button variant="outline" disabled={!data || page >= data.pages} onClick={() => go(page + 1)}>
          Next →
        </Button>
      </div>
    </div>
  );
}
