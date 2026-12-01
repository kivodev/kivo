import { useLingui } from "@lingui/react/macro";
import { Checkbox } from "react-aria-components";
import type { Library } from "@/api/schemas";
import { CheckBox } from "@/components/CheckBox";
import { LibraryKindIcon } from "@/components/LibraryKindIcon";
import { DragHandle, ReorderList } from "@/components/ReorderList";
import { SettingsRow, settingsCardClass } from "@/components/SettingsLayout";
import { Switch } from "@/components/Switch";

type Props = {
  libraries: Library[];
  onChange: (libraries: Library[]) => void;
};

/**
 * Your libraries in your order, as a settings card. Tick the ones to pin,
 * which the sidebar shows, and drag a library by its handle to
 * reorder them. Dragging works from the keyboard and a TV remote too.
 * Press Enter on the handle, use the arrows, then press Enter to drop.
 */
export function LibraryOrder({ libraries, onChange }: Props) {
  const { t } = useLingui();
  return (
    <ReorderList
      part="library-order"
      aria-label={t`Libraries`}
      items={libraries}
      textValue={(library) => library.name}
      onReorder={({ next }) => onChange(next)}
      itemClassName="flex items-center gap-1 px-2 py-1.5 outline-none data-dragging:opacity-50 data-focus-visible:bg-surface-hover"
    >
      {(library, name) => (
        <>
          <DragHandle />
          <Checkbox
            isSelected={library.pinned}
            onChange={(pinned) => onChange(libraries.map((l) => (l.id === library.id ? { ...l, pinned } : l)))}
            aria-label={t`Pinned: ${name}`}
            className="group flex min-w-0 flex-1 cursor-pointer items-center gap-3 px-1 py-1 text-text"
          >
            <CheckBox />
            <LibraryKindIcon kind={library.kind} className="size-5 shrink-0 text-text-muted" />
            <span className="truncate font-medium">{name}</span>
          </Checkbox>
        </>
      )}
    </ReorderList>
  );
}

/**
 * Your libraries as a switch each, for TV: whether each is pinned, which
 * the rail shows. Putting them in order is for the web, since
 * dragging needs a pointer.
 */
export function LibraryPins({ libraries, onChange }: Props) {
  const { t } = useLingui();
  return (
    <div data-part="library-pins" className={settingsCardClass}>
      {libraries.map((library) => (
        <SettingsRow key={library.id} label={library.name}>
          <Switch
            aria-label={t`Pinned: ${library.name}`}
            isSelected={library.pinned}
            onChange={(pinned) => onChange(libraries.map((l) => (l.id === library.id ? { ...l, pinned } : l)))}
          />
        </SettingsRow>
      ))}
    </div>
  );
}
