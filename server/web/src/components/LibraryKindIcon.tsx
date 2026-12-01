import { Plural } from "@lingui/react/macro";
import { Icon, type IconName } from "./Icon";

const icons: Record<string, IconName> = { movies: "film", shows: "tv", videos: "video", audiobooks: "book" };

export function LibraryKindIcon({ kind, className }: { kind: string; className?: string }) {
  return <Icon name={icons[kind] ?? "folder"} className={className} />;
}

/** "237 movies", by the library's kind. */
export function LibraryItemCount({ count, kind }: { count: number; kind: string }) {
  switch (kind) {
    case "movies":
      return <Plural value={count} one="# movie" other="# movies" />;
    case "shows":
      return <Plural value={count} one="# show" other="# shows" />;
    case "videos":
      return <Plural value={count} one="# video" other="# videos" />;
    case "audiobooks":
      return <Plural value={count} one="# book" other="# books" />;
    default:
      return <Plural value={count} one="# item" other="# items" />;
  }
}
