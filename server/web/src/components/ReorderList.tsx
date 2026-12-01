import type { ReactNode } from "react";
import { DropIndicator, GridList, GridListItem, Button as RacButton, useDragAndDrop } from "react-aria-components";
import { Icon } from "@/components/Icon";
import { settingsCardClass } from "@/components/SettingsLayout";

type ReorderChange<T> = {
  /** The items in their new order. */
  next: T[];
  /** The moved items, in their relative order. */
  moving: T[];
  /** The ID of the item directly before the moved items, or undefined if moved to the start. */
  afterId: string | undefined;
};

type Props<T extends { id: string }> = {
  items: readonly T[];
  textValue: (item: T) => string;
  onReorder: (change: ReorderChange<T>) => void;
  "aria-label": string;
  part?: string;
  className?: string;
  itemClassName?: string;
  children: (item: T, text: string) => ReactNode;
};

const defaultItemClass =
  "flex items-center gap-3 px-2 py-1.5 outline-none data-dragging:opacity-50 data-focus-visible:bg-surface-hover";

/**
 * A reorderable settings list backed by React Aria's GridList and drag-and-drop.
 * Dragging works from the keyboard too: press Enter on a row's handle, move
 * with the arrows, then press Enter to drop.
 */
export function ReorderList<T extends { id: string }>({
  items,
  textValue,
  onReorder,
  "aria-label": ariaLabel,
  part,
  className = settingsCardClass,
  itemClassName = defaultItemClass,
  children,
}: Props<T>) {
  const { dragAndDropHooks } = useDragAndDrop({
    getItems: (keys) =>
      [...keys].map((key) => {
        const item = items.find((i) => i.id === key);
        return { "text/plain": item ? textValue(item) : String(key) };
      }),
    onReorder: ({ keys, target }) => {
      const moving = items.filter((i) => keys.has(i.id));
      const rest = items.filter((i) => !keys.has(i.id));
      const at = rest.findIndex((i) => i.id === target.key) + (target.dropPosition === "after" ? 1 : 0);
      const next = [...rest.slice(0, at), ...moving, ...rest.slice(at)];
      onReorder({ next, moving, afterId: rest[at - 1]?.id });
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
      className={className}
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

/** A row's drag handle inside a ReorderList. */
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
