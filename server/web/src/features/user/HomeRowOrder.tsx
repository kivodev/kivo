import { useLingui } from "@lingui/react/macro";
import type { HomeRowInfo } from "@/api/schemas";
import { Button } from "@/components/Button";
import { Icon } from "@/components/Icon";
import { DragHandle, ReorderList } from "@/components/ReorderList";
import { SettingsRow, settingsCardClass } from "@/components/SettingsLayout";
import { Switch } from "@/components/Switch";
import { useHomeRowTitle } from "@/features/home/useHomeRowTitle";
import { TvFocusable } from "@/tv/focus";

type Props = {
  rows: HomeRowInfo[];
  onChange: (rows: HomeRowInfo[]) => void;
};

const rowIcons = {
  continueWatching: "play",
  continueListening: "headphones",
  recentlyAdded: "clock",
  list: "list",
} as const;

/** A row's icon: what kind of row it is, a smart list's in the accent. */
function RowIcon({ row }: { row: HomeRowInfo }) {
  return row.list?.kind === "smart" ? (
    <Icon name="sparkle" className="size-5 shrink-0 text-accent" />
  ) : (
    <Icon name={rowIcons[row.kind]} className="size-5 shrink-0 text-text-muted" />
  );
}

/** Switch toggling whether a Home row is shown. */
function ShownSwitch({
  row,
  name,
  rows,
  onChange,
}: {
  row: HomeRowInfo;
  name: string;
  rows: HomeRowInfo[];
  onChange: (rows: HomeRowInfo[]) => void;
}) {
  const { t } = useLingui();
  return (
    <Switch
      aria-label={t`Shown: ${name}`}
      isSelected={row.shown}
      onChange={(shown) => onChange(rows.map((r) => (r.id === row.id ? { ...r, shown } : r)))}
    />
  );
}

/**
 * Home's rows in order, as a settings card, each with a switch to show it.
 * Drag a row by its handle to reorder them; dragging works from the keyboard
 * too. Press Enter on the handle, use the arrows, then press Enter to drop.
 */
export function HomeRowOrder({ rows, onChange }: Props) {
  const { t } = useLingui();
  const title = useHomeRowTitle();
  return (
    <ReorderList
      part="home-row-order"
      aria-label={t`Home rows`}
      items={rows}
      textValue={title}
      onReorder={({ next }) => onChange(next)}
    >
      {(row, name) => (
        <>
          <DragHandle />
          <RowIcon row={row} />
          <span className="flex min-w-0 flex-1 flex-col">
            <span className={`truncate font-medium ${row.shown ? "text-text" : "text-text-muted"}`}>{name}</span>
            {row.broken && <span className="text-xs text-danger">{t`These rules no longer work`}</span>}
          </span>
          <ShownSwitch row={row} name={name} rows={rows} onChange={onChange} />
        </>
      )}
    </ReorderList>
  );
}

/** Home's rows for TV: Move up and Move down for each, and OK on its switch to show it. */
export function HomeRowsTv({ rows, onChange }: Props) {
  const { t } = useLingui();
  const title = useHomeRowTitle();
  const move = (index: number, by: number) => {
    const next = [...rows];
    next.splice(index + by, 0, ...next.splice(index, 1));
    onChange(next);
  };
  return (
    <div data-part="home-rows-tv" className={settingsCardClass}>
      {rows.map((row, index) => {
        const name = title(row);
        return (
          <SettingsRow
            key={row.id}
            {...(row.broken ? { error: t`These rules no longer work` } : {})}
            label={
              <span className="flex items-center gap-3">
                <RowIcon row={row} />
                {name}
              </span>
            }
          >
            <span className="flex items-center gap-2">
              <TvFocusable focusKey={`home-row:${row.id}:up`}>
                <Button
                  size="sm"
                  variant="ghost"
                  isDisabled={index === 0}
                  aria-label={t`Move up: ${name}`}
                  onPress={() => move(index, -1)}
                >
                  <Icon name="chevronUp" className="size-4" />
                </Button>
              </TvFocusable>
              <TvFocusable focusKey={`home-row:${row.id}:down`}>
                <Button
                  size="sm"
                  variant="ghost"
                  isDisabled={index === rows.length - 1}
                  aria-label={t`Move down: ${name}`}
                  onPress={() => move(index, 1)}
                >
                  <Icon name="chevronDown" className="size-4" />
                </Button>
              </TvFocusable>
              <ShownSwitch row={row} name={name} rows={rows} onChange={onChange} />
            </span>
          </SettingsRow>
        );
      })}
    </div>
  );
}
