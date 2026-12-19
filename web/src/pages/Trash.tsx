import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { RotateCcw, Trash2 } from "lucide-react";
import { toast } from "sonner";
import { emptyTrash, listTrash, purgeTrash, restoreTrash, type TrashItem } from "@/lib/api";
import { formatBytes, formatDate } from "@/lib/utils";
import { PageHeader } from "@/components/PageHeader";
import { Button } from "@/components/ui/button";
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
import { Skeleton } from "@/components/ui/skeleton";

export default function Trash() {
  const queryClient = useQueryClient();
  const [emptyOpen, setEmptyOpen] = useState(false);
  const [purgeTarget, setPurgeTarget] = useState<TrashItem | null>(null);

  const trashQuery = useQuery({ queryKey: ["trash"], queryFn: listTrash });
  const items = trashQuery.data?.items ?? [];

  const run = async (action: Promise<{ notice: string }>) => {
    try {
      const result = await action;
      toast.success(result.notice);
      void queryClient.invalidateQueries({ queryKey: ["trash"] });
    } catch (err) {
      toast.error(err instanceof Error ? err.message : "Operation failed.");
    }
  };

  return (
    <div className="mx-auto max-w-5xl space-y-4">
      <PageHeader
        title="Trash"
        actions={
          <Button variant="destructive" disabled={items.length === 0} onClick={() => setEmptyOpen(true)}>
            <Trash2 /> Empty trash
          </Button>
        }
      />

      {trashQuery.isError && (
        <p className="rounded-lg border border-destructive/30 bg-destructive/10 px-3 py-2 text-sm text-destructive">
          {(trashQuery.error as Error).message}
        </p>
      )}

      {trashQuery.isLoading ? (
        <div className="space-y-2">
          <Skeleton className="h-10 w-full" />
          <Skeleton className="h-10 w-full" />
        </div>
      ) : (
        <div className="overflow-hidden rounded-xl border border-border bg-card">
          <table className="w-full text-sm">
            <thead className="bg-muted/60 text-left text-xs uppercase tracking-wide text-muted-foreground">
              <tr>
                <th className="px-3 py-2 font-medium">Item</th>
                <th className="hidden px-3 py-2 font-medium sm:table-cell">Size</th>
                <th className="hidden px-3 py-2 font-medium md:table-cell">Deleted</th>
                <th className="hidden px-3 py-2 font-medium md:table-cell">By</th>
                <th className="px-3 py-2" />
              </tr>
            </thead>
            <tbody>
              {items.map((item) => (
                <tr key={item.id} className="border-t border-border hover:bg-muted/40">
                  <td className="px-3 py-2 font-medium">{item.originalKey}</td>
                  <td className="hidden px-3 py-2 text-muted-foreground sm:table-cell">
                    {formatBytes(item.size)}
                  </td>
                  <td className="hidden px-3 py-2 text-muted-foreground md:table-cell">
                    {formatDate(item.deletedAt)}
                  </td>
                  <td className="hidden px-3 py-2 text-muted-foreground md:table-cell">
                    {item.deletedBy}
                  </td>
                  <td className="px-3 py-2">
                    <div className="flex justify-end gap-2">
                      <Button size="sm" variant="outline" onClick={() => void run(restoreTrash(item.id))}>
                        <RotateCcw /> Restore
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        className="text-destructive"
                        onClick={() => setPurgeTarget(item)}
                      >
                        Delete
                      </Button>
                    </div>
                  </td>
                </tr>
              ))}
              {items.length === 0 && (
                <tr>
                  <td colSpan={5} className="px-4 py-10 text-center text-sm text-muted-foreground">
                    Trash is empty.
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      )}

      <AlertDialog open={emptyOpen} onOpenChange={setEmptyOpen}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Empty the entire trash?</AlertDialogTitle>
            <AlertDialogDescription>
              All {items.length} item(s) will be permanently deleted. This cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                setEmptyOpen(false);
                void run(emptyTrash());
              }}
            >
              Empty trash
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      <AlertDialog open={purgeTarget !== null} onOpenChange={(open) => !open && setPurgeTarget(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Permanently delete this item?</AlertDialogTitle>
            <AlertDialogDescription>
              {purgeTarget?.originalKey} will be deleted forever. This cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={() => {
                const target = purgeTarget;
                setPurgeTarget(null);
                if (target) void run(purgeTrash(target.id));
              }}
            >
              Delete permanently
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
