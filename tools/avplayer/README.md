# AVPlayer and HomePod audio test

This standalone tvOS app investigates [Kivo #374](https://github.com/kivodev/kivo/issues/374). Does a progressive MP4 go silent on HomePod when a stock AVPlayer plays it without Kivo?

`App/App.swift` uses AVPlayer and AVPlayerViewController. It has no Kivo dependencies, sign-in, heartbeats, track selection, custom buffering or audio session configuration. The two buttons change only the URL. Each play creates a fresh player.

## Prepare a clip on the Mac

Use Xcode with tvOS support, XcodeGen, Python 3, FFmpeg and a running local Docker engine. The full comparison needs Linux amd64 container support for Kivo 0.6.2. On Apple silicon, enable x86 emulation in Docker if needed. The static-only test pulls just the nginx image. On a Mac with Homebrew, `brew install xcodegen ffmpeg` installs the build and clip tools.

You can copy just this directory out of the repository. From here, generate a 210-second H.264 video with AAC stereo at 48 kHz, a seconds counter, a continuous low-volume tone and one pulse per second. Start at low speaker volume.

```sh
./clip.sh
python3 serve.py clock-2700.mp4 --host 192.168.1.20
```

Replace the IP with **your Mac’s LAN IPv4 address**. The TV must be able to reach that address. Use a trusted network. Omitting `--host` limits the servers to this Mac for simulator checks. A simulator cannot test the HomePod audio path.

The helper starts stock nginx and an isolated Kivo 0.6.2 server. They mount only the selected clip as media, read-only. The helper creates a temporary account, checks that Kivo returns a single original file, and compares byte ranges at the start, middle and end against the source. It never accesses your usual Kivo account or library. Neither server uses TLS. Anyone with the temporary static URL can fetch the clip.

Wait for the range checks and project generation, then **leave that terminal open**. In a second terminal in the same directory run

```sh
open PlaybackLab.xcodeproj
```

Select the PlaybackLab target, set your team in Signing & Capabilities and select your physical Apple TV. Run the PlaybackLab scheme with Xcode attached. Allow local network access. Launch from Xcode each time because the scheme supplies the temporary URLs. If the first connection fails during the permission prompt, press Back and retry.

## Compare one file

Keep the same TV, network, file and volume. Start each play at zero and leave the remote alone for 180 seconds or until the sound drops. Record the **visible second** of the dropout, whether the picture continues, and the last second when sound was good. Wait ten more seconds before touching the controls. Press Back to return to the picker. Check the physical output before each run.

| Run | Player | Source | Output |
| --- | --- | --- | --- |
| 1 | Regular Kivo TV app | Temporary Kivo server, Direct Play | HomePod set as default |
| 2 | PlaybackLab | Kivo file | HomePod |
| 3 | PlaybackLab | Static file | HomePod |
| 4 | PlaybackLab | Static file | TV speakers over HDMI |

For run 1, enter the temporary server address printed by the helper in the Kivo app. Sign in to that server in a browser as `lab` with the temporary password and approve the TV code. Play **Clips → Clock** from the beginning. Use Original quality, subtitles off and dialogue boost off. Check **Stream info** for Direct Play. HLS invalidates this comparison. For this stereo clip, if Auto causes an audio conversion, try **Settings → Audio → Maximum audio channels → Stereo** and restore the prior setting afterward. If you cannot run the normal app, record that run as skipped. The other runs are still useful if they reproduce silence.

If a generated clip plays cleanly in Kivo, a clean result elsewhere cannot clear any component. Use the **same known affected MP4 or M4V** for all four runs if available. Stop the helper, substitute its local path for `clock-2700.mp4` and regenerate the project. Use a single H.264 or HEVC video with one AAC stereo track. For a file without a clock, use the latest `pos` in Xcode. Keep personal media private.

## Read the result

- **Run 3 fails and run 4 works.** The failure is reproducible with neither Kivo app nor server in the playback path. This isolates an output-dependent failure, without identifying the defective Apple component.
- **Runs 1 and 2 fail, run 3 works.** Compare HTTP responses, caching, request ranges and timing. Different origins alone do not prove a server defect.
- **Only run 1 fails.** Investigate Kivo’s player integration, session configuration and play lifecycle. Verify run 1 actually used Direct Play.
- **HDMI fails too.** Check the asset, transport and device before attributing the issue to HomePod.

For an independent reproduction with no Kivo server at all, stop the helper and run only the static case. A second clip doubles the target video bitrate while keeping the audio encoding the same.

```sh
./clip.sh 5400
python3 serve.py clock-5400.mp4 --host 192.168.1.20 --static-only
```

Compare the higher-bitrate result against a static run of the first clip. A shift in cutoff is useful evidence about buffering. It does not prove a fixed byte limit. To exclude the read-only timer too, add `-noSamples` under Scheme → Run → Arguments and rerun with the visible clock.

## Keep the evidence

Filter Xcode’s console for lines beginning with `LAB `. Save only those lines with the run numbers, TV and HomePod models and OS versions, output, clip bitrate and **what you heard**. AVPlayer can report normal playback throughout silence. The samples show the player position, audio route, current and maximum output channels, loaded range ends, access-log byte count and error code. These are player observations, not a measure of sound reaching the speaker.

If a dropout happens, report the source, the route you actually heard, the time, whether video continued and whether a pause and resume restored sound. For a clean run report the time you stopped.

The Mac also saves `ranges-*.log` for nginx. Each line has the completion time, method, HTTP status, requested range, response range, bytes sent and request duration. The first three requests are the helper’s checks. Review logs before sharing. Keep the terminal output, generated Xcode project, playback URLs and full device logs private.

Restore your usual output and server. Press **Ctrl-C** in the helper terminal to remove the temporary containers and database. The source file and logs stay on your Mac. Each restart generates new URLs. Close and reopen the project, then run from Xcode again.
