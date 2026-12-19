# Apple TV audio test for [#374](https://github.com/kivodev/kivo/issues/374)

This test build uses the [0.6.2 Apple TV client](https://github.com/kivodev/kivo/releases/tag/v0.6.2) and works with your 0.6.2 server. Keep the server as it is. The normal Play button still uses normal playback. Audio test runs use the current version and audio choice, request Original quality, and turn off subtitles and dialogue boost for that play. They can change Continue Watching and the resume point. Use a test profile with access to the episode if convenient.

## Install once

Use your Mac, Apple TV and existing local signing settings. Keep your working copy and its local edits intact. These commands create a fresh 0.6.2 checkout even if you already downloaded the earlier test branch. From the root of your existing clone, run

```sh
git fetch https://github.com/kivodev/kivo.git debug/homepod-audio-374
git worktree add --detach ../kivo-374-062 FETCH_HEAD
cp clients/apple/Config/Signing.local.xcconfig ../kivo-374-062/clients/apple/Config/
cd ../kivo-374-062/clients/apple
./scripts/build-core.sh && xcodegen generate && open Kivo.xcodeproj
```

If you normally set signing in Xcode and have no local signing file, skip the copy and follow [signing setup](FIRST-RUN.md#2-set-the-signing-team) in the new checkout. The same bundle ID replaces your existing app build. Run the **KivoTV** scheme in Debug on your Apple TV. Leave the Mac connected and the debugger running. No changes to the server are needed.

## One listening session

1. Set HomePod as the default Apple TV output. Open the affected episode's own detail page. Use the original version and default AAC track. Choose **Audio test** beside Play or Resume.
2. Choose A. Check the upper-left badge for the test letter, delivery and position in seconds. In Xcode's debug console, filter for `KIVO374`. Check that the begin line includes `app=0.6.2` and that tick lines appear before continuing. The app also saves these to its own cache.
3. Listen at 1× for **two minutes per run** or until a dropout. If audio stops, note the badge time immediately and whether video continues. Leave the controls alone for ten more seconds to capture the silent interval. Then use the flag icon **Mark silence** in the transport controls. Opening the controls may pause playback. The flag records the button press, so please include the original time you noted. If you can't find the flag, the note is enough. On the first dropout only, pause and resume and note whether sound returns. Press Back until you reach the detail page.
4. Run the remaining rows below through **Audio test**. Each opens a fresh play. Keep the same episode, version, track and physical output until the last two rows. Note a different language, conversion, missing sound from the start, stall or error. If A shows HLS, check that you picked the original M4V and that no local forced-stream change is present. A streamed run cannot establish the Direct Play baseline.

| Run | What changes |
| --- | --- |
| A · Original | Kivo's usual player configuration on the affected episode |
| B · Skip redundant selection | Only skip audio writes when the desired state already matches |
| C · Select audio before play | Issue the audio selection before requesting play |
| D · Native AVPlayer | Apple item defaults and automatic selection. Kivo still hosts AVKit, manages the session and reports progress |
| E · Direct Stream | Ask the same server for HLS. Note if the badge says HLS with conversion |
| F · Start at 60 seconds | Start one minute in. Listen until the badge reaches 180s or sound drops. A cut near 89s and one near 149s tell us different things |
| G · Default audio mode | Use the default audio session mode in place of movie playback |
| A again | Repeat on the original episode to check reproducibility |
| A on a second file | If available, try a different bitrate MP4/M4V on HomePod that also shows Direct Play. Listen for up to three minutes |
| A through TV speakers | Return to the original episode. Change the Apple TV default output to TV speakers, confirm the HomePod is silent, then start A. Restore your usual output afterward |

## Optional evidence without another playback

If you have Python 3 and ffprobe on a computer with the original file, run this command there from `clients/apple` and paste just the first output line in your reply. You can copy the script to that machine. Use the original file on disk, never a playback URL.

```sh
python3 scripts/homepod-offset.py "/path/to/episode.m4v" 88.85
```

This checks where the last audio timestamp from the original report sits in the file. It helps us compare the initial buffer with the point of silence. It defaults to the first audio track. Add `--audio 1` for the second audio track. The script reads packet metadata locally and prints no file names.

If you already capture Apple TV system audio diagnostics, the most useful extra evidence is the last retimed audio timestamp and whether SourceToRingCallCount and CantProducePacketCount keep moving during the first silent interval, and how that compares with a successful run. Include just those observations. No system log archive is needed.

## Send one file and your listening notes

From the new checkout's `clients/apple` directory on the Mac, use the device name shown by Xcode. Leave the Apple TV connected. This copies only the test file into a new folder in Downloads and reveals it in Finder.

```sh
./scripts/homepod-report.sh "Your Apple TV name"
```

Run the script without arguments to list devices. If you changed the bundle ID directly in Xcode, pass that ID as the second argument. If copying fails, filter Xcode's debug console for `KIVO374` and save only the lines beginning with that tag as plain text named `Kivo374.txt`. No need to rerun playback. The cached file appends across launches and tvOS can evict it, so export before reinstalling. If you tried the earlier build, keep only the lines starting with the first run of this session (look for `begin` with `app=0.6.2`) and the lines that follow it.

Check that every run appears in order. If a run is missing, include its tagged lines from Xcode. Review the file and attach it to your [reply on #374](https://github.com/kivodev/kivo/issues/374). The test records times, run labels, app and OS versions, delivery, codecs, buffer ranges, player state, audio tracks, route types and numeric errors. It omits media titles, device names, URLs, tokens and account details. Nothing is uploaded automatically. Please leave the full console, media files, credentials and signing files private.

For each row write **OK** with the duration heard, **silent** with the badge time, or **skipped**. Include the HomePod model, software version, single or stereo pair, Apple TV model and tvOS version, server version, whether the picture kept moving and whether pause/resume brought sound back. The player clock alone cannot tell us what you heard.

After exporting, rerun your normal checkout to restore the usual build. Please keep the original episode unchanged until the comparison is finished.
