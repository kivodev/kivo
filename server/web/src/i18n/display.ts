import { useLingui } from "@lingui/react/macro";
import display from "@shared/display/en.json";
import media from "@shared/display/media.json";

// The display tables that the server and the native apps share: methods,
// subtitle kinds, reason texts, track words and formats (display), and
// codec, container and channel names (media).
export { display, media };

/** A display table's entry for key, or undefined when it has none. */
export const lookup = <T>(table: Record<string, T>, key: string): T | undefined =>
  Object.hasOwn(table, key) ? table[key] : undefined;

/** Names for what a client runs on, such as "Android TV". A platform this client doesn't know has none. */
export function usePlatformName(): (platform: string | undefined) => string | undefined {
  const { t } = useLingui();
  const names: Record<string, string> = {
    androidTv: t`Android TV`,
    appleTv: t`Apple TV`,
    iPhone: t`iPhone`,
    iPad: t`iPad`,
    androidPhone: t`Android phone`,
    browser: t`Browser`,
  };
  return (platform) => (platform === undefined ? undefined : names[platform]);
}
