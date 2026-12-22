import type { KeyboardEvent } from "react";
import { isTv } from "@/tv/flag";

// A menu whose sections stand side by side as columns, each marked with
// `data-column`, as Audio & Subtitles shows its choices.

/** A column's chosen row. */
const chosenIn = (rows: readonly HTMLElement[]) =>
  rows.find((row) => row.getAttribute("role") === "menuitemradio" && row.getAttribute("aria-checked") === "true");

/**
 * Scrolls each scrolling column to its chosen row as the menu opens. A
 * menu opened from the keyboard or a remote focuses its first row, and
 * focus goes on to the first row chosen instead. On TV focus always goes
 * there, as a remote has no pointer to choose with, also when the menu gets
 * it late, once the page's transitions end.
 */
export function openAtChosen(menu: HTMLElement | null) {
  if (!menu) return;
  const focusChosen = () => chosenIn([...menu.querySelectorAll<HTMLElement>('[role="menuitemradio"]')])?.focus();
  requestAnimationFrame(() => {
    for (const column of menu.querySelectorAll<HTMLElement>("section")) {
      const chosen = column.querySelector<HTMLElement>('[aria-checked="true"]');
      if (!chosen || column.scrollHeight <= column.clientHeight) continue;
      column.scrollTop = chosen.offsetTop - (column.clientHeight - chosen.offsetHeight) / 2;
    }
    const focused = document.activeElement;
    if (focused === menu ? isTv : menu.contains(focused)) focusChosen();
    else if (isTv) menu.addEventListener("focus", () => requestAnimationFrame(focusChosen), { once: true });
  });
}

/**
 * The arrows in the columns while they're side by side: Up and Down move
 * within the focused row's column and stop at its ends, and Left and Right
 * go to the next column's chosen row, or its first. Stacked, the menu's own
 * arrows go through them as one list.
 */
export function moveInColumns(e: KeyboardEvent<HTMLElement>) {
  const vertical = e.key === "ArrowUp" || e.key === "ArrowDown";
  if (!vertical && e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
  const row = e.target instanceof Element ? e.target.closest<HTMLElement>('[role^="menuitem"]') : null;
  const name = row?.closest<HTMLElement>("[data-column]")?.dataset.column;
  if (!row || !name) return;
  const columns = new Map<string, HTMLElement[]>();
  for (const el of e.currentTarget.querySelectorAll<HTMLElement>('[role^="menuitem"]:not([aria-disabled="true"])')) {
    const column = el.closest<HTMLElement>("[data-column]")?.dataset.column;
    if (column) columns.set(column, [...(columns.get(column) ?? []), el]);
  }
  const lefts = [...columns].map(([column, rows]) => ({
    column,
    rows,
    left: rows[0]?.getBoundingClientRect().left ?? 0,
  }));
  const here = row.getBoundingClientRect().left;
  if (!lefts.some(({ left }) => Math.abs(left - here) >= 1)) return;
  e.preventDefault();
  e.stopPropagation();
  if (vertical) {
    const own = columns.get(name) ?? [];
    own[own.indexOf(row) + (e.key === "ArrowUp" ? -1 : 1)]?.focus();
    return;
  }
  const at = lefts.findIndex(({ column }) => column === name);
  const next = lefts[at + (e.key === "ArrowRight" ? 1 : -1)]?.rows;
  if (next) (chosenIn(next) ?? next[0])?.focus();
}
