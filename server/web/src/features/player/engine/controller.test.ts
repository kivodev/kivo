import { afterEach, describe, expect, it, vi } from "vitest";
import { retryPlayWithTranscoding } from "@/api/playback";
import type { PlayStarted } from "@/api/schemas";
import { PlayerController } from "./controller";
import type { Engine, EngineEvents } from "./engineTypes";

const startPlay = vi.fn<() => Promise<PlayStarted>>();
const sendPlayHeartbeat = vi.fn().mockResolvedValue(undefined);
const stopPlay = vi.fn().mockResolvedValue(undefined);
const playMedia = vi.fn<Engine["play"]>().mockResolvedValue(undefined);
const onAttach = vi.fn<(events: EngineEvents) => void>();
let engineBandwidth: number | undefined;
let attachedEvents: EngineEvents | undefined;

vi.mock("@/api/playback", () => ({
  startPlay: (...args: unknown[]) => startPlay(...(args as [])),
  sendPlayHeartbeat: (...args: unknown[]) => sendPlayHeartbeat(...args),
  stopPlay: (...args: unknown[]) => stopPlay(...args),
  retryPlayWithTranscoding: vi.fn(),
  subtitlesOff: "off",
}));

vi.mock("./capabilities", () => ({
  capabilityReport: vi.fn().mockResolvedValue({}),
}));

vi.mock("./engine", () => ({
  attachEngine: (_media: HTMLMediaElement, _play: PlayStarted, events: EngineEvents): Promise<Engine> => {
    attachedEvents = events;
    onAttach(events);
    return Promise.resolve({
      kind: "hlsjs",
      positionMs: () => 60_000,
      seek: () => {},
      paused: () => false,
      ended: () => false,
      play: playMedia,
      pause: () => {},
      bandwidthBps: () => engineBandwidth,
      showSubtitle: () => {},
      destroy: () => {},
    });
  },
}));

