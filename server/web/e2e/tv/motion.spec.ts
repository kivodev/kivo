import { expect, type Page, test } from "@playwright/test";
import { back, expectFocus, focusOf, overscan, press, pressUntil } from "./remote";

// How the TV build moves what's on screen: a row's cards glide to the
// focused card over a quarter of a second, on a transform the TV composites
// rather than a scroll it paints again, and the page scrolls smoothly to its
// row, except while a key is held or motion is reduced, when they jump.

const firstCard = /^card:continueWatching:/;

/** The focused card's row: its index on Home, and how many cards it holds. */
const focusedRow = (page: Page) =>
  page.evaluate(() => {
    const row = document.activeElement?.closest('[data-part="row"]');
    const rows = [...document.querySelectorAll('[data-part="row"]')];
    return {
      index: row ? rows.indexOf(row) : -1,
      cards: row?.querySelectorAll("li:not([data-tv-glow-host])").length ?? 0,
    };
  });

/** Moves focus down Home's rows to the first one longer than the screen. */
async function toLongRow(page: Page) {
  await page.goto("/");
  await expectFocus(page, { key: firstCard });
  for (let i = 0; i < 6 && (await focusedRow(page)).cards < 8; i++) {
    await press(page, "ArrowDown");
    await page.waitForTimeout(400);
  }
  expect((await focusedRow(page)).cards).toBeGreaterThanOrEqual(8);
}

type Sample = { t: number; x: number; scroll: number; y: number; held: boolean; taps: number };

/**
 * Presses `key` (or runs `act`) and reads, each frame for `ms`, the focused
 * row's cards' sideways offset, the row's own scroll and the page's, with
 * the frame's time and how many keys had gone down by then.
 */
async function sample(page: Page, act: () => Promise<void>, ms = 450) {
  await page.evaluate((ms) => {
    const w = window as unknown as { __samples: Sample[]; __taps?: number };
    if (w.__taps === undefined) addEventListener("keydown", () => (w.__taps = (w.__taps ?? 0) + 1), true);
    w.__samples = [];
    w.__taps = 0;
    const start = performance.now();
    const read = (t: number) => {
      const row = document.activeElement?.closest('[data-part="row"]');
      const cards = row?.querySelector<HTMLElement>("ul");
      const x = cards ? new DOMMatrixReadOnly(getComputedStyle(cards).transform).m41 : 0;
      let scroll = 0;
      for (let el = cards ?? null; el && el !== row; el = el.parentElement) scroll += el.scrollLeft;
      // Where the page shows: it scrolls at once, and its content eases there on a transform.
      const moved = document.querySelector<HTMLElement>('#main [style*="translateY"]');
      const offset = moved ? new DOMMatrixReadOnly(getComputedStyle(moved).transform).m42 : 0;
      // A glide the compositor hasn't started yet reads as held at its start
      // until the compositor reports it running, a frame late on a slow one.
      const held = moved?.getAnimations().some((a) => a.pending) ?? false;
      w.__samples.push({ t, x, scroll, y: window.scrollY - offset, held, taps: w.__taps ?? 0 });
      if (performance.now() - start < ms) requestAnimationFrame(read);
    };
    requestAnimationFrame(read);
  }, ms);
  await act();
  await page.waitForTimeout(ms + 100);
  return page.evaluate(() => (window as unknown as { __samples: Sample[] }).__samples);
}

/** Whether some sample lies strictly between the first and the last, as a glide's frames do. */
const glided = (values: number[]) => {
  const from = values[0] ?? 0;
  const to = values.at(-1) ?? 0;
  return Math.abs(to - from) > 1 && values.some((v) => Math.abs(v - from) > 1 && Math.abs(v - to) > 1);
};

test("a row glides sideways to a card past its edge, moving its cards rather than scrolling", async ({ page }) => {
  await toLongRow(page);
  // Five Rights reach the last poster showing; the sixth moves the row.
  for (let i = 0; i < 5; i++) await press(page, "ArrowRight");
  await page.waitForTimeout(400);
  const samples = await sample(page, () => press(page, "ArrowRight"));
  const xs = samples.map((s) => s.x);
  expect(xs.at(-1), "the cards moved left by a card").toBeLessThan(-100);
  expect(glided(xs), `frames of the move: ${xs.map(Math.round).join(", ")}`).toBe(true);
  expect(Math.max(...samples.map((s) => s.scroll)), "the row never scrolls").toBe(0);
  // The focused card is wholly on screen once the row stops.
  const box = await page.evaluate(() => {
    const r = document.activeElement?.getBoundingClientRect();
    return r && { left: r.left, right: r.right };
  });
  expect(box?.right).toBeLessThanOrEqual(1920 - (await overscan(page)).x);
});

