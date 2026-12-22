import { waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { WorkDetail } from "@/api/schemas";
import { locationOf, renderApp, screen } from "@/test/render";
import { http, mockId, mockIds, scenarios, sent, serveMockApi, server, summaryOf } from "@/test/server";

/** Dune: Part Two's versions, 4K HDR first. */
const dune4K = mockId(110);
const dune1080 = mockId(111);

/** The ID of the image the hero shows. */
function heroImageId(): string | undefined {
  const src = document.querySelector('[data-part="hero"] img:not([aria-hidden])')?.getAttribute("src") ?? "";
  return /\/images\/([^/?]+)/.exec(src)?.[1];
}

/** Marks the season open on a series' page from its ⋯ menu. */
async function markSeason(user: ReturnType<typeof renderApp>["user"], name: string) {
  await user.click(await screen.findByRole("button", { name: /^More actions/ }));
  await user.click(await screen.findByRole("menuitem", { name }));
}

/** Opens Audio & Subtitles, and finds its choices by name. */
async function openChoices(user: ReturnType<typeof renderApp>["user"]) {
  const button = await screen.findByRole("button", { name: /^Audio & Subtitles/ });
  await user.click(button);
  const menu = await screen.findByRole("menu", { name: /^Audio & Subtitles/ });
  // The audio and subtitles can hold the same language, and the audio comes first.
  const choice = (name: string | RegExp) => within(menu).getAllByRole("menuitemradio", { name })[0] as HTMLElement;
  return { button, menu, choice };
}

/** Holds requests for one work's detail until released. */
function holdDetail(id: string): () => void {
  let release = () => {};
  const held = new Promise<void>((resolve) => {
    release = resolve;
  });
  server.use(
    http.get("/api/v1/works/{id}", async ({ params }) => {
      if (params.id === id) await held;
    }),
  );
  return release;
}

describe("A work's page while its images load", () => {
  it("blurs the backdrop behind the hero, and shows its rows' cards in their colour", async () => {
    // A hash of its own, which no earlier page has drawn without a canvas.
    serveMockApi((api) => {
      const images = (api.works[mockIds.dunePartTwo] as WorkDetail).images;
      if (images.backdrop) images.backdrop.blurhash = "L6PZfSi_.AyE_3t7t7R**0o#DgR4";
    });
    const context = {
      createImageData: (w: number, h: number) => ({ data: new Uint8ClampedArray(w * h * 4) }),
      putImageData() {},
    };
    const draw = vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(context as never);
    const png = vi.spyOn(HTMLCanvasElement.prototype, "toDataURL").mockReturnValue("data:image/png;base64,blur");
    try {
      renderApp(`/works/${mockIds.dunePartTwo}`);
      const backdrop = await waitFor(() => {
        const el = document.querySelector('[data-part="hero-backdrop"] [data-part="artwork-placeholder"]');
        if (!el) throw new Error("no backdrop placeholder");
        return el;
      });
      expect(backdrop.tagName).toBe("IMG");
      expect(backdrop.getAttribute("src")).toBe("data:image/png;base64,blur");
      const trailers = await waitFor(() => {
        const el = document.querySelector('[data-part="row"] [data-part="artwork-placeholder"]');
        if (!el) throw new Error("no card placeholder");
        return el;
      });
      expect(trailers.tagName).toBe("DIV");
      expect(document.querySelectorAll('img[data-part="artwork-placeholder"]')).toHaveLength(1);
    } finally {
      draw.mockRestore();
      png.mockRestore();
    }
  });
});

describe("Loading a work's page", () => {
  it("shows the hero's shape, with the title and year of the card it was opened from", async () => {
    serveMockApi();
    const release = holdDetail(mockIds.dunePartTwo);
    const { user } = renderApp("/search?q=dune: part");
    await user.click((await screen.findAllByRole("link", { name: /^Dune: Part Two/ }))[0] as HTMLElement);
    const heading = await screen.findByRole("heading", { name: "Dune: Part Two", level: 1 });
    expect(heading.closest('[aria-busy="true"]')).not.toBeNull();
    expect(within(heading.parentElement as HTMLElement).getByText("2024")).toBeInTheDocument();
    release();
    expect(await screen.findByRole("link", { name: "Resume 1 hr 34 min left" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Dune: Part Two", level: 1 }).closest("[aria-busy]")).toBeNull();
  });

  it("shows the hero's shape alone when opened by URL", async () => {
    serveMockApi();
    const release = holdDetail(mockIds.dunePartTwo);
    renderApp(`/works/${mockIds.dunePartTwo}`);
    expect(await screen.findByText("Loading…")).toBeInTheDocument();
    expect(document.querySelector('[aria-busy="true"] [data-part="hero"]')).not.toBeNull();
    expect(screen.queryByRole("heading", { level: 1 })).not.toBeInTheDocument();
    release();
    expect(await screen.findByRole("heading", { name: "Dune: Part Two", level: 1 })).toBeInTheDocument();
  });
});

describe("Movie page", () => {
  it("shows one Trailers row, the folder's trailer first and then YouTube's, only for a movie that has any", async () => {
    serveMockApi();
    const { unmount } = renderApp(`/works/${mockIds.dunePartTwo}`);
    const row = (await screen.findByRole("heading", { name: "Trailers" })).closest("section");
    if (!row) throw new Error("no Trailers row");
    const cards = [...row.querySelectorAll<HTMLElement>('[data-part="card"]')];
    expect(cards.map((c) => c.dataset.kind)).toEqual(["extra", "trailer", "trailer"]);
    // The folder's trailer plays here.
    const [local, first, second] = cards as [HTMLElement, HTMLElement, HTMLElement];
    expect(within(local).getByText("Official Trailer")).toBeInTheDocument();
    expect(within(local).getByText("2:00")).toBeInTheDocument();
    expect(within(local).queryByText("In your library")).not.toBeInTheDocument();
    expect(local.querySelector("a")?.getAttribute("href")).toMatch(/^\/works\//);
    // YouTube's open there, in a new tab.
    expect(first).toHaveAttribute("href", "https://www.youtube.com/watch?v=Way9Dexny3w");
    expect(first).toHaveAttribute("target", "_blank");
    expect(within(first).getByText("Official Trailer 3")).toBeInTheDocument();
    expect(within(first).getByText("YouTube ↗")).toBeInTheDocument();
    expect(first).toHaveAccessibleName("Official Trailer 3, Opens in YouTube");
    expect(within(first).queryByText("Opens in YouTube")).not.toBeInTheDocument();
    expect(first.querySelector("img")).not.toBeNull();
    // One whose thumbnail the server doesn't have shows the bare tile, its title under it alone.
    expect(second).toHaveAttribute("href", "https://www.youtube.com/watch?v=_YUzQa_1RCE");
    expect(second.querySelector("img")).toBeNull();
    expect(within(second).getAllByText("Official Trailer 2")).toHaveLength(1);
    // No button and no menu item leads to a trailer.
    expect(screen.queryByRole("link", { name: "Trailer" })).not.toBeInTheDocument();
    // The other extras keep their own rows.
    expect(screen.getByRole("heading", { name: "Featurettes" })).toBeInTheDocument();
    unmount();
    renderApp(`/works/${mockIds.dune}`);
    expect(await screen.findByRole("heading", { name: "Dune" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "Trailers" })).not.toBeInTheDocument();
  });

  it("shows the titles like it in a More like this row, the last, and no row without any", async () => {
    serveMockApi((api) => {
      const similar = [mockIds.bladeRunner, mockIds.missingReel].map((id) => summaryOf(api.works[id] as WorkDetail));
      (api.works[mockIds.dunePartTwo] as WorkDetail).similar = similar;
    });
    const { unmount } = renderApp(`/works/${mockIds.dunePartTwo}`);
    const row = (await screen.findByRole("heading", { name: "More like this" })).closest("section");
    if (!row) throw new Error("no More like this row");
    const cards = [...row.querySelectorAll<HTMLElement>('[data-part="card"]')];
    expect(cards.map((c) => c.querySelector("a")?.getAttribute("href"))).toEqual([
      `/works/${mockIds.bladeRunner}`,
      `/works/${mockIds.missingReel}`,
    ]);
    const headings = screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent);
    expect(headings.at(-1)).toBe("More like this");
    unmount();
    renderApp(`/works/${mockIds.dune}`);
    expect(await screen.findByRole("heading", { name: "Dune" })).toBeInTheDocument();
    expect(screen.queryByRole("heading", { name: "More like this" })).not.toBeInTheDocument();
  });

  it("shows Resume with the time left, what plays, and Restart in the menu", async () => {
    serveMockApi();
    const { router, user } = renderApp(`/works/${mockIds.dunePartTwo}`);
    expect(await screen.findByRole("heading", { name: "Dune: Part Two" })).toBeInTheDocument();
    expect(screen.getByText("2024 · 2h 46m · ★ 8.2 · PG-13")).toBeInTheDocument();
    expect(screen.getByText("Genres").parentElement).toHaveTextContent("Science Fiction, Adventure");
    expect(screen.getByRole("link", { name: "Resume 1 hr 34 min left" })).toHaveAttribute(
      "href",
      `/watch/${mockIds.dunePartTwo}?version=${dune4K}`,
    );
    await waitFor(() => expect(document.title).toBe("Dune: Part Two – Kivo"));
    expect(screen.queryByRole("link", { name: /from the start/ })).not.toBeInTheDocument();
    // Nothing played yet, so the first version is selected, with the
    // tracks the server chose.
    expect(screen.getByRole("button", { name: /^Audio & Subtitles/ })).toHaveTextContent(
      "4K · English · Subtitles off",
    );
    expect(screen.getByRole("heading", { name: "Cast & Crew" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Trailers" })).toBeInTheDocument();
    expect(await screen.findByRole("heading", { name: "Part of Dune Collection" })).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "More actions for Dune: Part Two" }));
    const menu = await screen.findByRole("menu");
    expect(
      within(menu)
        .getAllByRole("menuitem")
        .slice(0, 3)
        .map((i) => i.textContent),
    ).toEqual(["Restart", "Add to List", "Go to library"]);
    await user.click(within(menu).getByRole("menuitem", { name: "Restart" }));
    await waitFor(() => expect(router.state.location.pathname).toBe(`/watch/${mockIds.dunePartTwo}`));
    expect(router.state.location.search).toEqual({ version: dune4K, from: "start" });
  });

  it("keeps track choices in the URL, stays open through them, and carries them into playback", async () => {
    serveMockApi();
    const { router, user } = renderApp(`/works/${mockIds.dunePartTwo}`);
    const { button, menu, choice } = await openChoices(user);
    await user.click(choice(/^English · SDH/));
    await waitFor(() => expect(router.state.location.search).toEqual({ subtitle: "4k-sub-en-sdh" }));
    expect(choice(/^English · SDH/)).toBeChecked();
    await user.click(choice(/^French/));
    await waitFor(() => expect(button).toHaveTextContent("4K · French · English subtitles"));
    expect(menu).toBeInTheDocument();

    // Track IDs belong to one file, so changing version resets them. The
    // 1080p version has one audio track and no subtitles.
    await user.click(choice(/^1080p/));
    await waitFor(() => expect(router.state.location.search).toEqual({ version: dune1080 }));
    expect(button).toHaveTextContent("1080p · English · Subtitles off");
    expect(within(menu).queryByRole("menuitemradio", { name: /^French/ })).not.toBeInTheDocument();
    expect(choice("Off")).toBeChecked();
    expect(within(menu).getByRole("menuitem", { name: "Search subtitles…" })).toBeInTheDocument();
  });

  it("searches subtitles from the menu, and chooses the one it downloads for the play", async () => {
    const api = serveMockApi(scenarios.viewer);
    const { router, user } = renderApp(`/works/${mockIds.dunePartTwo}`);
    const { menu } = await openChoices(user);
    await user.click(within(menu).getByRole("menuitem", { name: "Search subtitles…" }));
    const dialog = await screen.findByRole("dialog", { name: "Search subtitles" });
    expect(await within(dialog).findByText("English · Exact match")).toBeInTheDocument();
    await user.click(within(dialog).getAllByRole("button", { name: "Download" })[0] as HTMLElement);
    await waitFor(() => expect(router.state.location.search).toEqual({ subtitle: api.addedSubtitle.id }));
    expect(sent("POST", "/files/{id}/subtitles")[0]?.body).toEqual({ resultId: "os-1" });
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("plays the version selected, with the track chosen from it", async () => {
    serveMockApi();
    const { user } = renderApp(`/works/${mockIds.dunePartTwo}`);
    const { choice } = await openChoices(user);
    await user.click(choice(/^French/));
    await user.keyboard("{Escape}");
    await user.click(await screen.findByRole("link", { name: "Resume 1 hr 34 min left" }));
    await waitFor(() => expect(sent("POST", "/plays")).toHaveLength(1));
    expect(sent("POST", "/plays")[0]?.body).toMatchObject({ versionId: dune4K, audioTrackId: "4k-audio-fr" });
  });

  it("selects the version last played", async () => {
    serveMockApi((api) => {
      const work = api.works[mockIds.dunePartTwo] as WorkDetail;
      work.userState = { ...work.userState, played: false, versionId: dune1080 };
    });
    const { user } = renderApp(`/works/${mockIds.dunePartTwo}`);
    expect(await screen.findByRole("link", { name: "Resume 1 hr 34 min left" })).toHaveAttribute(
      "href",
      `/watch/${mockIds.dunePartTwo}?version=${dune1080}`,
    );
    const { button, choice } = await openChoices(user);
    expect(button).toHaveTextContent(/1080p · /);
    expect(choice(/^1080p/)).toBeChecked();
    expect(choice(/^4K/)).not.toBeChecked();
  });

  it("names each version with its edition, a cut's versions together", async () => {
    serveMockApi();
    const { user } = renderApp(`/works/${mockIds.bladeRunner}`);
    const { button, menu } = await openChoices(user);
    const versions = within(within(menu).getByRole("group", { name: "Version" })).getAllByRole("menuitemradio");
    expect(versions.map((o) => o.textContent)).toEqual([
      expect.stringMatching(/^1080p/),
      expect.stringMatching(/^Final Cut · 4K HDR/),
      expect.stringMatching(/^Final Cut · 1080p/),
    ]);
    await user.click(versions[1] as HTMLElement);
    await waitFor(() => expect(button).toHaveTextContent("Final Cut · 4K · English"));
  });

  it("starts a version of another edition from the beginning", async () => {
    serveMockApi();
    const { user } = renderApp(`/works/${mockIds.bladeRunner}`);
    expect(await screen.findByRole("link", { name: /^Resume/ })).toBeInTheDocument();
    const { choice } = await openChoices(user);
    await user.click(choice(/^Final Cut · 4K HDR/));
    await user.keyboard("{Escape}");
    expect(await screen.findByRole("link", { name: "Play" })).toBeInTheDocument();
    // Started from the beginning, it has nothing to start over from.
    await user.click(screen.getByRole("button", { name: /^More actions/ }));
    expect(
      within(await screen.findByRole("menu")).queryByRole("menuitem", { name: "Restart" }),
    ).not.toBeInTheDocument();
  });

  it("heads a movie its folder labels with its title and edition", async () => {
    serveMockApi();
    renderApp(`/works/${mockIds.bladeRunnerFinalCut}`);
    expect(await screen.findByRole("heading", { level: 1, name: "Blade Runner · Final Cut" })).toBeInTheDocument();
  });

  it("says the file is missing in place of Play", async () => {
    serveMockApi();
    renderApp(`/works/${mockIds.missingReel}`);
    expect(await screen.findByText("This file is missing")).toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "Play" })).not.toBeInTheDocument();
  });

  it("toggles + Watchlist on and off through the API", async () => {
    serveMockApi();
    const { user } = renderApp(`/works/${mockIds.dunePartTwo}`);
    await user.click(await screen.findByRole("button", { name: "Add to Watchlist" }));
    expect(await screen.findByRole("button", { name: "Remove from Watchlist" })).toHaveAttribute(
      "aria-pressed",
      "true",
    );
    expect(sent("POST", `/lists/${mockIds.myList}/works`)[0]?.body).toEqual({ workId: mockIds.dunePartTwo });
    await user.click(screen.getByRole("button", { name: "Remove from Watchlist" }));
    expect(await screen.findByRole("button", { name: "Add to Watchlist" })).toHaveAttribute("aria-pressed", "false");
    await waitFor(() =>
      expect(sent("DELETE", `/lists/${mockIds.myList}/works/${mockIds.dunePartTwo}`)).toHaveLength(1),
    );
  });
});

describe("Collection page", () => {
  it("shows its root works, with no Watchlist or watched toggles of its own", async () => {
    serveMockApi();
    renderApp(`/collections/${mockIds.duneCollection}`);
    expect(await screen.findByRole("heading", { name: "Dune Collection", level: 1 })).toBeInTheDocument();
    expect(screen.getByText("2 items")).toBeInTheDocument();
    expect(await screen.findByRole("link", { name: /^Dune: Part Two/ })).toHaveAttribute(
      "href",
      `/works/${mockIds.dunePartTwo}`,
    );
    expect(screen.queryByRole("button", { name: "Add to Watchlist" })).not.toBeInTheDocument();
  });

  it("shows its poster, and its backdrop behind the hero", async () => {
    serveMockApi();
    renderApp(`/collections/${mockIds.duneCollection}`);
    const hero = (await screen.findByRole("heading", { name: "Dune Collection", level: 1 })).closest(
      "[data-part='hero']",
    );
    expect(hero?.querySelectorAll("img:not([aria-hidden])")).toHaveLength(2);
    expect(within(hero as HTMLElement).getByRole("img", { name: "Dune Collection" })).toBeInTheDocument();
  });
});

describe("Series page", () => {
  it("plays Next Up and opens on its season", async () => {
    serveMockApi();
    const { user } = renderApp(`/works/${mockIds.expanse}`);
    expect(await screen.findByRole("link", { name: /^Resume \d+ min left$/ })).toHaveAttribute(
      "href",
      `/watch/${mockId(1303)}`,
    );
    const target = screen.getByText("S3 E3 · Episode 3");
    const resume = screen.getByRole("link", { name: /^Resume \d+ min left$/ });
    expect(target.compareDocumentPosition(resume) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(resume).not.toHaveTextContent("Episode 3");
    expect(screen.getByText("2015 to 2022 · 4 seasons · ★ 8.5 · TV-14")).toBeInTheDocument();
    await user.click(await screen.findByRole("button", { name: "Season 3" }));
    // Specials come last.
    expect((await screen.findAllByRole("menuitem")).map((b) => b.textContent)).toEqual([
      "Season 1Watched",
      "Season 2Watched",
      "Season 38",
      "Specials2",
    ]);
    await user.keyboard("{Escape}");
    expect(await screen.findByRole("link", { name: /4\. Reload/ })).toBeInTheDocument();
  });

  it("keeps Next Up and restart on the same episode when browsing another season", async () => {
    serveMockApi();
    const { router, user } = renderApp(`/works/${mockIds.expanse}`);
    await user.click(await screen.findByRole("button", { name: "Season 3" }));
    await user.click(await screen.findByRole("menuitem", { name: /^Season 2/ }));
    expect(await screen.findByRole("button", { name: "Season 2" })).toBeInTheDocument();
    expect(screen.getByText("S3 E3 · Episode 3")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: /^Resume \d+ min left$/ })).toHaveAttribute(
      "href",
      `/watch/${mockId(1303)}`,
    );
    await user.click(screen.getByRole("button", { name: /^More actions/ }));
    await user.click(await screen.findByRole("menuitem", { name: "Restart" }));
    await waitFor(() => expect(router.state.location.pathname).toBe(`/watch/${mockId(1303)}`));
    expect(router.state.location.search).toMatchObject({ from: "start" });
  });

  it("shows the series' trailers on YouTube in a Trailers row", async () => {
    serveMockApi();
    renderApp(`/works/${mockIds.expanse}`);
    const row = (await screen.findByRole("heading", { name: "Trailers" })).closest("section");
    if (!row) throw new Error("no Trailers row");
    const card = within(row).getByRole("link", { name: "Official Trailer, Opens in YouTube" });
    expect(card).toHaveAttribute("href", "https://www.youtube.com/watch?v=kQuTJdE3j2Q");
    expect(card).toHaveAttribute("target", "_blank");
  });

  it("asks once before marking a season's episodes played", async () => {
    serveMockApi();
    const { user } = renderApp(`/works/${mockIds.expanse}`);
    await markSeason(user, "Mark Season 3 as watched");
    const dialog = await screen.findByRole("alertdialog");
    expect(within(dialog).getByRole("heading")).toHaveTextContent("Mark 8 episodes as watched?");
    await user.click(within(dialog).getByRole("button", { name: "Mark as watched" }));
    await waitFor(() =>
      expect(sent("PATCH", `/works/${mockIds.expanseSeason3}/user-state`).map((r) => r.body)).toEqual([
        { played: true },
      ]),
    );
  });

  it("unchecks a watched season's check", async () => {
    serveMockApi();
    const { user } = renderApp(`/works/${mockIds.expanse}`);
    await markSeason(user, "Mark Season 3 as watched");
    await user.click(within(await screen.findByRole("alertdialog")).getByRole("button", { name: "Mark as watched" }));
    await waitFor(() => expect(sent("PATCH", `/works/${mockIds.expanseSeason3}/user-state`)).toHaveLength(1));
    await markSeason(user, "Mark Season 3 as unwatched");
    await waitFor(() => expect(sent("PATCH", `/works/${mockIds.expanseSeason3}/user-state`)).toHaveLength(2));
    expect(sent("PATCH", `/works/${mockIds.expanseSeason3}/user-state`).map((r) => r.body)).toEqual([
      { played: true },
      { played: false },
    ]);
  });

  it("opens a season's own URL on the series page at that season", async () => {
    serveMockApi();
    const { router } = renderApp(`/works/${mockIds.expanseSeason3}`);
    expect(await screen.findByRole("button", { name: "Season 3" })).toBeInTheDocument();
    expect(locationOf(router)).toBe(`/works/${mockIds.expanse}?season=${mockIds.expanseSeason3}`);
  });
});

describe("A season's episodes", () => {
  it("plays an episode straight from its still, resuming one in progress", async () => {
    serveMockApi();
    const { router, user } = renderApp(`/works/${mockIds.expanse}`);
    expect(await screen.findByRole("link", { name: "Resume S3 E3: Episode 3" })).toHaveAttribute(
      "href",
      `/watch/${mockId(1303)}`,
    );
    await user.click(screen.getByRole("link", { name: "Play S3 E4: Reload" }));
    await waitFor(() => expect(locationOf(router)).toBe(`/watch/${mockIds.expanseReload}`));
  });

  it("is a row of cards, with See all for the list and its descriptions", async () => {
    serveMockApi();
    const { user } = renderApp(`/works/${mockIds.expanse}`);
    const card = await screen.findByRole("link", { name: /4\. Reload/ });
    expect(card).toHaveTextContent(/44m · Holden races/);
    expect(screen.getByRole("link", { name: /3\. Episode 3/ })).toHaveTextContent(/min left/);
    expect(screen.getByText("10 episodes")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "See all" }));
    expect(await screen.findByRole("link", { name: /4\. Reload/ })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Show less" }));
    expect(await screen.findByRole("link", { name: /4\. Reload/ })).toBeInTheDocument();
  });

  it("opens the episode page from its card", async () => {
    serveMockApi();
    const { router, user } = renderApp(`/works/${mockIds.expanse}`);
    await user.click(await screen.findByRole("link", { name: /4\. Reload/ }));
    await waitFor(() => expect(locationOf(router)).toBe(`/works/${mockIds.expanseReload}`));
    expect(await screen.findByRole("heading", { name: "Reload", level: 1 })).toBeInTheDocument();
  });

  it("holds the cards' place until they load", async () => {
    serveMockApi();
    // The open season's episodes wait until released.
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("/api/v1/works/{id}/children", async ({ params }) => {
        if (params.id === mockIds.expanseSeason3) await held;
      }),
    );
    renderApp(`/works/${mockIds.expanse}`);
    await screen.findByRole("button", { name: "Season 3" });
    expect(document.querySelector('[data-row="episodes"]')).toHaveAttribute("aria-busy", "true");
    release();
    expect(await screen.findByRole("link", { name: /4\. Reload/ })).toBeInTheDocument();
    expect(document.querySelector('[data-row="episodes"]')).not.toHaveAttribute("aria-busy");
  });

  it("shows a single-season series' episodes without a season to choose", async () => {
    serveMockApi();
    renderApp(`/works/${mockIds.severance}`);
    expect(await screen.findByRole("link", { name: "Play S1 E2: Half Loop" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Episodes" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /^Season/ })).not.toBeInTheDocument();
  });
});

describe("Episode page", () => {
  it("shows the still, the series link, the episode's details and its season", async () => {
    const api = serveMockApi();
    renderApp(`/works/${mockIds.expanseReload}`);
    expect(await screen.findByRole("heading", { name: "Reload", level: 1 })).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "The Expanse" })).toHaveAttribute(
      "href",
      `/works/${mockIds.expanse}?season=${mockIds.expanseSeason3}`,
    );
    expect(screen.getByText("S3 · E4 · Jan 28, 2017 · 44m · ★ 8.4 · TV-14")).toBeInTheDocument();
    expect(screen.getByText("Holden races to stop an asteroid before it reaches Earth.")).toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Play" })).toHaveAttribute(
      "href",
      `/watch/${mockIds.expanseReload}?version=${api.works[mockIds.expanseReload]?.versions[0]?.id}`,
    );
    expect(heroImageId()).toBe(api.works[mockIds.expanseReload]?.images.still?.id);
    // The rest of the season, with the current episode marked and no
    // season switcher.
    expect(screen.getByRole("heading", { name: "Season 3", level: 2 })).toBeInTheDocument();
    expect(await screen.findByRole("link", { current: "page" })).toHaveTextContent("4. Reload");
    expect(screen.getByRole("link", { name: "Play S3 E5: Episode 5" })).toBeInTheDocument();
    expect(screen.queryByRole("navigation", { name: "Seasons" })).not.toBeInTheDocument();
  });

  it("can reset saved audio even when this episode only has one track", async () => {
    const api = serveMockApi();
    const work = api.works[mockIds.expanseReload];
    if (!work) throw new Error("missing episode");
    work.savedSeriesTracks = ["audio"];
    const { user } = renderApp(`/works/${work.id}`);
    const { menu, choice } = await openChoices(user);
    expect(within(menu).getByText(/Remembered for this show/)).toBeInTheDocument();
    await user.click(choice("Use automatic"));
    await waitFor(() => expect(within(menu).queryByText(/Remembered for this show/)).not.toBeInTheDocument());
    expect(sent("PATCH", "/works/{id}/user-state/tracks")[0]?.body).toEqual({ audioTrackId: "automatic" });
  });

  it("says a track chosen is remembered for the show", async () => {
    const api = serveMockApi();
    api.works[mockIds.expanseReload]?.versions[0]?.tracks.push({
      id: "reload-sub-en",
      type: "subtitle",
      codec: "subrip",
      language: "en",
      default: false,
      name: "English",
      fullName: "English · SRT · External",
      subtitle: { source: "external" },
    });
    const { router, user } = renderApp(`/works/${mockIds.expanseReload}`);
    const { button, menu, choice } = await openChoices(user);
    // One version, so the button doesn't name it.
    expect(button).toHaveTextContent(/Subtitles(English|Unknown language) · Subtitles off$/);
    const remembered = () => within(menu).queryByText(/Remembered for this show/);
    expect(remembered()).not.toBeInTheDocument();

    // Saving Off is meaningful even when the server would choose Off.
    await user.click(choice("Off"));
    await waitFor(() => expect(remembered()).toBeInTheDocument());

    // The show remembers the language and this play keeps the exact track.
    await user.click(choice(/^English$/));
    await waitFor(() => expect(router.state.location.search).toEqual({ subtitle: "reload-sub-en" }));
    expect(button).toHaveTextContent(/ · English subtitles$/);
    expect(remembered()).toBeInTheDocument();

    // Use automatic forgets it.
    await user.click(choice("Use automatic"));
    await waitFor(() => expect(remembered()).not.toBeInTheDocument());
    expect(router.state.location.search).toEqual({});
    expect(choice("Off")).toBeChecked();
  });

  it("falls back to the series backdrop without a still", async () => {
    const api = serveMockApi();
    renderApp(`/works/${mockIds.severancePilot}`);
    expect(await screen.findByRole("heading", { name: "Good News About Hell", level: 1 })).toBeInTheDocument();
    const backdrop = api.works[mockIds.severance]?.images.backdrop?.id;
    await waitFor(() => expect(heroImageId()).toBe(backdrop));
    expect(screen.queryByRole("link", { name: "Previous episode" })).not.toBeInTheDocument();
  });

  it("steps to the previous and next episodes, across seasons", async () => {
    serveMockApi();
    const { user } = renderApp(`/works/${mockId(1206)}`);
    expect(await screen.findByRole("heading", { name: "Episode 6", level: 1 })).toBeInTheDocument();
    await user.click(screen.getByRole("link", { name: "Next episode" }));
    expect(await screen.findByRole("heading", { name: "Episode 1", level: 1 })).toBeInTheDocument();
    await user.click(screen.getByRole("link", { name: "Previous episode" }));
    expect(await screen.findByRole("heading", { name: "Episode 6", level: 1 })).toBeInTheDocument();
  });
});
