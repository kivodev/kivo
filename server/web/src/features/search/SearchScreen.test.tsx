import { waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { renderApp, screen } from "@/test/render";
import { http, mockIds, sent, serveMockApi, server } from "@/test/server";

describe("Search", () => {
  it("keeps server order and opens the complete category from its first result", async () => {
    const api = serveMockApi();
    server.use(
      http.get("/api/v1/search", ({ query, response }) => {
        const scoped = query.get("kind") === "movie";
        return response(200).json({
          sections: scoped
            ? [{ kind: "movie", hasMore: false }]
            : [
                { kind: "movie", hasMore: true },
                { kind: "person", hasMore: false },
              ],
          works: scoped ? api.search : api.search.slice(0, 1),
          people: scoped ? [] : api.searchPeople,
          collections: [],
        });
      }),
    );
    const { user, router } = renderApp("/search?q=dune");
    const movies = await screen.findByRole("heading", { name: "Movies" });
    const people = screen.getByRole("heading", { name: "People" });
    expect(movies.compareDocumentPosition(people) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    await user.click(screen.getByRole("link", { name: "See all" }));
    expect(await screen.findByRole("link", { name: /^Dune: Part Two/ })).toBeInTheDocument();
    expect(router.state.location.search).toEqual({ q: "dune", kind: "movie" });
    expect(screen.queryByRole("heading", { name: "People" })).toBeNull();
    await user.click(screen.getByRole("link", { name: "All results" }));
    expect(await screen.findByRole("heading", { name: "People" })).toBeInTheDocument();
  });

  it("shows a title only once when a scan moves it across a page boundary", async () => {
    const api = serveMockApi();
    server.use(
      http.get("/api/v1/search", ({ query, response }) => {
        const first = query.get("offset") === "0";
        return response(200).json({
          sections: [{ kind: "movie", hasMore: first }],
          works: first ? api.search.slice(0, 1) : api.search,
          people: [],
          collections: [],
        });
      }),
    );
    const { user } = renderApp("/search?q=dune&kind=movie");
    await user.click(await screen.findByRole("button", { name: "Load more" }));
    expect(await screen.findByRole("link", { name: /^Dune: Part Two/ })).toBeInTheDocument();
    expect(screen.getAllByRole("button", { name: "More actions for Dune" })).toHaveLength(1);
    expect(sent("GET", "/search").at(-1)?.url.searchParams.get("offset")).toBe("40");
  });

  it("keeps the query in the URL and groups results by kind", async () => {
    serveMockApi();
    const { router, user } = renderApp("/search");
    await user.type(await screen.findByRole("searchbox", { name: "Search" }), "dune");
    await waitFor(() => expect(router.state.location.search).toEqual({ q: "dune" }));
    expect(await screen.findByRole("heading", { name: "Movies" })).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Collections" })).toBeInTheDocument();
    expect(screen.getAllByRole("link", { name: /^Dune/ }).length).toBeGreaterThan(1);
    expect(sent("GET", "/search").at(-1)?.url.searchParams.get("q")).toBe("dune");
  });

  it("explains what the search covers before typing", async () => {
    serveMockApi();
    renderApp("/search");
    await screen.findByRole("searchbox", { name: "Search" });
    expect(screen.queryByText("Search your libraries by title, person or collection")).toBeInTheDocument();
  });

  it("gives a movie's card watch state and Go to library", async () => {
    serveMockApi();
    const { user } = renderApp("/search?q=dune");
    await user.click(await screen.findByRole("button", { name: "More actions for Dune" }));
    expect(
      within(await screen.findByRole("menu"))
        .getAllByRole("menuitem")
        .map((i) => i.textContent),
    ).toEqual(["Play", "Mark as unwatched", "Add to List", "Go to library"]);
  });

  it("puts the people who match in a row above the works, each opening their page", async () => {
    serveMockApi();
    renderApp("/search?q=denis");
    const people = await screen.findByRole("heading", { name: "People" });
    const movies = screen.getByRole("heading", { name: "Movies" });
    expect(people.compareDocumentPosition(movies) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.getByRole("link", { name: /^Denis Villeneuve/ })).toHaveAttribute(
      "href",
      `/people/${mockIds.villeneuve}`,
    );
    expect(screen.getByText("Director · 2 titles")).toBeInTheDocument();
  });

  it("puts the collections that match in a row after the works, each opening its page", async () => {
    serveMockApi();
    renderApp("/search?q=dune");
    const collections = await screen.findByRole("heading", { name: "Collections" });
    const movies = screen.getByRole("heading", { name: "Movies" });
    expect(movies.compareDocumentPosition(collections) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    const card = screen.getByRole("link", { name: /^Dune Collection/ });
    expect(card).toHaveAttribute("href", `/collections/${mockIds.duneCollection}`);
    expect(within(card).getByText("2 movies")).toBeInTheDocument();
  });

  it("keeps the last results, dimmed, until the next ones arrive", async () => {
    const api = serveMockApi();
    // The second query's results, which have no people, wait until
    // released.
    let release = () => {};
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    server.use(
      http.get("/api/v1/search", async ({ query, response }) => {
        if (query.get("q") !== "dune: part") return;
        await held;
        return response(200).json({
          sections: [{ kind: "movie", hasMore: false }],
          works: api.search.filter((w) => w.id === mockIds.dunePartTwo),
          people: [],
          collections: [],
        });
      }),
    );
    const { router, user } = renderApp("/search?q=dune");
    const people = await screen.findByRole("heading", { name: "People" });
    await user.type(screen.getByRole("searchbox", { name: "Search" }), ": part");
    await waitFor(() => expect(router.state.location.search).toEqual({ q: "dune: part" }));
    // The people aren't in the new results, but they stay until the new
    // results arrive.
    await waitFor(() => expect(people.closest("[aria-busy]")).toHaveAttribute("aria-busy", "true"));
    expect(people).toBeInTheDocument();
    release();
    await waitFor(() => expect(screen.queryByRole("heading", { name: "People" })).not.toBeInTheDocument());
    expect(screen.getByRole("heading", { name: "Movies" }).closest("[aria-busy]")).toBeNull();
    expect(screen.getByRole("link", { name: /^Dune: Part Two/ })).toBeInTheDocument();
  });

  it("shows a query that changes from outside the box, and keeps it", async () => {
    serveMockApi();
    const { router } = renderApp("/search?q=dune");
    const box = await screen.findByRole("searchbox", { name: "Search" });
    await router.navigate({ to: "/search", search: { q: "blade" } });
    await waitFor(() => expect(box).toHaveValue("blade"));
    await new Promise((r) => setTimeout(r, 500));
    expect(router.state.location.search).toEqual({ q: "blade" });
  });

  it("says when nothing matched", async () => {
    const api = serveMockApi();
    api.search = [];
    api.searchPeople = [];
    api.searchCollections = [];
    const { router, user } = renderApp("/search?q=dnue");
    expect(await screen.findByRole("heading", { name: "No results for “dnue”." })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Clear search" }));
    await waitFor(() => expect(router.state.location.search).toEqual({}));
  });
});
