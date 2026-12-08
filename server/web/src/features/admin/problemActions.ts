import { useLingui } from "@lingui/react/macro";
import type { ActivityGroup } from "@/api/schemas";

/**
 * The admin page that fixes a problem, with the page's filter and the word
 * for a link to it.
 */
export type ProblemAction = {
  page:
    | "/admin/libraries"
    | "/admin/logs"
    | "/admin/settings/general"
    | "/admin/settings/transcoding"
    | "/admin/activity";
  search?: { show: ActivityGroup };
  link?: string;
};

/**
 * The admin link for each problem code the server raises that can be fixed
 * in the UI. A code with no in-app fix returns undefined.
 */
export function useProblemActions(): (code: string) => ProblemAction | undefined {
  const { t } = useLingui();
  const actions: Record<string, ProblemAction> = {
    folderUnreachable: { page: "/admin/libraries" },
    openSubtitlesNoKey: { page: "/admin/settings/general" },
    openSubtitlesAccountRejected: { page: "/admin/settings/general" },
    gpuUnusable: { page: "/admin/settings/transcoding" },
    noAccelerator: { page: "/admin/settings/transcoding" },
    acceleratorMissing: { page: "/admin/settings/transcoding" },
    gpuFailed: { page: "/admin/settings/transcoding" },
    cpuFailed: { page: "/admin/logs" },
    signInsFailed: { page: "/admin/activity", search: { show: "signIns" }, link: t`Review` },
  };
  return (code) => {
    if (code in actions) return actions[code];
    // Provider problems are named after the provider, such as
    // openSubtitlesKeyRejected. TMDb keys live in server config rather than
    // General settings, so they have no UI link.
    if (code !== "tmdbKeyRejected" && code.endsWith("KeyRejected")) return { page: "/admin/settings/general" };
    return undefined;
  };
}
