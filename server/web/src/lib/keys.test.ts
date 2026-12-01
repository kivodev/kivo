import { describe, expect, it } from "vitest";
import { focusHandles, keyName } from "./keys";

describe("keyName", () => {
  it("names every Back GoBack", () => {
    for (const event of [
      { key: "GoBack", keyCode: 0 },
      { key: "BrowserBack", keyCode: 166 },
      { key: "Escape", keyCode: 27 },
      { key: "XF86Back", keyCode: 10009 },
      { key: "Unidentified", keyCode: 10009 },
      { key: "Unidentified", keyCode: 461 },
    ]) {
      expect(keyName(event, true)).toBe("GoBack");
    }
    expect(keyName({ key: "Enter", keyCode: 13 }, true)).toBe("Enter");
  });

  it("names a remote's media keys and Info by their key codes", () => {
    const named = (keyCode: number) => keyName({ key: "Unidentified", keyCode }, true);
    expect([19, 412, 413, 415, 417, 457, 10232, 10233, 10252].map(named)).toEqual([
      "MediaPause",
      "MediaRewind",
      "MediaStop",
      "MediaPlay",
      "MediaFastForward",
      "Info",
      "MediaTrackPrevious",
      "MediaTrackNext",
      "MediaPlayPause",
    ]);
    expect(keyName({ key: "Pause", keyCode: 19 }, false)).toBe("Pause");
  });

  it("keeps a computer's Escape apart from Back", () => {
    expect(keyName({ key: "Escape", keyCode: 27 }, false)).toBe("Escape");
    expect(keyName({ key: "BrowserBack", keyCode: 166 }, false)).toBe("GoBack");
  });
});

describe("focusHandles", () => {
  it("gives arrows to sliders, and Enter and Space to buttons", () => {
    document.body.innerHTML = `<div role="slider"><input type="range" /></div><button>Play</button><div id="plain"></div>`;
    const range = document.querySelector("input");
    const button = document.querySelector("button");
    expect(focusHandles(range, "ArrowLeft")).toBe(true);
    expect(focusHandles(range, " ")).toBe(false);
    expect(focusHandles(button, "Enter")).toBe(true);
    expect(focusHandles(button, "ArrowLeft")).toBe(false);
    expect(focusHandles(document.getElementById("plain"), " ")).toBe(false);
    expect(focusHandles(null, " ")).toBe(false);
  });

  it("gives a field every key but Up and Down, a checkbox only Enter and Space, and a menu everything", () => {
    document.body.innerHTML = `<input id="text" /><input id="check" type="checkbox" /><div role="menu"><div id="item" role="menuitem"></div></div>`;
    const text = document.getElementById("text");
    const check = document.getElementById("check");
    expect(focusHandles(text, "ArrowLeft")).toBe(true);
    expect(focusHandles(text, "f")).toBe(true);
    expect(focusHandles(text, "ArrowDown")).toBe(false);
    expect(focusHandles(check, " ")).toBe(true);
    expect(focusHandles(check, "ArrowRight")).toBe(false);
    expect(focusHandles(document.getElementById("item"), "ArrowDown")).toBe(true);
  });
});
