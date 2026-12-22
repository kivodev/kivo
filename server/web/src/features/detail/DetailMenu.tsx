import { useLingui } from "@lingui/react/macro";
import { lazy, type ReactElement, Suspense, useState } from "react";
import type { WorkDetail } from "@/api/schemas";
import { useIsAdmin } from "@/api/users";
import { Icon } from "@/components/Icon";
import { Menu, MenuItem } from "@/components/Menu";
import { AddToListDialog } from "@/features/lists/AddToListDialog";
import { isTv } from "@/tv/flag";
import { TvFocusable } from "@/tv/focus";
import { DetailAction } from "./DetailAction";

// The item admin menu is in its own chunk, loaded for admins only, and not
// in the TV build at all. The flag is read directly rather than isTv: the
// bundler keeps an import that an imported constant guards.
const ItemAdminMenu =
  import.meta.env.VITE_KIVO_TV === "1"
    ? undefined
    : lazy(() => import("@/features/admin/ItemAdminMenu").then((m) => ({ default: m.ItemAdminMenu })));

/** The season a series' page has open, and marking it watched or unwatched. */
export type SeasonMark = { title: string; played: boolean; toggle: () => void };

/**
 * The detail page's ⋯ menu. It has Restart, for a page whose button is
 * Resume, marking a series' open season watched, Add to List, except on TV, Go to series
 * for an episode, and Go to library. For admins it then has the item admin
 * menu, except on TV, where Fix match and the rest are web-only.
 */
export function DetailMenu({
  work,
  onRestart,
  season,
}: {
  work: WorkDetail;
  onRestart?: () => void;
  season?: SeasonMark;
}) {
  const { t } = useLingui();
  const isAdmin = useIsAdmin();
  const libraryId = work.libraryId;
  const seriesId = work.episode?.seriesId;
  const [choosingLists, setChoosingLists] = useState(false);
  const items: ReactElement[] = [];
  if (onRestart) {
    items.push(
      <MenuItem key="restart" onAction={onRestart}>
        {t`Restart`}
      </MenuItem>,
    );
  }
  if (season) {
    items.push(
      <MenuItem key="season" onAction={season.toggle}>
        {season.played ? t`Mark ${season.title} as unwatched` : t`Mark ${season.title} as watched`}
      </MenuItem>,
    );
  }
  if (!isTv) {
    items.push(
      <MenuItem key="add-to-list" onAction={() => setChoosingLists(true)}>
        {t`Add to List`}
      </MenuItem>,
    );
  }
  if (seriesId) {
    items.push(
      <MenuItem
        key="series"
        href={{ to: "/works/$workId", params: { workId: seriesId }, search: { season: work.episode?.seasonId } }}
      >
        {t`Go to series`}
      </MenuItem>,
    );
  }
  if (libraryId) {
    items.push(
      <MenuItem key="library" href={{ to: "/libraries/$libraryId", params: { libraryId } }}>
        {t`Go to library`}
      </MenuItem>,
    );
  }
  const dialog = choosingLists && (
    <AddToListDialog workId={work.id} title={work.title} onClose={() => setChoosingLists(false)} />
  );
  const trigger = (
    <TvFocusable focusKey="more">
      <DetailAction aria-label={t`More actions for ${work.title}`}>
        <Icon name="more" />
        {t`More`}
      </DetailAction>
    </TvFocusable>
  );
  if (isAdmin && ItemAdminMenu) {
    return (
      <>
        <Suspense fallback={null}>
          <ItemAdminMenu work={work} trigger={trigger}>
            {items}
          </ItemAdminMenu>
        </Suspense>
        {dialog}
      </>
    );
  }
  if (items.length === 0) return null;
  return (
    <span data-part="item-menu">
      <Menu trigger={trigger}>{items}</Menu>
      {dialog}
    </span>
  );
}