test("no row's track is kept on a layer of its own, moved or not", async ({ page }) => {
  await toLongRow(page);
  for (let i = 0; i < 7; i++) await press(page, "ArrowRight");
  await page.waitForTimeout(400);
  const hints = await page.evaluate(() =>
    [...document.querySelectorAll('[data-part="row-cards"]')].map((track) => getComputedStyle(track).willChange),
  );
  expect(hints.length).toBeGreaterThan(1);
  expect(new Set(hints)).toEqual(new Set(["auto"]));
});

test("a held key moves the row at once, a frame per repeat", async ({ page }) => {
  await toLongRow(page);
  for (let i = 0; i < 5; i++) await press(page, "ArrowRight");
  await page.waitForTimeout(400);
  // The first keydown of a held key, then repeats past the row's edge.
  await page.keyboard.down("ArrowRight");
  await page.waitForTimeout(400);
  const samples = await sample(page, async () => {
    await page.keyboard.down("ArrowRight");
  });
  await page.keyboard.up("ArrowRight");
  const xs = samples.map((s) => s.x);
  expect(glided(xs), `frames of the move: ${xs.map(Math.round).join(", ")}`).toBe(false);
  expect(xs.at(-1)).toBeLessThan((xs[0] ?? 0) - 100);
});

test("with reduced motion a row moves at once", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await toLongRow(page);
  for (let i = 0; i < 5; i++) await press(page, "ArrowRight");
  await page.waitForTimeout(400);
  const xs = (await sample(page, () => press(page, "ArrowRight"))).map((s) => s.x);
  expect(xs.at(-1)).toBeLessThan(-100);
  expect(glided(xs), `frames of the move: ${xs.map(Math.round).join(", ")}`).toBe(false);
});

test("the page glides down to the next row", async ({ page }) => {
  await page.goto("/");
  await expectFocus(page, { key: firstCard });
  // Down to the first row that isn't on the first screen.
  let ys: number[] = [];
  for (let i = 0; i < 6; i++) {
    ys = (await sample(page, () => press(page, "ArrowDown"))).map((s) => s.y);
    if ((ys.at(-1) ?? 0) > 0) break;
  }
  expect(ys.at(-1)).toBeGreaterThan(0);
  expect(glided(ys), `frames of the scroll: ${ys.map(Math.round).join(", ")}`).toBe(true);
});

test("taps in a library keep the page moving down, never easing to a stop between them", async ({ page }) => {
  await page.goto("/");
  await expectFocus(page, { key: firstCard });
  await pressUntil(page, "ArrowLeft", (f) => f.part === "tv-rail-entry");
  await pressUntil(page, "ArrowDown", (f) => f.name === "Movies");
  await press(page, "Enter");
  await expectFocus(page, { key: /^card:grid:/ });
  // Down to a row past the first screen, so each tap scrolls by a row.
  await press(page, "ArrowDown");
  await page.waitForTimeout(600);
  // Taps faster than a glide ends, each a fresh press rather than a repeat.
  const samples = await sample(
    page,
    async () => {
      for (let i = 0; i < 4; i++) {
        await page.keyboard.press("ArrowDown");
        await page.waitForTimeout(120);
      }
    },
    1100,
  );
  const ys = samples.map((s) => s.y);
  const frames = `frames of the scroll: ${samples.map((s) => `${Math.round(s.y)}${s.held ? "h" : ""}`).join(", ")}`;
  expect(ys.at(-1), frames).toBeGreaterThan(ys[0] ?? 0);
  expect(
    ys.every((y, i) => y >= (ys[i - 1] ?? y) - 1),
    `the page never moves back up: ${frames}`,
  ).toBe(true);
  // The page's speed, in pixels a millisecond, from the i-th frame that shows
  // where it is to the next.
  const shown = samples.filter((s) => !s.held);
  const speed = (i: number) => {
    const a = shown[i];
    const b = shown[i + 1];
    return a && b ? (b.y - a.y) / (b.t - a.t) : Number.NaN;
  };
  // At each tap made while the page is moving, it moves at least as fast
  // just after the tap as just before: the tap re-aims the glide rather than
  // starting a scroll over from rest, as the browser's smooth scroll did.
  // How fast the taps come is up to the machine, so a tap that lands after a
  // glide has ended isn't judged.
  const taps: { before: number; after: number }[] = [];
  for (let n = 1; n <= 4; n++) {
    const next = shown.findIndex((s) => s.taps >= n);
    const before = speed(next - 2);
    if (next >= 2 && before > 0.05) taps.push({ before, after: speed(next) });
  }
  expect(taps.length, `taps while the page moved: ${frames}`).toBeGreaterThanOrEqual(2);
  for (const tap of taps) expect(tap.after, frames).toBeGreaterThanOrEqual(tap.before);
});

