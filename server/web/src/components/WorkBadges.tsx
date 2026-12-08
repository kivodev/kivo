import { Trans } from "@lingui/react/macro";
import type { WorkKind, WorkSummary } from "@/api/schemas";
import type { ArtworkShape } from "./Artwork";
import { Icon } from "./Icon";

export type WorkStatus = "identifying" | "unmatched";

/** The card's single status badge, if any. Identifying takes precedence over unmatched. */
export function cardStatus(work: WorkSummary): WorkStatus | undefined {
  if (work.matchState === "identifying") return "identifying";
  if (work.matchState === "unmatched") return "unmatched";
  return undefined;
}

/**
 * The status badge. It sits bottom-left, or bottom-right on a landscape
 * card or on a card with an episode code, because the code sits
 * bottom-left.
 */
export function StatusBadge({ status, right }: { status: WorkStatus; right: boolean }) {
  return (
    <span
      data-part="badge"
      data-status={status}
      className={`absolute bottom-2 rounded-sm bg-badge px-1.5 py-0.5 text-xs font-semibold tracking-wide text-on-badge uppercase ${right ? "right-2" : "left-2"}`}
    >
      {status === "identifying" && <Trans>Identifying</Trans>}
      {status === "unmatched" && <Trans>Unmatched</Trans>}
    </span>
  );
}

/** The top-right corner, with a played check or a series' unplayed episode count. */
export function Corner({ work }: { work: WorkSummary }) {
  const unplayed = work.series?.unplayedCount ?? work.season?.unplayedCount;
  if (unplayed !== undefined && unplayed > 0) {
    return (
      <span className="absolute top-2 right-2 min-w-6 rounded-full bg-accent px-1.5 text-center text-xs leading-6 font-bold text-on-accent">
        {unplayed}
      </span>
    );
  }
  if (!work.userState?.played) return null;
  return (
    <span className="absolute top-2 right-2 flex size-6 items-center justify-center rounded-full bg-accent text-on-accent">
      <Icon name="check" className="size-4" />
    </span>
  );
}

/**
 * A card's shape on a row or grid of mixed kinds. An episode uses its
 * series' poster. Other videos are landscape, and books are square.
 */
export function workShape(kind: WorkKind): ArtworkShape {
  switch (kind) {
    case "video":
    case "extra":
      return "landscape";
    case "book":
      return "square";
    default:
      return "poster";
  }
}

/** A short mark on a card's artwork, at its bottom left. */
export const markClass =
  "absolute bottom-2 left-2 rounded-sm bg-badge px-1.5 py-0.5 text-xs font-semibold text-on-badge";
