import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { Copy, Link2 } from "lucide-react";
import { toast } from "sonner";
import { listShares, revokeShare } from "@/lib/api";
import { copyText, formatDate } from "@/lib/utils";
import { PageHeader } from "@/components/PageHeader";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";

export default function Shares() {
  const queryClient = useQueryClient();
  const sharesQuery = useQuery({ queryKey: ["shares"], queryFn: listShares });
  const items = sharesQuery.data?.items ?? [];

  const revoke = async (token: string) => {
    try {
      const result = await revokeShare(token);
      toast.success(result.notice);
      void queryClient.invalidateQueries({ queryKey: ["shares"] });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Failed to revoke link.");
    }
  };

  const copy = async (token: string) => {
    const url = `${window.location.origin}/s/${token}`;
    if (await copyText(url)) toast.success("Link copied.");
    else toast.error("Copy failed.");
  };

  return (
    <div className="mx-auto max-w-5xl space-y-4">
      <PageHeader
        title="Share links"
        description={`${items.length} active`}
        actions={
          <Button asChild variant="outline">
            <Link to="/files">Create from Files</Link>
          </Button>
        }
      />

      {sharesQuery.isError && (
        <p className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
          {(sharesQuery.error as Error).message}
        </p>
      )}

      {sharesQuery.isLoading ? (
        <div className="space-y-2">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : (
        <div className="overflow-hidden rounded-xl border border-border bg-card">
          <table className="w-full text-sm">
            <thead className="bg-muted/60 text-left text-xs uppercase tracking-wide text-muted-foreground">
              <tr>
                <th className="px-3 py-2 font-medium">File</th>
                <th className="hidden px-3 py-2 font-medium md:table-cell">Link</th>
                <th className="hidden px-3 py-2 font-medium sm:table-cell">Valid until</th>
                <th className="hidden px-3 py-2 font-medium lg:table-cell">Created by</th>
                <th className="px-3 py-2" />
              </tr>
            </thead>
            <tbody>
              {items.map((share) => (
                <tr key={share.token} className="border-t border-border hover:bg-muted/40">
                  <td className="px-3 py-2 font-medium">{share.key}</td>
                  <td className="hidden px-3 py-2 font-mono text-xs text-muted-foreground md:table-cell">
                    /s/{share.token}
                  </td>
                  <td className="hidden px-3 py-2 text-muted-foreground sm:table-cell">
                    {formatDate(share.expiresAt)}
                  </td>
                  <td className="hidden px-3 py-2 text-muted-foreground lg:table-cell">
                    {share.createdBy}
                  </td>
                  <td className="px-3 py-2">
                    <div className="flex justify-end gap-2">
                      <Button size="sm" variant="outline" onClick={() => void copy(share.token)}>
                        <Copy /> Copy
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        className="text-destructive"
                        onClick={() => void revoke(share.token)}
                      >
                        Revoke
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
              {items.length === 0 && (
                <tr>
                  <td colSpan={5} className="px-4 py-10 text-center text-sm text-muted-foreground">
                    <Link2 className="mx-auto mb-2 size-5" />
                    No share links yet. Create one from the Files page.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
