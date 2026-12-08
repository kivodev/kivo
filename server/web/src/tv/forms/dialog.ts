// What a dialog does on TV: Back closes it, and focus returns to what opened it.

import { useEffect, useState } from "react";
import { useTvBack } from "@/tv/back";
import { isTv } from "@/tv/flag";
import { currentTvFocus, focusTv } from "@/tv/spatial";

/**
 * Closes the dialog on Back while it's open, and puts focus back where it
 * was when it closes. Call it from the dialog's own component, so it
 * captures focus before the dialog's buttons take it. `isOpen` is whether
 * the dialog is open at all: focus to return to is taken as it goes from
 * closed to open, and never again while it stays open. `handlesBack` is
 * false while something above it, such as a confirmation it opened, has
 * Back.
 */
export function useTvDialog(isOpen: boolean, close: () => void, handlesBack = true) {
  const [returnTo, setReturnTo] = useState<string>();
  const [wasOpen, setWasOpen] = useState(false);
  if (isOpen !== wasOpen) {
    setWasOpen(isOpen);
    setReturnTo(isOpen && isTv ? currentTvFocus() : undefined);
  }
  useTvBack(() => {
    close();
    return true;
  }, isOpen && handlesBack);
  useEffect(() => {
    if (!isOpen || returnTo === undefined) return;
    return () => focusTv(returnTo);
  }, [isOpen, returnTo]);
}
