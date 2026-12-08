import { type ReactNode, useEffect } from "react";
import { Button as AriaButton } from "react-aria-components";
import { useTvFocusable } from "@/tv/focus";
import { focusTv } from "@/tv/spatial";
import { buttonClass } from "./Button";

type ButtonProps = {
  focusKey: string;
  onPress: () => void;
  /** The safe choice, which takes focus as the dialog opens. */
  autoFocus?: boolean;
  tone?: "default" | "danger";
  children: ReactNode;
};

/** A dialog's button on TV, large, which turns white and grows with focus. */
export function TvDialogButton({ focusKey, onPress, autoFocus = false, tone = "default", children }: ButtonProps) {
  const { ref, attributes } = useTvFocusable<HTMLButtonElement>({ focusKey });
  useEffect(() => {
    if (autoFocus) focusTv(focusKey);
  }, [autoFocus, focusKey]);
  return (
    <AriaButton
      ref={ref}
      {...attributes}
      data-tv-focus="button"
      data-tv-face=""
      onPress={onPress}
      className={`${buttonClass(tone === "danger" ? "danger" : "secondary")} h-auto px-8 py-3 text-base`}
    >
      {children}
    </AriaButton>
  );
}
