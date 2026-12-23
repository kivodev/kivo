import type { ComponentProps, ReactElement, ReactNode } from "react";
import { Tooltip as AriaTooltip, TooltipTrigger } from "react-aria-components";

type Props = Pick<ComponentProps<typeof AriaTooltip>, "placement" | "offset"> & {
  label: ReactNode;
  isDisabled?: boolean;
  /** The control it names, which can take focus. */
  children: ReactElement;
};

/** Names a control that shows only an icon, when the pointer rests on it or the keyboard focuses it. */
export function Tooltip({ label, isDisabled, children, placement = "top", offset = 6 }: Props) {
  return (
    <TooltipTrigger isDisabled={isDisabled} delay={500}>
      {children}
      <AriaTooltip
        placement={placement}
        offset={offset}
        className="rounded-md border border-border bg-surface-raised px-2 py-1 text-sm font-medium text-text shadow-overlay"
      >
        {label}
      </AriaTooltip>
    </TooltipTrigger>
  );
}
