import { Trans, useLingui } from "@lingui/react/macro";
import { Link } from "@tanstack/react-router";
import { type ReactNode, Suspense, useState } from "react";
import { SettingsLayout, SettingsSection } from "@/components/SettingsLayout";
import { useDocumentTitle } from "@/components/useDocumentTitle";
import { useTvBack } from "@/tv/back";
import { isTv } from "@/tv/flag";
import { TvFocusGroup, useTvFocusable } from "@/tv/focus";
import { currentTvFocus, focusTv, isTvFocusIn } from "@/tv/spatial";

import {
  AboutSection,
  AccountSection,
  AppearanceSection,
  AudioSection,
  type DeviceProps,
  HomeSection,
  LibrariesSection,
  PlaybackSection,
  QualitySection,
  SubtitlesSection,
  useDeviceSettings,
} from "./SettingsSections";

export function SettingsScreen() {
  const { t } = useLingui();
  useDocumentTitle(t`Settings`);
  const device = useDeviceSettings();
  if (isTv) return <TvSettings {...device} />;
  return (
    <div className="px-4 py-6 sm:px-8">
      <section data-part="settings" aria-labelledby="settings-title" className="flex flex-col gap-8">
        <h1 id="settings-title" className="text-2xl font-semibold">
          <Trans>Settings</Trans>
        </h1>
        <div className="flex flex-col gap-8 xl:flex-row xl:items-start">
          <nav
            aria-label={t`Settings sections`}
            className="flex flex-wrap gap-1 xl:sticky xl:top-6 xl:w-48 xl:shrink-0 xl:flex-col"
          >
            {[
              ["account", t`Account`],
              ["home", t`Home & Libraries`],
              ["playback", t`Playback`],
              ["audio", t`Audio`],
              ["subtitles", t`Subtitles`],
              ["appearance", t`Appearance`],
              ["about", t`About`],
            ].map(([id, label]) => (
              <Link
                key={id}
                to="/settings"
                hash={id}
                className="rounded-md px-3 py-2 text-sm font-medium text-text-muted hover:bg-surface hover:text-text"
              >
                {label}
              </Link>
            ))}
          </nav>
          <div className="w-full min-w-0">
            <SettingsLayout>
              <AccountSection />
              <SettingsSection id="home" title={<Trans>Home &amp; Libraries</Trans>}>
                <HomeSection />
                <LibrariesSection />
              </SettingsSection>
              <SettingsSection id="playback" title={<Trans>Playback</Trans>}>
                <PlaybackSection />
                <QualitySection {...device} />
              </SettingsSection>
              <AudioSection {...device} />
              <SubtitlesSection {...device} />
              <AppearanceSection {...device} />
              <AboutSection />
            </SettingsLayout>
          </div>
        </div>
      </section>
    </div>
  );
}

/**
 * Settings on TV, as TV platforms lay theirs out: the sections in a list on
 * the left, and the one focused there on the right. Moving down the list
 * shows each section; Right or OK goes into it, and Left comes back to the
 * section it left. Signed-in devices aren't here: a list of them is no use
 * to a remote, and they're managed from a browser.
 */
function TvSettings(device: DeviceProps) {
  const { t } = useLingui();
  const sections: { id: string; label: ReactNode; content: ReactNode }[] = [
    { id: "account", label: <Trans>Account</Trans>, content: <AccountSection /> },
    { id: "playback", label: <Trans>Playback</Trans>, content: <PlaybackSection /> },
    { id: "audio", label: <Trans>Audio</Trans>, content: <AudioSection {...device} /> },
    { id: "subtitles", label: <Trans>Subtitles</Trans>, content: <SubtitlesSection {...device} /> },
    { id: "quality", label: <Trans>Quality</Trans>, content: <QualitySection {...device} /> },
    { id: "appearance", label: <Trans>Display</Trans>, content: <AppearanceSection {...device} /> },
    { id: "home", label: <Trans>Home</Trans>, content: <HomeSection /> },
    { id: "libraries", label: <Trans>Libraries</Trans>, content: <LibrariesSection /> },
    { id: "about", label: <Trans>About</Trans>, content: <AboutSection /> },
  ];
  const [shown, setShown] = useState("account");
  const current = sections.find((s) => s.id === shown) ?? sections[0];
  // Back from a setting goes to its section in the list, and from the list
  // on to the shell's Back.
  useTvBack(() => {
    const focus = currentTvFocus();
    if (focus === undefined || !isTvFocusIn(focus, "settings:pane")) return false;
    focusTv(`settings:section:${shown}`);
  });
  return (
    // Up and Down stop at each pane's ends, rather than going on into the
    // other pane or the rail. The list stays put as a long section scrolls.
    <section data-part="settings" aria-labelledby="settings-title" className="flex gap-10 px-4 py-6 sm:px-8">
      <TvFocusGroup
        focusKey="settings:sections"
        as="nav"
        label={t`Settings sections`}
        trap={["up", "down"]}
        className="sticky top-(--layout-tv-overscan-y) flex w-60 shrink-0 flex-col gap-1 self-start"
      >
        <h1 id="settings-title" className="mb-4 text-2xl font-semibold">
          <Trans>Settings</Trans>
        </h1>
        {sections.map((s, i) => (
          <SectionEntry key={s.id} id={s.id} first={i === 0} shown={s.id === shown} onShow={() => setShown(s.id)}>
            {s.label}
          </SectionEntry>
        ))}
      </TvFocusGroup>
      <div aria-hidden className="w-px shrink-0 bg-border" />
      <TvFocusGroup
        focusKey="settings:pane"
        part="settings-pane"
        trap={["up", "down"]}
        className="max-w-(--layout-settings-width) min-w-0 flex-1"
      >
        {/* A section that waits for its data waits here, beside the list, not over the whole screen. */}
        <Suspense fallback={null}>{current?.content}</Suspense>
      </TvFocusGroup>
    </section>
  );
}

/** A section in the TV's list. Focus shows it; OK goes into it. */
function SectionEntry({
  id,
  first,
  shown,
  onShow,
  children,
}: {
  id: string;
  first: boolean;
  shown: boolean;
  onShow: () => void;
  children: ReactNode;
}) {
  const enter = () => focusTv("settings:pane");
  const { ref, attributes } = useTvFocusable<HTMLButtonElement>({
    focusKey: `settings:section:${id}`,
    onFocus: onShow,
    onPress: enter,
  });
  return (
    <button
      ref={ref}
      type="button"
      {...attributes}
      data-tv-focus="button"
      data-tv-autofocus={first || undefined}
      data-part="settings-section-entry"
      aria-current={shown ? "true" : undefined}
      onClick={enter}
      className={`flex h-10 items-center rounded-md px-4 text-left font-medium focus:bg-text focus:text-bg ${
        shown ? "bg-surface-hover text-text" : "text-text-muted"
      }`}
    >
      {children}
    </button>
  );
}
