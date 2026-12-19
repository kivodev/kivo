import { Trans, useLingui } from "@lingui/react/macro";
import { useSuspenseQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { Button as AriaButton, Header, MenuSection } from "react-aria-components";
import { libraryQueries } from "@/api/libraries";
import type { Library } from "@/api/schemas";
import { buttonClass } from "@/components/Button";
import { Icon } from "@/components/Icon";
import { LibraryKindIcon } from "@/components/LibraryKindIcon";
import { Menu, MenuItem } from "@/components/Menu";
import { usePhoneLayout } from "@/components/phoneLayout";
import { isTv } from "@/tv/flag";

/** Lists' key in the menu, which no library ID can be. */
export const listsKey = "lists";

type Props = {
  /** The page's title on the button. */
  title: string;
  /** The open library's ID, or listsKey. */
  current: string;
};

/** Switch libraries from the title. Sections stay inside the current library. */
export function LibrarySwitcher({ title, current }: Props) {
  const { t } = useLingui();
  const phone = usePhoneLayout();
  const libraries = useSuspenseQuery(libraryQueries.list()).data.items;
  const pinned = libraries.filter((l) => l.pinned || (phone && l.id === current));
  const others = libraries.filter((l) => !l.pinned);
  const check = (id: string) => id === current && <Icon name="check" className="size-4 text-accent" />;
  const item = (l: Library) => (
    <MenuItem
      key={l.id}
      id={l.id}
      textValue={l.name}
      href={{ to: "/libraries/$libraryId", params: { libraryId: l.id } }}
    >
      <LibraryKindIcon kind={l.kind} className="size-4" />
      <span className="flex-1">{l.name}</span>
      {check(l.id)}
    </MenuItem>
  );
  const section = "mt-1 border-t border-border pt-1";
  // The TV's rail lists Lists and the libraries, so the title is the title alone.
  if (isTv) return <h1 className="min-w-0 flex-1 truncate text-2xl font-semibold">{title}</h1>;
  return (
    <div className="flex min-w-0 flex-1 items-center gap-1">
      {phone && (
        <Link to="/libraries" aria-label={t`Libraries`} className={`-ml-3 ${buttonClass("ghost", "icon")}`}>
          <Icon name="chevronLeft" />
        </Link>
      )}
      <h1 className="min-w-0 flex-1 truncate text-2xl font-semibold">
        {phone && current === listsKey ? (
          title
        ) : (
          <Menu
            trigger={
              <AriaButton
                data-part="library-switcher"
                className="inline-flex max-w-full cursor-pointer items-center gap-1 rounded-md touch-target hover:bg-surface-hover"
              >
                <span className="truncate">{title}</span>
                <Icon name="chevronDown" className="size-5 shrink-0 text-text-muted" />
              </AriaButton>
            }
          >
            {!phone && (
              <MenuSection aria-label={t`Lists`}>
                <MenuItem id={listsKey} textValue={t`Lists`} href={{ to: "/lists" }}>
                  <Icon name="list" className="size-4" />
                  <span className="flex-1">
                    <Trans>Lists</Trans>
                  </span>
                  {check(listsKey)}
                </MenuItem>
              </MenuSection>
            )}
            {pinned.length > 0 && (
              <MenuSection aria-label={t`Pinned libraries`} className={phone ? undefined : section}>
                {pinned.map(item)}
              </MenuSection>
            )}
            {phone ? (
              <MenuSection className={section}>
                <MenuItem id="all" textValue={t`All Libraries`} href={{ to: "/libraries" }}>
                  <Icon name="grid" className="size-4" />
                  <Trans>All Libraries</Trans>
                </MenuItem>
              </MenuSection>
            ) : (
              others.length > 0 && (
                <MenuSection className={section}>
                  <Header className="px-3 py-1.5 text-xs font-semibold text-text-muted">
                    <Trans>More libraries</Trans>
                  </Header>
                  {others.map(item)}
                </MenuSection>
              )
            )}
          </Menu>
        )}
      </h1>
    </div>
  );
}
