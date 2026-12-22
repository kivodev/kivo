import { within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { locationOf, renderApp, screen } from "@/test/render";
import { mockIds, scenarios, serveMockApi } from "@/test/server";

describe("Libraries", () => {
  it("lists Lists, the pinned libraries, then More libraries, each library with its count", async () => {
    serveMockApi(scenarios.unpinned);
    const { user, router } = renderApp("/libraries");
    expect(await screen.findByRole("heading", { name: "Libraries", level: 1 })).toBeInTheDocument();
    const lists = screen.getByRole("list", { name: "Lists" });
    expect(within(lists).getByRole("link", { name: "Lists" })).toHaveAttribute("href", "/lists");
    const pinned = screen.getByRole("list", { name: "Pinned libraries" });
    expect(within(pinned).getByRole("link", { name: /^Movies\s*238$/ })).toBeInTheDocument();
    const more = screen.getByRole("region", { name: "More libraries" });
    await user.click(within(more).getByRole("link", { name: /^Home Videos/ }));
    expect(await screen.findByRole("heading", { name: "Home Videos", level: 1 })).toBeInTheDocument();
    expect(locationOf(router)).toBe(`/libraries/${mockIds.videos}`);
  });

  it("keeps sections separate from library switching on phones", async () => {
    vi.stubGlobal("matchMedia", () => ({ matches: true, addEventListener: () => {}, removeEventListener: () => {} }));
    serveMockApi();
    const { user, router } = renderApp(`/libraries/${mockIds.movies}`);
    const title = await screen.findByRole("heading", { name: "Movies", level: 1 });
    const sections = await screen.findByRole("navigation", { name: "Library sections" });
    await user.click(within(sections).getByRole("button", { name: "Collections" }));
    expect(await screen.findByText("1 collection")).toBeInTheDocument();
    await user.click(within(title).getByRole("button", { name: "Movies" }));
    const menu = await screen.findByRole("menu");
    expect(within(menu).queryByRole("menuitem", { name: "Collections" })).not.toBeInTheDocument();
    expect(within(menu).getByRole("menuitem", { name: "All Libraries" })).toHaveAttribute("href", "/libraries");
    await user.click(within(menu).getByRole("menuitem", { name: "TV Shows" }));
    expect(await screen.findByRole("heading", { name: "TV Shows", level: 1 })).toBeInTheDocument();
    expect(locationOf(router)).toBe(`/libraries/${mockIds.shows}`);
    await user.click(within(screen.getByRole("main")).getByRole("link", { name: "Libraries" }));
    expect(await screen.findByRole("heading", { name: "Libraries", level: 1 })).toBeInTheDocument();
    expect(locationOf(router)).toBe("/libraries");
    vi.unstubAllGlobals();
  });
});
