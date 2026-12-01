// Generic DOM and TV remote key helpers shared across spatial navigation,
// Back handling, the player, and feature screens.

/** Back on a remote: 461 on webOS and 10009 on Tizen. These, and Escape on a TV's keyboard, become GoBack. */
const backKeyCodes = new Set([461, 10009]);

/**
 * The media keys and Info on webOS and Tizen remotes, by key code. Both
 * report most of these as "Unidentified" or with no key name, and Tizen's
 * previous, next and Play/Pause are 10232, 10233 and 10252.
 */
const remoteKeyCodes: Record<number, string> = {
  19: "MediaPause",
  412: "MediaRewind",
  413: "MediaStop",
  415: "MediaPlay",
  417: "MediaFastForward",
  457: "Info",
  10232: "MediaTrackPrevious",
  10233: "MediaTrackNext",
  10252: "MediaPlayPause",
};

/**
 * A key event's key, with every Back key named GoBack. On a remote, the
 * media keys and Info are named by their key codes. On a computer, Escape
 * keeps its own name.
 */
export function keyName({ key, keyCode }: { key: string; keyCode: number }, remote: boolean): string {
  if (key === "BrowserBack" || key === "XF86Back" || backKeyCodes.has(keyCode)) return "GoBack";
  if (remote && remoteKeyCodes[keyCode]) return remoteKeyCodes[keyCode];
  if (key === "Escape" && remote) return "GoBack";
  return key;
}

/**
 * Whether the focused element handles a key itself, named as
 * KeyboardEvent.key names it, so the player and the TV's spatial navigation
 * leave the key to it. A menu or list box keeps every key, and a slider its
 * arrows. A field keeps every key but Up and Down, which leave it. A
 * checkbox or radio button keeps Enter and Space, so the arrows move focus
 * rather than the choice, and so does anything else that can be pressed.
 */
export function focusHandles(target: EventTarget | null, key: string): boolean {
  if (!(target instanceof Element)) return false;
  if (target.closest("[role=menu], [role=listbox]")) return true;
  if (target.closest("[role=slider], input[type=range]")) return key.startsWith("Arrow");
  const press = key === "Enter" || key === " ";
  if (target.closest("input[type=checkbox], input[type=radio]")) return press;
  if (target.closest("input, textarea, select, [contenteditable=true]"))
    return key !== "ArrowUp" && key !== "ArrowDown";
  return press && target.closest("a[href], button, [role=button]") !== null;
}
