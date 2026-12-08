import type { ReactNode } from "react";
import { TvExitOnBack } from "./ExitDialog";
import { Logo } from "./Logo";

type Props = {
  /** Renders the Kivo logo at the top of the panel. Pass `false` when the content places the logo itself. */
  logo?: boolean;
  /** Extra classes for the panel card, such as a wider TV layout. */
  panelClassName?: string;
  children: ReactNode;
};

/** Centered full-viewport shell used by sign-in, invite, device-link, and server-address screens. */
export function AuthPanel({ logo = true, panelClassName, children }: Props) {
  return (
    <main className="flex min-h-dvh items-center justify-center bg-bg p-4 tv:px-(--layout-tv-overscan-x) tv:py-(--layout-tv-overscan-y)">
      <TvExitOnBack />
      <div
        data-part="auth-panel"
        className={`w-full max-w-form rounded-lg border border-border bg-surface p-8 shadow-overlay tv:p-12 ${panelClassName ?? ""}`}
      >
        {logo && <Logo className="mb-6 h-7" />}
        {children}
      </div>
    </main>
  );
}
