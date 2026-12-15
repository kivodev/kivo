import { useLingui } from "@lingui/react/macro";
import type { HomeLayoutRow, HomeRow } from "@/api/schemas";

/** The title of a Home row, in the editor as on Home. */
export function useHomeRowTitle() {
  const { t } = useLingui();
  return (row: HomeRow | HomeLayoutRow): string => {
    switch (row.kind) {
      case "continueWatching":
        return t`Continue Watching`;
      case "continueListening":
        return t`Continue Listening`;
      case "list":
        return row.list?.name ?? "";
      default: {
        const name = row.library?.name;
        return name ? t`Recently Added in ${name}` : t`Recently Added`;
      }
    }
  };
}
