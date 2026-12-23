import type { ComponentProps } from "react";
import { Button } from "@/components/Button";
import { Tooltip } from "@/components/Tooltip";
import { isTv } from "@/tv/flag";

type Props = Omit<ComponentProps<typeof Button>, "size" | "variant" | "className" | "aria-label"> & {
  /** What it does, its accessible name. */
  label: string;
  /** What the pointer shows, when it's shorter than the label. */
  tip?: string;
};

/** One of the round icons beside a detail page's Play. */
export function DetailAction({ label, tip = label, ...props }: Props) {
  return (
    <Tooltip label={tip} isDisabled={isTv}>
      <Button {...props} aria-label={label} variant="ghost" size="custom" className="size-11 bg-text/12" />
    </Tooltip>
  );
}