describe("PlayerController", () => {
  const play: PlayStarted = {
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
  };

  afterEach(() => {
    localStorage.clear();
    vi.clearAllMocks();
    engineBandwidth = undefined;
    attachedEvents = undefined;
  });

  it("reloads media once without unpausing or requesting a transcode", async () => {
    startPlay.mockResolvedValueOnce(play);
    const controller = new PlayerController(document.createElement("video"), vi.fn(), vi.fn());
    await controller.play({ workId: "w1" }, { paused: true });
    const lost = { code: "networkError", detail: "timeout" } as const;
    attachedEvents?.onFailure(lost);
    await vi.waitFor(() => expect(onAttach).toHaveBeenCalledTimes(2));
    attachedEvents?.onReady();
    expect(playMedia).not.toHaveBeenCalled();
    expect(startPlay).toHaveBeenCalledTimes(1);
    expect(retryPlayWithTranscoding).not.toHaveBeenCalled();
    controller.dispose();
  });

  it("reports exhausted network retries without transcoding", async () => {
    startPlay.mockResolvedValueOnce(play);
    const dispatch = vi.fn();
    const controller = new PlayerController(document.createElement("video"), dispatch, vi.fn());
    await controller.play({ workId: "w1" });
    attachedEvents?.onReady();
    attachedEvents?.onFailure({ code: "networkError", detail: "timeout", networkRetriesExhausted: true });
    await vi.waitFor(() => expect(stopPlay).toHaveBeenCalled());
    expect(retryPlayWithTranscoding).not.toHaveBeenCalled();
    expect(dispatch).toHaveBeenLastCalledWith({
      type: "fail",
      failure: { kind: "problem", code: "network" },
      detail: "timeout",
    });
    controller.dispose();
  });

  it("offers the saved position and sends the chosen revision only after confirmation", async () => {
    const progress = { played: false, positionMs: 240_000, progressRevision: 3 };
    startPlay.mockResolvedValueOnce(play);
    sendPlayHeartbeat.mockRejectedValueOnce({ status: 409, code: "progressConflict", progress });
    const dispatch = vi.fn();
    const controller = new PlayerController(document.createElement("video"), dispatch, vi.fn());
    await controller.play({ workId: "w1" });
    attachedEvents?.onReady();
    attachedEvents?.onPause();
    await vi.waitFor(() => expect(dispatch).toHaveBeenCalledWith({ type: "progressConflict", progress }));
    expect(sendPlayHeartbeat).toHaveBeenCalledTimes(1);
    controller.resolveProgress(progress, false);
    expect(sendPlayHeartbeat).toHaveBeenLastCalledWith("p1", expect.objectContaining({ positionMs: 60_000 }), 3);
    controller.dispose();
  });

  it("restarts a missing play at the last position without changing delivery settings", async () => {
    startPlay.mockResolvedValueOnce(play).mockResolvedValueOnce({ ...play, id: "next" });
    sendPlayHeartbeat.mockRejectedValueOnce({ status: 404, code: "notFound" });
    const controller = new PlayerController(document.createElement("video"), vi.fn(), vi.fn());
    await controller.play({ workId: "w1" });
    attachedEvents?.onReady();
    attachedEvents?.onFailure({ code: "networkError", detail: "missing", networkRetriesExhausted: true });
    await vi.waitFor(() => expect(startPlay).toHaveBeenCalledTimes(2));
    expect(startPlay).toHaveBeenLastCalledWith(expect.objectContaining({ positionMs: 60_000, versionId: "v1" }), "p1");
    expect(retryPlayWithTranscoding).not.toHaveBeenCalled();
    controller.dispose();
  });

  it("honors a pause before the server responds, even if the engine is ready during attachment", async () => {
    startPlay.mockResolvedValueOnce(play);
    onAttach.mockImplementationOnce((events) => events.onReady());
    const controller = new PlayerController(document.createElement("video"), vi.fn(), vi.fn());
    const loading = controller.play({ workId: "w1" });
    controller.pause();
    await loading;
    expect(playMedia).not.toHaveBeenCalled();
    controller.resume();
    expect(playMedia).toHaveBeenCalledTimes(1);
    controller.dispose();
  });

  it("waits for readiness when resuming a paused start", async () => {
    startPlay.mockResolvedValueOnce(play);
    const controller = new PlayerController(document.createElement("video"), vi.fn(), vi.fn());
    await controller.play({ workId: "w1" }, { paused: true });
    controller.resume();
    expect(playMedia).not.toHaveBeenCalled();
    attachedEvents?.onReady();
    expect(playMedia).toHaveBeenCalledTimes(1);
    controller.dispose();
  });

  it("ignores a rejected start from a replaced engine but reports a current rejection", async () => {
    startPlay.mockResolvedValueOnce(play).mockResolvedValueOnce({ ...play, id: "next" });
    let rejectStart!: () => void;
    playMedia.mockReturnValueOnce(
      new Promise<void>((_, reject) => {
        rejectStart = reject;
      }),
    );
    const dispatch = vi.fn();
    const controller = new PlayerController(document.createElement("video"), dispatch, vi.fn());
    await controller.play({ workId: "w1" });
    attachedEvents?.onReady();
    await controller.retry();
    attachedEvents?.onReady();
    dispatch.mockClear();
    rejectStart();
    await Promise.resolve();
    expect(dispatch).not.toHaveBeenCalled();

    playMedia.mockRejectedValueOnce(new Error("play refused"));
    controller.resume();
    await Promise.resolve();
    expect(dispatch).toHaveBeenCalledWith({ type: "pause" });
    controller.dispose();
  });

  it("reports only in-place track changes on heartbeats, until the next play", async () => {
    const tracks: PlayStarted["tracks"] = [
      { type: "audio", trackId: "en", selected: true },
      { type: "audio", trackId: "fr", delivery: "file" },
      { type: "subtitle", trackId: "en", selected: true, delivery: "stream" },
      { type: "subtitle", trackId: "off", delivery: "none" },
    ];
    startPlay.mockResolvedValueOnce({ ...play, tracks }).mockResolvedValueOnce({ ...play, tracks, id: "next" });
    const controller = new PlayerController(document.createElement("video"), vi.fn(), vi.fn());
    await controller.play({ workId: "w1" });
    attachedEvents?.onReady();
    await controller.chooseAudio("en");
    await controller.chooseSubtitle("en");
    expect(sendPlayHeartbeat).not.toHaveBeenCalled();

    const defaults = expect.objectContaining({ audioTrackId: undefined, subtitleTrackId: undefined });
    attachedEvents?.onPause();
    expect(sendPlayHeartbeat).toHaveBeenLastCalledWith("p1", defaults);
    await controller.chooseAudio("fr");
    await controller.chooseSubtitle("off");
    expect(sendPlayHeartbeat).toHaveBeenLastCalledWith(
      "p1",
      expect.objectContaining({
        audioTrackId: "fr",
        subtitleTrackId: "off",
      }),
    );

    await controller.chooseVersion("v2");
    attachedEvents?.onReady();
    attachedEvents?.onPause();
    expect(sendPlayHeartbeat).toHaveBeenLastCalledWith("next", defaults);
    controller.dispose();
  });

  it("keeps the subtitle when a second quality choice overtakes the first", async () => {
    let finishFirst!: (play: PlayStarted) => void;
    const pending = new Promise<PlayStarted>((resolve) => {
      finishFirst = resolve;
    });
    startPlay
      .mockResolvedValueOnce({ ...play, tracks: [{ type: "subtitle", trackId: "en", selected: true }] })
      .mockReturnValueOnce(pending)
      .mockResolvedValueOnce({ ...play, id: "latest" });
    const controller = new PlayerController(
      document.createElement("video"),
      () => {},
      () => {},
    );
    await controller.play({ workId: "w1" });
    const first = controller.chooseQuality({ mode: "limit", maxBitrateBps: 2_000_000 });
    await controller.chooseQuality({ mode: "limit", maxBitrateBps: 4_000_000 });
    finishFirst({ ...play, id: "late" });
    await first;

    expect(startPlay).toHaveBeenLastCalledWith(expect.objectContaining({ subtitleTrackId: "en" }));
    expect(controller.started?.id).toBe("latest");
    controller.dispose();
  });

  it("keeps the measured bandwidth instead of overwriting it with the engine's estimate on remote heartbeats", async () => {
    localStorage.setItem("kivo.bandwidth", JSON.stringify({ bps: 50_000_000, at: Date.now() }));
    engineBandwidth = 1_000_000;
    startPlay.mockResolvedValueOnce(play);

    const controller = new PlayerController(
      document.createElement("video"),
      () => {},
      () => {},
    );
    await controller.play({ workId: "w1", localQuality: { mode: "auto" }, remoteQuality: { mode: "auto" } });
    attachedEvents?.onReady();
    attachedEvents?.onPause();

    expect(sendPlayHeartbeat).toHaveBeenCalledWith("p1", expect.objectContaining({ bandwidthBps: 1_000_000 }));
    expect(JSON.parse(localStorage.getItem("kivo.bandwidth") ?? "null")?.bps).toBe(50_000_000);
    controller.dispose();
  });
});