test("the rail glides open", async ({ page }) => {
  await page.goto("/");
  await expectFocus(page, { key: firstCard });
  // The rail's animations are read every frame from before the press, so a
  // slow run can't miss them by reading after they've ended.
  await page.evaluate(() => {
    const w = window as unknown as { __rail: number[]; __railOn: boolean };
    w.__rail = [];
    w.__railOn = true;
    const read = () => {
      for (const a of document.getAnimations()) {
        const target = (a.effect as KeyframeEffect | null)?.target;
        if (target?.closest('[data-part="tv-rail"], [data-part="tv-rail-scrim"]')) {
          w.__rail.push(Number(a.effect?.getComputedTiming().duration));
        }
      }
      if (w.__railOn) requestAnimationFrame(read);
    };
    requestAnimationFrame(read);
  });
  await pressUntil(page, "ArrowLeft", (f) => f.part === "tv-rail-entry");
  const running = await page.evaluate(() => {
    const w = window as unknown as { __rail: number[]; __railOn: boolean };
    w.__railOn = false;
    return w.__rail;
  });
  expect(running.length, "the rail and the scrim animate in").toBeGreaterThan(0);
  expect(Math.max(...running)).toBeGreaterThanOrEqual(200);
  expect((await focusOf(page)).part).toBe("tv-rail-entry");
});

type BackFrame = { home: boolean; key?: string; x: number; glow?: number };

test("Back to Home draws the card it opened focused from the first frame, its row moved along and its glow on it", async ({
  page,
}) => {
  await toLongRow(page);
  for (let i = 0; i < 7; i++) await press(page, "ArrowRight");
  await page.waitForTimeout(400);
  const from = (await focusOf(page)).key;
  await press(page, "Enter");
  await expectFocus(page, { key: "play" });
  await page.waitForTimeout(400);
  // Each frame from Back on: what has focus, where its row's cards are and
  // where its row's glow shows.
  await page.evaluate(() => {
    const w = window as unknown as { __back: BackFrame[] };
    w.__back = [];
    const start = performance.now();
    const read = () => {
      const focused = document.activeElement as HTMLElement | null;
      const cards = focused?.closest("ul");
      const glow = cards?.querySelector<HTMLElement>('[data-part="tv-glow"]');
      w.__back.push({
        home: location.pathname === "/",
        key: focused?.dataset.tvFocusKey,
        x: cards ? new DOMMatrixReadOnly(getComputedStyle(cards).transform).m41 : 0,
        glow: glow ? new DOMMatrixReadOnly(getComputedStyle(glow).transform).m41 : undefined,
      });
      if (performance.now() - start < 600) requestAnimationFrame(read);
    };
    requestAnimationFrame(read);
  });
  await back(page);
  await page.waitForTimeout(700);
  const home = (await page.evaluate(() => (window as unknown as { __back: BackFrame[] }).__back)).filter((f) => f.home);
  const last = home.at(-1);
  expect(home.length).toBeGreaterThan(5);
  expect(last?.key).toBe(from);
  expect(last?.x, "the row is still moved along to the card").toBeLessThan(-100);
  const show = (f: BackFrame) => `${f.key?.slice(-4)} ${Math.round(f.x)} ${Math.round(f.glow ?? -1)}`;
  // Every frame Home draws has the card focused, its row where it ends and
  // the glow on it, rather than the row's start or the glow sliding there.
  for (const f of home) expect(f, `frames after Back: ${home.map(show).join(", ")}`).toEqual(last);
});
