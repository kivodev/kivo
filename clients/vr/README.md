# Kivo VR

Unity 6.3 LTS, OpenXR and the Input System. The first standalone test target is Steam Frame running the Android ARM64 app inside Lepton. The second build target is Windows x64 PC VR. The client talks directly to Kivo over HTTPS.

## Test on Steam Frame

1. Connect the headset and development machine to the same trusted Wi-Fi. In Steam Settings → System, enable Developer Mode.
2. Launch **Lepton Development** from the headset library. Leave the Android window open. ADB should target this container on TCP 5555. USB alone points at SteamOS.
3. On the Mac, double-click `Install-Frame.command` beside the APK, press Return for `frame.local`, and confirm the device. Alternatively, from the folder with the test APK, run the commands below. Replace `frame` with the headset IP if name resolution fails. Confirm the device on the headset if prompted. Do not uninstall an existing copy if the signing identity differs.

```sh
target=frame:5555
adb connect "$target"
adb -s "$target" install -r KivoVR.apk
adb -s "$target" shell am start -n watch.kivo.vr/com.unity3d.player.UnityPlayerActivity
```

4. Choose **Explore rooms** before entering credentials. Check that the world stays put while turning your head. Try both rays, change rooms, select **Hide menu**, then pull the trigger to return.
5. Enter the hostname of your HTTPS Kivo server without a path. Choose **Sign in with code**. In Kivo on a signed-in phone or computer, go to **Settings → Link a device** or open `/link` on that server. Enter the six characters, check that the request is for Kivo VR, and approve. The headset opens Home automatically. Back stops polling. After denial or expiry choose **Try again** for a fresh code. **Use password** is available as a fallback. The client saves the server address and a random installation ID. Passwords and polling secrets stay in memory. On the Frame, Kivo encrypts the session token using Android Keystore and binds it to the server and installation ID. Restart the app to check that it opens Home, then sign out and confirm a second restart opens sign-in. A session revoked on the server should also return to sign-in. A network outage should let you retry without losing the session. Signing out ends the session on the server. When the server can’t be reached, **Sign out on headset only** removes just the local copy. The Windows build keeps sessions in memory.
6. Start with a short H.264/AAC stereo MP4. Check sound, picture orientation, pause, seek, room changes and screen height. Stop halfway and verify resume on another client. Then test an HLS transcode, burned subtitles, audio selection, chapter jumping and a multi-part work. Check for frame drops in the theater and during switching.
7. Disconnect with `adb disconnect "$target"` and close Lepton Development when finished.

