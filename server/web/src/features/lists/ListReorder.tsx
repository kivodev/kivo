import { useLingui } from "@lingui/react/macro";
import { useQuery } from "@tanstack/react-query";
import { useRef, useState } from "react";
import { useMoveWorksInList } from "@/api/lists";
import type { WorkList, WorkSummary } from "@/api/schemas";
import { workQueries } from "@/api/works";
import { Artwork } from "@/components/Artwork";
import { FormError } from "@/components/FormError";
import { LoadError } from "@/components/LoadError";
import { DragHandle, ReorderList } from "@/components/ReorderList";
import { GridSkeleton } from "@/components/Skeleton";
import { labelledTitle } from "@/components/workLabels";

/**
 * A manual list's works in its custom order, as rows: a small poster, the
 * title and year, and a handle to drag the row by. Dragging works from the
 * keyboard too. Press Enter on the handle, use the arrows, then press
 * Enter to drop. A row moves at once and the move is saved behind it; a
 * move that fails goes back.
 */
export function ListReorder({ list }: { list: WorkList }) {
  const { t } = useLingui();
  const read = useQuery(workQueries.listOrder(list.id));
  const move = useMoveWorksInList();
  // The order after the moves being saved, until the list is read again.
  const [moved, setMoved] = useState<WorkSummary[]>();
  const saving = useRef(0);
  const works = moved ?? read.data;
  if (!works) {
    return read.isError ? (
      <LoadError error={read.error} onRetry={() => void read.refetch()} />
    ) : (
      <GridSkeleton rail={false} />
    );
  }
  return (
    <div className="flex max-w-(--layout-settings-width) flex-col gap-3">
      <FormError error={move.error} />
      <ReorderList
        part="list-reorder"
        aria-label={t`Reorder ${list.name}`}
        items={works}
        textValue={labelledTitle}
        onReorder={({ next, moving, afterId }) => {
          setMoved(next);
          saving.current++;
          move.mutate(
            { params: { path: { id: list.id } }, body: { workIds: moving.map((w) => w.id), afterWorkId: afterId } },
            {
              onSettled: (_, error) => {
                if (--saving.current === 0 || error) setMoved(undefined);
              },
            },
          );
        }}
        itemClassName="flex items-center gap-3 py-2 pr-2 pl-3 outline-none first:rounded-t-lg last:rounded-b-lg data-dragging:opacity-50 data-focus-visible:bg-surface-hover"
      >
        {(work, title) => (
          <>
            <span className="w-10 shrink-0">
              {work.images.poster ? (
                <Artwork image={work.images.poster} title={title} shape="poster" width={40} />
              ) : (
                // A tile this small has no room for the title a missing poster shows.
                <span className="block aspect-poster rounded-md bg-placeholder" />
              )}
            </span>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="truncate font-medium text-text">{title}</span>
              {work.year !== undefined && <span className="text-sm text-text-muted">{work.year}</span>}
            </span>
            <DragHandle className="size-10" />
          </>
        )}
      </ReorderList>
    </div>
  );
}
