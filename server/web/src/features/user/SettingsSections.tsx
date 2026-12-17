import { Trans, useLingui } from "@lingui/react/macro";
import { useSuspenseQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import { homeQueries, homeRowKinds, useResetHomeLayout, useSaveHomeLayout } from "@/api/home";
import { libraryQueries, useSaveLibraryLayout } from "@/api/libraries";
import { errorCode } from "@/api/problem";
import type { HomeLayoutRow, PlaybackPreferencesUpdate, SubtitleMode } from "@/api/schemas";
import { serverQueries, useQualityLadder } from "@/api/server";
import { useChangeServer } from "@/api/session";
import { currentUserQueries, useUpdateCurrentUser } from "@/api/users";
import { Button } from "@/components/Button";
import { ConfirmDialog } from "@/components/ConfirmDialog";
import { Select } from "@/components/Select";
import { ServerAddress, serverAddress } from "@/components/ServerAddress";
import { SettingsCard, SettingsRow, SettingsSection } from "@/components/SettingsLayout";
import { Switch } from "@/components/Switch";
import { channelLayout } from "@/components/trackLabels";
import { formatBitrate, formatRung } from "@/i18n/format";
import { describeProblem } from "@/i18n/problems";
import { trackLanguages } from "@/i18n/trackLanguages";
import {
  type AudioChannels,
  type DeviceSettings,
  deviceSettings,
  type SubtitleBackground,
  type SubtitleSize,
  saveDeviceSettings,
  type ThemeName,
} from "@/lib/deviceSettings";
import { qualityKey, qualityOf } from "@/lib/quality";
import { isPackaged, isTv } from "@/tv/flag";
import { TvFocusable } from "@/tv/focus";
import { ChangePasswordDialog } from "./ChangePasswordDialog";
import { CreditsDialog } from "./CreditsDialog";
import { HomeRowOrder, HomeRowsTv } from "./HomeRowOrder";
import { LibraryOrder, LibraryPins } from "./LibraryOrder";
import { Sessions, SignOutHereButton } from "./Sessions";
import { TvVersions } from "./TvVersions";

// The settings page's sections, which the web and TV layouts both show.

// Select IDs for the languages' defaults.
const original = "original";
const serverLanguage = "server";

/** This browser's settings, and a way to change some of them, kept in the browser at once. */
export function useDeviceSettings() {
  const [device, setDevice] = useState(deviceSettings);
  const change = (patch: Partial<DeviceSettings>) => {
    const next = { ...device, ...patch };
    setDevice(next);
    saveDeviceSettings(next);
  };
  return { device, change };
}

export type DeviceProps = ReturnType<typeof useDeviceSettings>;

/** A setting's value in a row that only shows it. */
function Value({ children }: { children: string }) {
  return <span className="truncate text-sm text-text-muted">{children}</span>;
}

export function AccountSection() {
  const { t } = useLingui();
  const username = useSuspenseQuery(currentUserQueries.current()).data.username;
  const server = useSuspenseQuery(serverQueries.info()).data.name;
  const [changingPassword, setChangingPassword] = useState(false);
  return (
    <SettingsSection id="account" title={<Trans>Account</Trans>}>
      <SettingsCard>
        <SettingsRow label={username} description={t`Signed in to ${server}`}>
          <SignOutHereButton />
        </SettingsRow>
        {/* Typing a password with a remote is the wrong way to change it; the web does it. */}
        {!isTv && (
          <SettingsRow label={<Trans>Password</Trans>}>
            <Button size="sm" onPress={() => setChangingPassword(true)}>
              <Trans>Change password…</Trans>
            </Button>
          </SettingsRow>
        )}
      </SettingsCard>
      {!isTv && (
        <div id="devices" className="flex flex-col gap-2">
          <h3 id="devices-title" className="text-sm font-medium text-text-muted">
            <Trans>Signed-in devices</Trans>
          </h3>
          <Sessions aria-labelledby="devices-title" />
        </div>
      )}
      {!isTv && <ChangePasswordDialog isOpen={changingPassword} onClose={() => setChangingPassword(false)} />}
    </SettingsSection>
  );
}

/**
 * Saves one playback preference. It returns the value while it's on its
 * way to the server, and the row's spinner, or its error with Retry. A
 * refused value leaves the saved one showing.
 */
function usePlaybackSave<K extends keyof PlaybackPreferencesUpdate>(key: K) {
  const { t } = useLingui();
  const update = useUpdateCurrentUser();
  const problem = update.isError ? describeProblem(errorCode(update.error)) : undefined;
  return {
    pending: update.isPending ? update.variables.body.playback?.[key] : undefined,
    save: (value: NonNullable<PlaybackPreferencesUpdate[K]>) =>
      update.mutate({ body: { playback: { [key]: value } as PlaybackPreferencesUpdate } }),
    row: {
      isPending: update.isPending,
      error: problem && t`Couldn't save. ${problem}`,
      onRetry: () => update.variables && update.mutate(update.variables),
    },
  };
}

function Topic({ id, title, children }: { id: string; title: ReactNode; children: ReactNode }) {
  if (isTv)
    return (
      <SettingsSection id={id} title={title}>
        {children}
      </SettingsSection>
    );
  return (
    <div id={id === "home" || id === "playback" ? undefined : id}>
      {id !== "playback" && <h3 className="mb-2 text-sm font-medium text-text-muted">{title}</h3>}
      {children}
    </div>
  );
}

export function PlaybackSection() {
  const playback = useSuspenseQuery(currentUserQueries.current()).data.playback;
  const remember = usePlaybackSave("rememberSeriesTracks");
  const autoplayNext = usePlaybackSave("autoplayNext");
  return (
    <Topic id="playback" title={<Trans>Playback</Trans>}>
      <SettingsCard scope="account">
        <SettingsRow label={<Trans>Play next episode automatically</Trans>} {...autoplayNext.row}>
          <Switch isSelected={autoplayNext.pending ?? playback.autoplayNext} onChange={autoplayNext.save} />
        </SettingsRow>
        <SettingsRow
          label={<Trans>Remember choices per show</Trans>}
          description={<Trans>Episodes use the audio and subtitle tracks last chosen for the show.</Trans>}
          {...remember.row}
        >
          <Switch isSelected={remember.pending ?? playback.rememberSeriesTracks} onChange={remember.save} />
        </SettingsRow>
      </SettingsCard>
    </Topic>
  );
}

export function AudioSection({ device, change }: DeviceProps) {
  const { t } = useLingui();
  const playback = useSuspenseQuery(currentUserQueries.current()).data.playback;
  const audio = usePlaybackSave("audioLanguage");
  const channels = [
    { id: "auto", label: t`Auto`, detail: t`Based on this device's audio output` },
    { id: "2", label: channelLayout(2) },
    { id: "6", label: channelLayout(6) },
    { id: "8", label: channelLayout(8) },
  ];
  return (
    <SettingsSection id="audio" title={<Trans>Audio</Trans>}>
      <SettingsCard scope="account">
        <SettingsRow label={<Trans>Audio language</Trans>} {...audio.row}>
          <Select
            options={[{ id: original, label: t`Original language` }, ...trackLanguages(playback.audioLanguage)]}
            selected={(audio.pending ?? playback.audioLanguage) || original}
            onChange={(id) => audio.save(id === original ? "" : id)}
          />
        </SettingsRow>
      </SettingsCard>
      <SettingsCard scope="device" title={!isTv && <Trans>Output</Trans>}>
        <SettingsRow label={<Trans>Maximum audio channels</Trans>}>
          <Select
            options={channels}
            selected={String(device.maxAudioChannels ?? "auto")}
            onChange={(id) => change({ maxAudioChannels: id === "auto" ? undefined : (Number(id) as AudioChannels) })}
          />
        </SettingsRow>
        <SettingsRow
          label={<Trans>Dialogue boost</Trans>}
          description={<Trans>Makes speech clearer and evens out loud scenes, playing some audio as AAC.</Trans>}
        >
          <Switch isSelected={device.dialogueBoost} onChange={(on) => change({ dialogueBoost: on })} />
        </SettingsRow>
      </SettingsCard>
    </SettingsSection>
  );
}

export function SubtitlesSection({ device, change }: DeviceProps) {
  const { t } = useLingui();
  const playback = useSuspenseQuery(currentUserQueries.current()).data.playback;
  const mode = usePlaybackSave("subtitleMode");
  const subtitleLanguage = usePlaybackSave("subtitleLanguage");
  const subtitleMode = mode.pending ?? playback.subtitleMode;

  const modes: { id: SubtitleMode; label: string; detail?: string }[] = [
    { id: "none", label: t`Off` },
    { id: "forced", label: t`Only forced`, detail: t`For the parts in another language` },
    { id: "smart", label: t`Foreign audio only`, detail: t`When the audio isn't in your subtitle language` },
    { id: "always", label: t`Always` },
  ];
  const sizes = [
    { id: "small", label: t`Small` },
    { id: "medium", label: t`Medium` },
    { id: "large", label: t`Large` },
  ];
  const backgrounds = [
    { id: "none", label: t`None` },
    { id: "shadow", label: t`Shadow` },
    { id: "box", label: t`Box` },
  ];

  return (
    <SettingsSection id="subtitles" title={<Trans>Subtitles</Trans>}>
      <SettingsCard scope="account">
        <SettingsRow label={<Trans>Show subtitles</Trans>} {...mode.row}>
          <Select options={modes} selected={subtitleMode} onChange={mode.save} />
        </SettingsRow>
        <SettingsRow label={<Trans>Subtitle language</Trans>} {...subtitleLanguage.row}>
          <Select
            options={[{ id: serverLanguage, label: t`Server default` }, ...trackLanguages(playback.subtitleLanguage)]}
            selected={(subtitleLanguage.pending ?? playback.subtitleLanguage) || serverLanguage}
            isDisabled={subtitleMode === "none"}
            onChange={(id) => subtitleLanguage.save(id === serverLanguage ? "" : id)}
          />
        </SettingsRow>
      </SettingsCard>
      {!isTv && (
        <div className="flex flex-col gap-2">
          <h3 className="text-sm font-medium text-text-muted">
            <Trans>Appearance</Trans>
          </h3>
          <div className="flex min-h-28 items-center justify-center rounded-lg bg-linear-to-br from-indigo-700 to-black p-4 text-center">
            <span
              className={`px-2 py-1 font-medium text-white ${device.subtitleSize === "large" ? "text-2xl" : device.subtitleSize === "small" ? "text-sm" : "text-lg"} ${device.subtitleBackground === "box" ? "bg-black/80" : device.subtitleBackground === "shadow" ? "text-shadow-lg/90" : ""}`}
            >
              <Trans>This is only the beginning.</Trans>
            </span>
          </div>
        </div>
      )}
      <SettingsCard scope="device" footer={<Trans>Styled subtitles keep their own look.</Trans>}>
        <SettingsRow label={<Trans>Subtitle size</Trans>}>
          <Select
            options={sizes}
            selected={device.subtitleSize}
            onChange={(id) => change({ subtitleSize: id as SubtitleSize })}
          />
        </SettingsRow>
        <SettingsRow label={<Trans>Subtitle background</Trans>}>
          <Select
            options={backgrounds}
            selected={device.subtitleBackground}
            onChange={(id) => change({ subtitleBackground: id as SubtitleBackground })}
          />
        </SettingsRow>
      </SettingsCard>
    </SettingsSection>
  );
}

export function QualitySection({ device, change }: DeviceProps) {
  const { t } = useLingui();
  const qualityLadder = useQualityLadder();
  // The most bandwidth the server lets this user's streams use away from
  // home, if it limits them.
  const cap = useSuspenseQuery(currentUserQueries.current()).data.limits.remoteQualityCapBps;
  const capped = cap ? formatBitrate(cap) : undefined;
  const qualities = [
    { id: "auto", label: t`Auto`, detail: t`Based on connection speed and limits` },
    { id: "original", label: t`Original` },
    ...qualityLadder.map((rung) => ({ id: String(rung.bitrateBps), label: formatRung(rung) })),
  ];
  return (
    <Topic id="quality" title={isTv ? <Trans>Quality</Trans> : <Trans>Streaming quality</Trans>}>
      <SettingsCard scope="device">
        <SettingsRow label={<Trans>Local network quality</Trans>}>
          <Select
            options={qualities}
            selected={qualityKey(device.localQuality)}
            onChange={(id) => change({ localQuality: qualityOf(id) })}
          />
        </SettingsRow>
        <SettingsRow
          label={<Trans>Remote quality</Trans>}
          description={capped && <Trans>Limited to {capped} by the server.</Trans>}
        >
          <Select
            options={qualities}
            selected={qualityKey(device.remoteQuality)}
            onChange={(id) => change({ remoteQuality: qualityOf(id) })}
          />
        </SettingsRow>
      </SettingsCard>
    </Topic>
  );
}

export function AppearanceSection({ device, change }: DeviceProps) {
  const { t } = useLingui();
  const themes = [
    { id: "dark", label: t`Dark` },
    { id: "light", label: t`Light` },
  ];
  return (
    <SettingsSection id="appearance" title={isTv ? <Trans>Display</Trans> : <Trans>Appearance</Trans>}>
      <SettingsCard scope="device">
        <SettingsRow label={<Trans>Theme</Trans>}>
          <Select options={themes} selected={device.theme} onChange={(id) => change({ theme: id as ThemeName })} />
        </SettingsRow>
      </SettingsCard>
    </SettingsSection>
  );
}

export function HomeSection() {
  const { t } = useLingui();
  const layout = useSuspenseQuery(homeQueries.layout()).data.items;
  const rows = layout.filter((r) => homeRowKinds.has(r.kind));
  const saving = useSaveHomeLayout();
  const reset = useResetHomeLayout();
  const error = saving.error ?? reset.error;
  const problem = error ? describeProblem(errorCode(error)) : undefined;
  // Kinds this client doesn't show keep their slots; the rows it shows fill the others in their new order.
  const save = (next: HomeLayoutRow[]) => {
    let shown = 0;
    saving.save(
      layout.map((row) => (homeRowKinds.has(row.kind) ? (next[shown++] ?? row) : row)),
      reset.reset,
    );
  };
  const resetHome = () => reset.mutate({}, { onSuccess: () => saving.reset() });
  const retry = () => (reset.isError ? resetHome() : saving.retry(reset.reset));
  return (
    <Topic id="home" title={isTv ? <Trans>Home</Trans> : <Trans>Home rows</Trans>}>
      <SettingsCard
        scope="account"
        footer={
          problem ? (
            <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
              <span role="alert" className="text-danger">
                {t`Couldn't save. ${problem}`}
              </span>
              <TvFocusable focusKey="home-rows:retry">
                <Button size="sm" variant="ghost" onPress={retry}>
                  <Trans>Retry</Trans>
                </Button>
              </TvFocusable>
            </span>
          ) : undefined
        }
      >
        {isTv ? <HomeRowsTv rows={rows} onChange={save} /> : <HomeRowOrder rows={rows} onChange={save} />}
        <SettingsRow label={<Trans>Reset Home</Trans>}>
          <TvFocusable focusKey="home-rows:reset">
            <Button size="sm" variant="ghost" onPress={resetHome}>
              <Trans>Reset</Trans>
            </Button>
          </TvFocusable>
        </SettingsRow>
      </SettingsCard>
    </Topic>
  );
}

export function LibrariesSection() {
  const { t } = useLingui();
  const libraries = useSuspenseQuery(libraryQueries.list()).data.items;
  const saving = useSaveLibraryLayout();
  const problem = saving.isError ? describeProblem(errorCode(saving.error)) : undefined;
  return (
    <Topic id="libraries" title={<Trans>Libraries</Trans>}>
      {libraries.length > 0 ? (
        <SettingsCard
          scope="account"
          footer={
            problem ? (
              <span className="flex flex-wrap items-center gap-x-3 gap-y-1">
                <span role="alert" className="text-danger">
                  {t`Couldn't save. ${problem}`}
                </span>
                <TvFocusable focusKey="libraries:retry">
                  <Button size="sm" variant="ghost" onPress={() => saving.retry()}>
                    <Trans>Retry</Trans>
                  </Button>
                </TvFocusable>
              </span>
            ) : (
              <Trans>Unchecked libraries are hidden from the sidebar.</Trans>
            )
          }
        >
          {isTv ? (
            <LibraryPins libraries={libraries} onChange={saving.save} />
          ) : (
            <LibraryOrder libraries={libraries} onChange={saving.save} />
          )}
        </SettingsCard>
      ) : (
        <SettingsCard scope="account">
          <SettingsRow label={<Trans>No libraries yet</Trans>} />
        </SettingsCard>
      )}
    </Topic>
  );
}

export function AboutSection() {
  const info = useSuspenseQuery(serverQueries.info()).data;
  const address = serverAddress(info);
  return (
    <SettingsSection id="about" title={<Trans>About</Trans>}>
      {/* On TV the versions are rows focus stops on, so the remote reaches them. */}
      {isTv ? (
        <TvVersions serverVersion={info.version} />
      ) : (
        <SettingsCard>
          <SettingsRow label={<Trans>Version</Trans>} focusable={false}>
            <Value>{info.version}</Value>
          </SettingsRow>
        </SettingsCard>
      )}
      <CreditsRow />
      {/* There is no admin area on TV; this is how to reach it from a browser. */}
      {isTv && address && (
        <SettingsCard
          part="server-address"
          footer={<Trans>To manage this server, open this address in a browser.</Trans>}
        >
          <div className="flex justify-center px-4 py-6">
            {/* Focus stops here so the page scrolls to the code. */}
            <TvFocusable focusKey="about:address">
              <ServerAddress address={address} />
            </TvFocusable>
          </div>
        </SettingsCard>
      )}
      {isPackaged && <PackagedChangeServer server={info.name} />}
    </SettingsSection>
  );
}

/** About's Credits row, which opens the credits. */
function CreditsRow() {
  const [open, setOpen] = useState(false);
  return (
    <SettingsCard>
      <SettingsRow label={<Trans>Credits</Trans>}>
        <Button size="sm" onPress={() => setOpen(true)}>
          <Trans>View</Trans>
        </Button>
      </SettingsRow>
      <CreditsDialog isOpen={open} onClose={() => setOpen(false)} />
    </SettingsCard>
  );
}

/**
 * The packaged app's Change server. It asks first, as Sign out
 * does on TV, since it signs the TV out. Then it signs out of the server,
 * forgets it and shows the address screen.
 */
function PackagedChangeServer({ server }: { server: string }) {
  const { t } = useLingui();
  const change = useChangeServer();
  const [asking, setAsking] = useState(false);
  return (
    <SettingsCard>
      <SettingsRow label={<Trans>Change server</Trans>} description={<Trans>Connect this TV to another server.</Trans>}>
        <Button size="sm" isPending={change.isPending} onPress={() => setAsking(true)}>
          <Trans>Change…</Trans>
        </Button>
      </SettingsRow>
      <ConfirmDialog
        isOpen={asking}
        title={t`Change server?`}
        confirmLabel={t`Change server`}
        tone="danger"
        onCancel={() => setAsking(false)}
        onConfirm={() => {
          setAsking(false);
          change.mutate();
        }}
      >
        <Trans>This TV will be signed out of {server}.</Trans>
      </ConfirmDialog>
    </SettingsCard>
  );
}
