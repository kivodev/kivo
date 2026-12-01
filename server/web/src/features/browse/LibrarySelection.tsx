import { Plural, Trans, useLingui } from "@lingui/react/macro";
import { Link } from "@tanstack/react-router";
import { Checkbox } from "react-aria-components";
import type { WorkSummary } from "@/api/schemas";
import { Artwork, cardDensity } from "@/components/Artwork";
import { Button } from "@/components/Button";
import { Icon } from "@/components/Icon";
import { formatCommunityRating, formatRuntime } from "@/i18n/format";

// The library's selection bar and selectable cards, and the row of its list layout.

/** Select, then Edit for the books chosen, or Cancel. */
export function SelectionBar({
  selected,
  onStart,
  onEdit,
  onCancel,
}: {
  selected: Set<string> | undefined;
  onStart: () => void;
  onEdit: () => void;
  onCancel: () => void;
}) {
  if (selected === undefined) {
    return (
      <Button size="sm" onPress={onStart}>
        <Trans>Select</Trans>
      </Button>
    );
  }
  const count = selected.size;
  return (
    <>
      <Button size="sm" variant="primary" isDisabled={count === 0} onPress={onEdit}>
        <Plural value={count} one="Edit # book" other="Edit # books" />
      </Button>
      <Button size="sm" variant="ghost" onPress={onCancel}>
        <Trans>Cancel</Trans>
      </Button>
    </>
  );
}

/** A book's card while selecting. Its cover and title toggle the selection. */
export function SelectableCard({
  work,
  width,
  isSelected,
  onChange,
}: {
  work: WorkSummary;
  width: number;
  isSelected: boolean;
  onChange: (on: boolean) => void;
}) {
  return (
    <Checkbox
      isSelected={isSelected}
      onChange={onChange}
      data-part="card"
      data-kind={work.kind}
      className="group relative flex min-w-0 cursor-pointer flex-col gap-2 rounded-md"
    >
      <div className="relative">
        <Artwork
          image={work.images.poster}
          title={work.title}
          shape="square"
          width={width}
          density={cardDensity}
          part="cover"
          className="shadow-card group-data-selected:outline-4 group-data-selected:outline-accent"
        />
        <span className="absolute top-2 left-2 flex size-6 items-center justify-center rounded-full border-2 border-on-badge bg-scrim text-on-accent group-data-selected:border-accent group-data-selected:bg-accent">
          <Icon name="check" className="size-4 opacity-0 group-data-selected:opacity-100" />
        </span>
      </div>
      <div className="min-w-0 px-0.5">
        <div className="truncate text-sm font-semibold text-text">{work.title}</div>
        <div className="truncate text-sm text-text-muted">{work.book?.authors[0]?.name}</div>
      </div>
    </Checkbox>
  );
}

/**
 * The list view's row. Its columns are year, runtime, content rating,
 * rating, added date and played state. On a narrow screen it shows only
 * the title, year and played state.
 */
export function ListRow({ work }: { work: WorkSummary }) {
  const { i18n } = useLingui();
  return (
    <Link
      to="/works/$workId"
      params={{ workId: work.id }}
      data-part="list-row"
      className="grid h-(--layout-list-row-height) grid-cols-5 items-center gap-4 border-b border-border px-2 text-sm hover:bg-surface-hover md:grid-cols-8"
    >
      <span className="col-span-3 truncate font-semibold md:col-span-2">{work.title}</span>
      <span className="text-text-muted">{work.year}</span>
      <span className="text-text-muted max-md:hidden">{work.durationMs ? formatRuntime(work.durationMs) : ""}</span>
      <span className="text-text-muted max-md:hidden">{work.contentRating}</span>
      <span className="text-text-muted max-md:hidden">
        {work.communityRating !== undefined ? `★ ${formatCommunityRating(work.communityRating)}` : ""}
      </span>
      <span className="truncate text-text-muted max-md:hidden">
        {work.addedAt ? i18n.date(work.addedAt, { dateStyle: "medium" }) : ""}
      </span>
      <span className="text-right text-text-muted">
        {work.userState?.played ? <Icon name="check" className="ml-auto size-4 text-accent" /> : null}
      </span>
    </Link>
  );
}
