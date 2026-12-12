import { QueryClientProvider } from "@tanstack/react-query";
import { act, renderHook, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { bookIds } from "@/api/mocks/books";
import { currentUserQueries } from "@/api/users";
import { createQueryClient } from "@/app/queryClient";
import { audio, miniPlayer } from "@/test/player";
import { renderApp, screen } from "@/test/render";
import { http, mockIds, problem, sent, serveMockApi, server } from "@/test/server";
import { BookPlayerProvider } from "./BookPlayer";
import { useBookPlayback, useBookPlayer } from "./useBookPlayer";

const minute = 60_000;

function renderBookPlayer() {
  const api = serveMockApi();
  api.playsAsAsked = true;
  const first = api.works[bookIds.leviathan];
  const second = api.works[bookIds.hailMary];
  if (!first || !second) throw new Error("Missing sample books");
  const client = createQueryClient();
  client.setQueryData(currentUserQueries.current().queryKey, api.currentUser);
  const view = renderHook(() => ({ ...useBookPlayer(), ...useBookPlayback() }), {
    wrapper: ({ children }) => (
      <QueryClientProvider client={client}>
        <BookPlayerProvider>{children}</BookPlayerProvider>
      </QueryClientProvider>
    ),
  });
  return { ...view, first, second };
}

describe("Loading the book player", () => {
  it("starts only the latest book and chapter requested while loading", async () => {
    const { result, first, second } = renderBookPlayer();
    act(() => {
      result.current.play(first);
      result.current.play(second, minute);
    });
    await waitFor(() => expect(result.current.state.play?.workId).toBe(second.id));
    expect(sent("POST", "/plays").map((request) => request.body)).toMatchObject([
      { workId: second.id, positionMs: minute },
    ]);
  });

  it("honors a switch back to the loaded book before the next render", async () => {
    const { result, first, second } = renderBookPlayer();
    act(() => result.current.play(first));
    await waitFor(() => expect(result.current.state.status).toBe("playing"));
    act(() => {
      result.current.play(second);
      result.current.play(first, minute);
    });
    expect(result.current.book?.id).toBe(first.id);
    await waitFor(() => expect(result.current.state.play?.workId).toBe(first.id));
    await waitFor(() => expect(result.current.state.positionMs).toBe(minute));
    expect(sent("POST", "/plays")).toHaveLength(1);
  });

  it("starts a replacement only once when picked twice", async () => {
    const { result, first, second } = renderBookPlayer();
    act(() => result.current.play(first));
    await waitFor(() => expect(result.current.state.status).toBe("playing"));
    act(() => {
      result.current.play(second);
      result.current.play(second, minute);
    });
    await waitFor(() => expect(result.current.state.play?.workId).toBe(second.id));
    expect(sent("POST", "/plays")).toHaveLength(2);
    expect(result.current.state.positionMs).toBe(minute);
  });

  it("seeks to the requested chapter when the audio becomes ready", async () => {
    const { result, first } = renderBookPlayer();
    vi.spyOn(audio(), "load").mockImplementationOnce(() => {});
    act(() => result.current.play(first));
    await waitFor(() => expect(result.current.state.play?.workId).toBe(first.id));
    act(() => {
      result.current.play(first, minute);
      audio().dispatchEvent(new Event("loadedmetadata"));
    });
    expect(audio().currentTime).toBe(60);
    expect(sent("POST", "/plays")).toHaveLength(1);
  });

  it("discards a pending start on sign-out", async () => {
    const { result, first, unmount } = renderBookPlayer();
    act(() => result.current.play(first));
    unmount();
    await vi.dynamicImportSettled();
    expect(sent("POST", "/plays")).toHaveLength(0);
  });

  it("discards a pending start when closed", async () => {
    const { result, first } = renderBookPlayer();
    act(() => {
      result.current.play(first);
      result.current.close();
    });
    await vi.dynamicImportSettled();
    const command = vi.fn();
    result.current.run(command);
    expect(command).not.toHaveBeenCalled();
    expect(sent("POST", "/plays")).toHaveLength(0);
    expect(result.current.book).toBeUndefined();
  });
});

describe("Audio player", () => {
  it("plays a book from its page in the mini player, which stays while browsing", async () => {
    serveMockApi();
    const { user, router } = renderApp(`/works/${bookIds.leviathan}`);
    await user.click(await screen.findByRole("button", { name: "Play" }));
    await waitFor(() => expect(sent("POST", "/plays")).toHaveLength(1));
    expect(sent("POST", "/plays")[0]?.body).toMatchObject({ workId: bookIds.leviathan });
    expect(sent("POST", "/plays")[0]?.body).not.toHaveProperty("positionMs");

    await waitFor(() =>
      expect(within(miniPlayer() as HTMLElement).getByRole("button", { name: "Pause" })).toBeEnabled(),
    );
    const dock = miniPlayer() as HTMLElement;
    expect(dock).toHaveTextContent("Leviathan Wakes");
    expect(dock.querySelector('[data-part="mini-player-chapter"]')).toHaveTextContent("01 - Opening Credits");
    expect(audio().getAttribute("src")).toMatch(/files\/0$/);

    await router.navigate({ to: "/" });
    await screen.findByRole("heading", { name: "Continue Listening" });
    expect(miniPlayer()).toHaveTextContent("Leviathan Wakes");
    expect(sent("POST", "/plays/{id}/stop")).toHaveLength(0);
  });

  it("resumes with the time left, and starts at a chapter from the book's page", async () => {
    serveMockApi();
    const { user } = renderApp(`/works/${bookIds.hailMary}`);
    expect(await screen.findByRole("button", { name: "Resume" })).toBeInTheDocument();
    expect(screen.getByText("8 hr 5 min left")).toBeInTheDocument();

    await user.click(screen.getByRole("button", { name: "Play from Chapter 2" }));
    await waitFor(() => expect(sent("POST", "/plays")).toHaveLength(1));
    // Thirty chapters are spread over 970 minutes, so the third starts at 64m 40s.
    expect(sent("POST", "/plays")[0]?.body).toMatchObject({ workId: bookIds.hailMary, positionMs: 3_880_000 });
  });

  it("moves by chapter across a book's files and sets the user's speed in Now Playing", async () => {
    serveMockApi();
    const { user } = renderApp(`/works/${bookIds.leviathan}`);
    await user.click(await screen.findByRole("button", { name: "Play" }));
    await waitFor(() =>
      expect(within(miniPlayer() as HTMLElement).getByRole("button", { name: "Pause" })).toBeEnabled(),
    );
    await user.click(screen.getByRole("button", { name: "Now Playing: Leviathan Wakes" }));

    const sheet = await screen.findByRole("dialog", { name: "Now Playing" });
    expect(within(sheet).getByText("Narrated by Jefferson Mays")).toBeInTheDocument();
    expect(within(sheet).getByText("Chapter 1 of 3")).toBeInTheDocument();
    // The seek bar spans the chapter playing, which is the two-minute opening credits.
    expect(within(sheet).getByRole("slider", { name: "Seek in the chapter" })).toHaveAttribute(
      "max",
      String(2 * minute),
    );

    // Next is the second file's start.
    await user.click(within(sheet).getByRole("button", { name: "Next chapter" }));
    await waitFor(() => expect(audio().getAttribute("src")).toMatch(/files\/1$/));
    await waitFor(() => expect(within(sheet).getByText("Chapter 2 of 3")).toBeInTheDocument());

    // A chapter from the list.
    await user.click(within(sheet).getByRole("button", { name: /03 - Chapter 2/ }));
    await waitFor(() => expect(audio().getAttribute("src")).toMatch(/files\/2$/));

    await user.click(within(sheet).getByRole("button", { name: /Speed/ }));
    await user.click(await screen.findByRole("option", { name: "1.5×" }));
    await waitFor(() => expect(sent("PATCH", "/users/me")).toHaveLength(1));
    expect(sent("PATCH", "/users/me")[0]?.body).toEqual({ playback: { bookSpeed: 1.5 } });
    expect(audio().playbackRate).toBe(1.5);
    expect(audio().defaultPlaybackRate).toBe(1.5);
  });

  it("says why a book can't play here", async () => {
    serveMockApi();
    server.use(http.post("/api/v1/plays", () => problem(409, "notPlayable", { reason: "fileUnplayable" })));
    const { user } = renderApp(`/works/${bookIds.churn}`);
    await user.click(await screen.findByRole("button", { name: "Play" }));
    expect(await within(miniPlayer() as HTMLElement).findByRole("alert")).toHaveTextContent(/can.t play the file/i);
  });

  it("stops the book, keeping its place, when a video plays", async () => {
    serveMockApi();
    const { user, router } = renderApp(`/works/${bookIds.leviathan}`);
    await user.click(await screen.findByRole("button", { name: "Play" }));
    await waitFor(() =>
      expect(within(miniPlayer() as HTMLElement).getByRole("button", { name: "Pause" })).toBeEnabled(),
    );
    await router.navigate({ to: "/watch/$workId", params: { workId: mockIds.dunePartTwo } });
    await waitFor(() => expect(miniPlayer()).toBeNull());
    await waitFor(() => expect(sent("POST", "/plays/{id}/stop")).toHaveLength(1));
  });
});
