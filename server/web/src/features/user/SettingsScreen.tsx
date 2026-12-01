import { Trans, useLingui } from "@lingui/react/macro";
import { Fragment, type ReactNode, Suspense, useState } from "react";
import { SettingsLayout } from "@/components/SettingsLayout";
import { useDocumentTitle } from "@/components/useDocumentTitle";
import { type DeviceSettings, deviceSettings, saveDeviceSettings } from "@/lib/deviceSettings";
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
  DevicesSection,
  HomeSection,
  LibrariesSection,
  PlaybackSection,
  QualitySection,
  SubtitlesSection,
} from "./SettingsSections";

type Section = { id: string; label: ReactNode; content: ReactNode };

/**
 * Single ordered list of settings sections for both Web and TV.
 * Signed-in devices aren't offered on TV: a list of them is no use to a
 * remote, and they're managed from a browser.
 */
function settingsSections(device: DeviceProps): Section[] {
  return [
    { id: "account", label: <Trans>Account</Trans>, content: <AccountSection /> },
    ...(!isTv ? [{ id: "devices", label: <Trans>Signed-in devices</Trans>, content: <DevicesSection /> }] : []),
    { id: "playback", label: <Trans>Playback</Trans>, content: <PlaybackSection /> },
    { id: "audio", label: <Trans>Audio</Trans>, content: <AudioSection {...device} /> },
    { id: "subtitles", label: <Trans>Subtitles</Trans>, content: <SubtitlesSection {...device} /> },
    { id: "quality", label: <Trans>Quality</Trans>, content: <QualitySection {...device} /> },
    {
      id: "appearance",
      label: isTv ? <Trans>Display</Trans> : <Trans>Appearance</Trans>,
      content: <AppearanceSection {...device} />,
    },
    { id: "home", label: <Trans>Home</Trans>, content: <HomeSection /> },
    { id: "libraries", label: <Trans>Libraries</Trans>, content: <LibrariesSection /> },
    { id: "about", label: <Trans>About</Trans>, content: <AboutSection /> },
  ];
}

/**
 * Settings, from the user menu. It shows your account and where you're
 * signed in, then a section per topic, then the server's version. In each
 * section, "All your devices" holds your own settings, which every browser
 * and app you sign in on shares. "This browser" holds settings kept in this
 * browser alone. Each change saves at once and says nothing unless it
 * fails.
 */
export function SettingsScreen() {
  const { t } = useLingui();
  useDocumentTitle(t`Settings`);
  const device = useDeviceSettings();
  const sections = settingsSections(device);
  if (isTv) return <TvSettings sections={sections} />;
  return (
    <div className="px-4 py-6 sm:px-8">
      <section data-part="settings" aria-labelledby="settings-title" className="flex flex-col gap-8">
        <h1 id="settings-title" className="text-2xl font-semibold">
          <Trans>Settings</Trans>
        </h1>
        <SettingsLayout>
          {sections.map((s) => (
            <Fragment key={s.id}>{s.content}</Fragment>
          ))}
        </SettingsLayout>
      </section>
    </div>
  );
}

/**
 * Settings on TV, as TV platforms lay theirs out: the sections in a list on
 * the left, and the one focused there on the right. Moving down the list
 * shows each section; Right or OK goes into it, and Left comes back to the
 * section it left.
 */
function TvSettings({ sections }: { sections: Section[] }) {
  const { t } = useLingui();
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
      data-tv-fill=""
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

/** This browser's settings, and a way to change some of them, kept in the browser at once. */
function useDeviceSettings(): DeviceProps {
  const [device, setDevice] = useState(deviceSettings);
  const change = (patch: Partial<DeviceSettings>) => {
    const next = { ...device, ...patch };
    setDevice(next);
    saveDeviceSettings(next);
  };
  return { device, change };
}
