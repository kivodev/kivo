import { act, waitFor, within } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { playTo } from "@/test/media";
import { playing, plays, video } from "@/test/player";
import { locationOf, renderApp, screen } from "@/test/render";
import { mockIds, serveMockApi } from "@/test/server";
import type { MediaSession } from "./castSdk";
import { castLink } from "./castSession";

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
    loadMedia: vi.fn(async () => {}),
    endSession: () => {},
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
    loadMedia: session.loadMedia,
    connect() {
      media = null;
      for (const listener of listeners.sessionstatechanged ?? []) listener({ sessionState: "SESSION_STARTED" });
    },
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
  beforeEach(() => tv.connect());

  it("continues locally from the handoff position after a refused load", async () => {
    serveMockApi();
    castLink.start();
    await waitFor(() => expect(castLink.getSnapshot().connection).toBe("connected"));
    castLink.end(false);
    const { user } = renderApp(`/watch/${mockIds.dunePartTwo}`);
    await playing();
    act(() => playTo(video(), 5000));
    tv.loadMedia.mockRejectedValueOnce(new Error("refused"));
    act(() => tv.connect());
    await screen.findByRole("button", { name: "Try again" });
    act(() => tv.plays(mockIds.severancePilot));
    expect(screen.getByRole("button", { name: "Try again" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Casting to Living Room TV" }));
    await user.click(await screen.findByRole("button", { name: /Stop casting/ }));
    await playing();
    expect(plays()).toHaveLength(2);
    expect(plays().at(-1)).toMatchObject({ workId: mockIds.dunePartTwo, positionMs: 5_000_000 });
  });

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