Valve documents [Unity settings](https://partner.steamgames.com/doc/steamhardware/steamframe/engines/unity), [Lepton over ADB](https://partner.steamgames.com/doc/steamhardware/steamframe/adb_lepton) and [adding an APK to the library](https://partner.steamgames.com/doc/steamhardware/steamframe/loadgames). For the last option select Android in SteamOS Devkit Client and use KivoVR.apk as the start command.

### Steam Frame release checks

Run these from a Steam library entry using the Android runtime. A fresh Lepton Development session on the test Frame lost the ADB-installed package. Test login persistence separately across app restarts, Steam library launches and a headset reboot.

* Play an H.264/AAC movie with sound through the credits. Verify lip sync and the saved resume position after a short pause, a pause longer than a minute, opening the Steam overlay, removing the headset and waking it from sleep. Repeat with HLS. Open another title after each interruption.
* On Valve Lepton, Kivo keeps the mixer active across pauses, seeks and track changes with a looping silent stereo buffer. It releases the buffer 15 seconds after the last decoder closes. A paused movie keeps the buffer active and can use additional power. Verify that the mixer continues writing during a long pause, then reaches standby after Exit. Test a new movie after standby too.
* Kivo checks that the silent buffer advances before opening an audible movie on Lepton. If its clock freezes for 2.5 seconds, Kivo offers **Retry audio** and **Watch muted** without automatically opening another audio track. If only the movie clock stalls, Kivo retries the current play locally once at the last position. To re-enable sound after choosing muted playback, use **Audio & subtitles → Turn sound back on**. Muted playback is a diagnostic workaround. A release needs reliable audible playback across these transitions.
* For a freeze, compare two samples of `adb -s "$target" shell dumpsys media.audio_flinger` taken a few seconds apart during requested playback. Look for an active output with full buffers and a fixed frame count. Idle output during a pause is expected. Compare with the `KivoVideo` log tag. Avoid recording signed stream URLs or session credentials. If the system mixer remains stuck across apps, restart Lepton and retest.

## Controls

| Action | Steam Frame | Desktop without XR |
| --- | --- | --- |
| Select, show or hide transport | Point either hand and pull trigger | Left click |
| Play or pause | A | Space |
| Go back | B | Escape |
| Move focus, select | Left stick then A, or point and press trigger | Mouse and click |
| Recenter seated view | Squeeze either grip | R |
| Scroll one row in a grid | Move or hold the right stick up or down | Mouse wheel or up/down arrows |
| Previous or next page, seek 10 seconds (hold to go faster) | Right stick left or right | Left or right arrow |
| Change volume during playback | Stick up or down, or Volume | Volume |
| Look around | Turn head | Right drag |

In Kivo the controller rays appear when a menu is visible. Grip recenters the view, and so does the headset’s own recenter. If neither hand has a usable pose, a head-directed dot appears. Look at a button and press a trigger or A. The hand pointers return automatically when tracking resumes.

Home shows sections from your server. Continue watching uses landscape stills and time remaining. Scroll the rows with the stick or drag the bar, and choose **View all** on a row for its grid. The angled navigation panel links to Search, Home, up to three pinned libraries, Lists, Room and Account. **All libraries** appears when there are more. Libraries and Lists show a tile for each with covers and a count. The grid shows two rows of seven covers, with a check on watched titles. Drag the bar on the right to move through a library. Sorted by title, it names the letter you have reached. The sort button opens a menu for title, date added and rating. Hover for a full title and metadata. Search shows results as you type, and **See all** opens them as a grid. **Back** is always at the top left. Select a title and go back to return to the same row.

On a title, choose a version, audio and subtitles before playback. **Watchlist** adds or removes the title and lights up while it is on the list. **Watched** works the same way and clears the resume point. **More** has **Start over** and **Add to a list**, which covers every manual list.

A show opens on its next episode. **Play** or **Resume** starts it. The seasons are tabs under it, with the open one's episodes in a row below. Move along the row with either stick or drag the bar. Select an episode's picture to play it, or its title for its own page. The show's name above an episode's title goes to its season. Leaving an episode started from the show returns there.

During playback, a trigger press away from the menu shows or hides the controls. Point along the timeline to see the time, chapter and a preview picture when the server has made them. Hold the trigger to drag along it and let go to jump. Hold the right stick to one side to run along in steps of 10 seconds, then 30, then 60. Nothing loads until you let go. **Room**, **Audio & subtitles**, **Chapters** and **Volume** open above the bar while the movie keeps playing. Pressing away from an open list, pressing its button again or going back all return to the controls. **Next** plays the next episode. Near the end of an episode, or at its final credits, **Up next** counts down and plays the next one. It follows your autoplay setting and asks whether you are still watching after three episodes without a button press. An audio or subtitle choice made during an episode carries to the rest of its series when that setting is on. Back closes an open list, then the controls, then the movie. **Room** has four parts. **Rooms** changes the environment. **Seat** is a map oriented toward the screen, and the app remembers one seat per room. **Screen** sets size and height. **Scene** sets the room light and whatever that room offers, such as time of day, the view outside, fire, snow or aurora. The list stays open after a change so you can compare. The same parts are on the Room page while browsing. Grip recenters from the current seat. Select **Exit** to return to details. No navigation requires physical locomotion.

## Room & screen

Rooms are grouped under **Cinemas**, **Indoors**, **Outdoors** and **Space**. `Rooms.Tabs` lists the tabs and each room names its own. Select a preview to change rooms. A tab with more than six rooms scrolls with the right stick. A room's own settings are its `Options`. The first choice of each is the normal look, and the room reads the choice with `Pick` as it is built. To add a room, add an entry with an unused `Id` to `RoomList.cs` and render the previews again. **Hide menu** hides the panel until you press a trigger or Back. Screen size, height, lighting and seats are stored per room. A mark on each slider shows its normal setting. Drag a slider with the trigger to set a value, or focus it and push left or right.

* Hearth has a sofa, a fireside seat, a chair on the reading side and a daybed by the windows. Outside is a lake at sunset, a clear night or a snowy dusk.
* Moon has a landing site, crater rim and overlook.
* Theater has a **Giant screen** preset. It places you in the front row with a 125% screen. **Standard** restores the saved seat and size. Both preserve the source aspect ratio.
* Starlight is a 1920s atmospheric picture palace. Its arcades, bell towers and cypress stand under a painted night sky. Seats are on the balcony, the main floor, in a private box and in the back row.
* Grand Palace is an art deco house with seven telescoping arches lit from hidden coves.
* Drive-in parks you in a truck bed at the back of the lot. You can also sit in a lawn chair or on the cab roof.
* Blackout is only the screen, with nothing around it.
* Snowed In is a timber cabin with a stone fireplace.
* Lakeside has a timber pier at sunset. Still Lake and Northern Lights are night docks under an aurora. Campfire has log seats in a pine clearing. Canyon Camp has a tent and camper between red cliffs. Dunes is open sand after sunset.
* Long Shadow is a shaded lunar valley. Open Orbit floats beside a ringed planet.

When testing rooms, select each preview before and during playback. Check the saved seat, switch from Giant screen to Standard, check visibility of subtitles and ensure changing rooms never opens a second stream.

## Build

Use the editor pinned in ProjectVersion.txt with Android Build Support including SDK, NDK, OpenJDK and Windows Build Support (Mono). Git must be on PATH for Valve's pinned OpenXR package. On the mini run inside a fresh mini-build job with a disposable source copy, the Kivo environment and the Gradle lock. Unity's IPC socket needs a short TMPDIR path, so use a short symlink to the job's .tmpdir if necessary.

In the Unity editor, run **Kivo → Render room thumbnails** before the first build and after changing room visuals. Then choose the target from the Kivo menu. The generated previews are excluded from Git. For command-line builds, run the following from this directory.

```sh
# Render preview art with a graphics device before a clean player build.
"$UNITY" -batchmode -quit -buildTarget Android -projectPath "$PWD" -executeMethod Kivo.VR.RoomThumbnails.Render
"$UNITY" -batchmode -quit -buildTarget Android -projectPath "$PWD" -executeMethod Kivo.VR.Editor.CinemaBuild.Frame
"$UNITY" -batchmode -quit -buildTarget Win64 -projectPath "$PWD" -executeMethod Kivo.VR.Editor.CinemaBuild.Windows
./decoder.sh
dotnet run --project Tests/Contract.csproj
```

The APK in Builds/Frame uses Unity's local debug signature. Keep the signing key internal. For PC VR, use the entire Builds/Windows folder with a working OpenXR runtime. The macOS staging script verifies a pinned [Windows libmpv build](https://github.com/shinchiro/mpv-winbuild-cmake/releases/tag/20261210) before extracting the decoder beside the executable. It needs bsdtar with 7z support. These are local development builds. Review third-party distribution terms before publishing.

## Implementation and limits

* The world-space panel uses OpenXR aim poses. A fixed seated origin holds the environment, menu and aspect-fitted screen. Runtime-generated geometry is combined by material. Each environment releases its meshes and materials on exit. The four large cinemas bake lamp light and occlusion into their vertices as they load. In the theater and those four, a 64 × 32 copy of the picture lights the room on the GPU with no readback.
* The C# API adapter handles app sessions, authenticated artwork, browsing and Kivo play sessions. The decoder receives only the scoped media URL. No Kotlin bridge is required to open this project.
* Android uses Media3 ExoPlayer with HLS and advertises H.264/AAC up to 1080p. A worker draws the decoder surface to an EGL buffer and passes RGBA frames to Unity through direct buffers. This path copies pixels and requires on-device performance testing. The player requests only the scoped play URL. Artwork uses the pinned Unity.WebP decoder with four concurrent loads and an in-memory texture cache. Windows uses libmpv with a software presentation buffer capped at 2560 × 1440. Neither path advertises HDR. Kivo handles subtitle burn-in. When the connection drops, the player checks its play and opens it again at the same place. A play the server has forgotten starts again there too.
* This is a video client. Audiobooks, offline downloads, administrative settings and a dedicated Quest package are outside this first build. Search returns up to 100 results per kind. The offline contract tests exercise device linking, request construction, timeline behavior and playback recovery. Device playback and comfort require headset testing.
