import type { ReactNode } from "react";
import { DropIndicator, GridList, GridListItem, Button as RacButton, useDragAndDrop } from "react-aria-components";
import { Icon } from "@/components/Icon";
import { settingsCardClass } from "@/components/SettingsLayout";

/** A finished drag: the whole new order, the items moved, and the ID now just before them (undefined at the start). */
type ReorderChange<T> = { next: T[]; moving: T[]; afterId: string | undefined };

type Props<T extends { id: string }> = {
  items: readonly T[];
  /** An item's name, for screen readers and the drag's text. */
  textValue: (item: T) => string;
  onReorder: (change: ReorderChange<T>) => void;
  "aria-label": string;
  part: string;
  itemClassName: string;
  /** A row's content, given its item and name; it includes a DragHandle. */
  children: (item: T, text: string) => ReactNode;
};

/**
 * Rows to put in order, as a settings card. Drag a row by its handle;
 * dragging works from the keyboard too. Press Enter on the handle, use the
 * arrows, then press Enter to drop.
 */
export function ReorderList<T extends { id: string }>({
  items,
  textValue,
  onReorder,
  "aria-label": ariaLabel,
  part,
  itemClassName,
  children,
}: Props<T>) {
  const { dragAndDropHooks } = useDragAndDrop({
    getItems: (keys) =>
      [...keys].map((key) => {
        const item = items.find((i) => i.id === key);
        return { "text/plain": item ? textValue(item) : "" };
      }),
    onReorder: ({ keys, target }) => {
      const moving = items.filter((i) => keys.has(i.id));
      const rest = items.filter((i) => !keys.has(i.id));
      const at = rest.findIndex((i) => i.id === target.key) + (target.dropPosition === "after" ? 1 : 0);
      onReorder({ next: [...rest.slice(0, at), ...moving, ...rest.slice(at)], moving, afterId: rest[at - 1]?.id });
    },
    renderDropIndicator: (target) => (
      <DropIndicator
        target={target}
        className={({ isDropTarget }) => (isDropTarget ? "h-0.5 rounded-full bg-accent" : "")}
      />
    ),
  });
  return (
    <GridList
      data-part={part}
      aria-label={ariaLabel}
      items={items}
      dependencies={[items]}
      dragAndDropHooks={dragAndDropHooks}
      className={settingsCardClass}
    >
      {(item) => {
        const text = textValue(item);
        return (
          <GridListItem id={item.id} textValue={text} className={itemClassName}>
            {children(item, text)}
          </GridListItem>
        );
      }}
    </GridList>
  );
}

/** The handle a ReorderList row is dragged by. */
export function DragHandle({ className = "size-8" }: { className?: string }) {
  return (
    <RacButton
      slot="drag"
      className={`flex shrink-0 cursor-grab items-center justify-center rounded-md text-text-muted hover:bg-surface-hover hover:text-text ${className}`}
    >
      <Icon name="grip" className="size-4" />
    </RacButton>
  );
}
