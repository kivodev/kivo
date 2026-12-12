import { afterEach, describe, expect, it, vi } from "vitest";
import type { PlayStarted } from "@/api/schemas";
import { PlayerController } from "./controller";
import type { Engine, EngineEvents } from "./engineTypes";

const startPlay = vi.fn<() => Promise<PlayStarted>>();
const updatePlay = vi.fn().mockResolvedValue(undefined);
const stopPlay = vi.fn().mockResolvedValue(undefined);
let engineBandwidth: number | undefined;
let attachedEvents: EngineEvents | undefined;

vi.mock("@/api/playback", () => ({
  startPlay: (...args: unknown[]) => startPlay(...(args as [])),
  updatePlay: (...args: unknown[]) => updatePlay(...args),
  stopPlay: (...args: unknown[]) => stopPlay(...args),
  fallbackPlay: vi.fn(),
  subtitlesOff: "off",
}));

vi.mock("./capabilities", () => ({
  capabilityReport: vi.fn().mockResolvedValue({}),
}));

vi.mock("./engine", () => ({
  attachEngine: (_media: HTMLMediaElement, _play: PlayStarted, events: EngineEvents): Promise<Engine> => {
    attachedEvents = events;
    return Promise.resolve({
      kind: "hlsjs",
      positionMs: () => 60_000,
      seek: () => {},
      paused: () => false,
      ended: () => false,
      play: () => Promise.resolve(),
      pause: () => {},
      bandwidthBps: () => engineBandwidth,
      showSubtitle: () => {},
      destroy: () => {},
    });
  },
}));

describe("PlayerController bandwidth", () => {
  afterEach(() => {
    localStorage.clear();
    vi.clearAllMocks();
    engineBandwidth = undefined;
    attachedEvents = undefined;
  });

  it("keeps the measured bandwidth instead of overwriting it with the engine's estimate on remote heartbeats", async () => {
    localStorage.setItem("kivo.bandwidth", JSON.stringify({ bps: 50_000_000, at: Date.now() }));
    engineBandwidth = 1_000_000;
    startPlay.mockResolvedValue({
      id: "p1",
      workId: "w1",
      versionId: "v1",
      startMs: 0,
      durationMs: 600_000,
      local: false,
      delivery: "stream",
      url: "plays/p1/master.m3u8",
      tracks: [],
      parts: [{ durationMs: 600_000 }],
      chapters: [],
    });

    const controller = new PlayerController(
      document.createElement("video"),
      () => {},
      () => {},
    );
    await controller.play({ workId: "w1", localQuality: { mode: "auto" }, remoteQuality: { mode: "auto" } });
    attachedEvents?.onReady();
    attachedEvents?.onPause();

    expect(updatePlay).toHaveBeenCalledWith("p1", expect.objectContaining({ bandwidthBps: 1_000_000 }));
    expect(JSON.parse(localStorage.getItem("kivo.bandwidth") ?? "null")?.bps).toBe(50_000_000);
    controller.dispose();
  });
});
