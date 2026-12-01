import { act, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { locationOf, renderApp, screen } from "@/test/render";
import { mockIds, serveMockApi } from "@/test/server";
import type { MediaSession } from "./castSdk";

vi.mock("@/api/cast", () => ({
  createCastToken: async () => ({ token: "t", expiresAt: "2026-10-25T00:00:00Z", serverId: "srv", urls: [] }),
}));

/** A stand-in for Google's sender library, connected to one TV that plays what it is sent. */
const tv = vi.hoisted(() => {
  const listeners: Record<string, ((e: { sessionState?: string }) => void)[]> = {};
  let media: MediaSession | null = null;
  let anyChange = () => {};
  const player = {
    isConnected: true,
    isMediaLoaded: false,
    currentTime: 0,
    duration: 0,
    volumeLevel: 1,
    isMuted: false,
  };
  const session = {
    getCastDevice: () => ({ friendlyName: "Living Room TV" }),
    getMediaSession: () => media,
    loadMedia: async () => {},
    sendMessage: async () => {},
    addMessageListener: () => {},
    removeMessageListener: () => {},
    getVolume: () => 1,
    isMute: () => false,
  };
  const sdk = {
    context: {
      addEventListener: (type: string, l: (e: { sessionState?: string }) => void) => {
        listeners[type] = [...(listeners[type] ?? []), l];
      },
      getCastState: () => "CONNECTED",
      getCurrentSession: () => session,
      requestSession: async () => null,
    },
    newPlayer: () => ({
      player,
      controller: {
        addEventListener: (_type: string, l: () => void) => {
          anyChange = l;
        },
      },
    }),
    loadRequest: (m: unknown) => m,
  };
  return {
    sdk,
    /** Sends the receiver's media status, playing the work, with the receiver's status when given. */
    plays(workId: string, status?: Record<string, unknown>) {
      media = {
        customData: status && { status },
        media: { contentId: workId, duration: 3600 },
        playerState: "PLAYING",
        idleReason: null,
        playbackRate: 1,
        mediaSessionId: 1,
        getEstimatedTime: () => 10,
      };
      Object.assign(player, { isMediaLoaded: true, currentTime: 10, duration: 3600 });
      anyChange();
    },
  };
});
vi.mock("./castSdk", () => ({ loadCastSdk: async () => tv.sdk }));

describe("CastRemote", () => {
  it("stays on the next episode chosen while the TV still plays this one", async () => {
    const api = serveMockApi();
    const nextId = api.works[mockIds.severancePilot]?.episode?.nextId;
    const { router, user } = renderApp(`/watch/${mockIds.severancePilot}`);
    await screen.findByText("Casting to Living Room TV");
    act(() => tv.plays(mockIds.severancePilot));

    await user.click(await screen.findByRole("button", { name: "Next episode" }));
    await screen.findByText(/^S1 · E2 · /);
    // A bounce back would navigate right after the next episode shows.
    await new Promise((r) => setTimeout(r, 50));
    expect(locationOf(router)).toBe(`/watch/${nextId}`);
  });

  it("opens Audio & Subtitles from Playback Settings", async () => {
    const api = serveMockApi();
    const versionId = api.works[mockIds.dunePartTwo]?.versions[0]?.id;
    const { user } = renderApp(`/watch/${mockIds.dunePartTwo}`);
    await screen.findByText("Casting to Living Room TV");
    act(() => tv.plays(mockIds.dunePartTwo, { workId: mockIds.dunePartTwo, versionId }));

    await user.click(await screen.findByRole("button", { name: "Playback Settings" }));
    const settings = await screen.findByRole("menu", { name: "Playback Settings" });
    await user.click(within(settings).getByRole("menuitem", { name: "Audio & Subtitles" }));
    expect(await screen.findByRole("menu", { name: "Audio & Subtitles" })).toBeInTheDocument();
  });
});
