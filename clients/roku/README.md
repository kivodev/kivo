# Kivo for Roku

The Roku app: a SceneGraph app in BrighterScript, compiled to the zip a Roku sideloads. Roku runs no web code, so it shares no code with the TV web build; it shares the contract and the tables instead, each generated or packaged from the one source:

- `source/generated/api.bs` and `types.bs`, written from `server/internal/api/openapi.yaml` by `make generate` in `server/` (`internal/api/internal/brsgen`); `make check-generated` fails while they're stale. `api.bs` has a function per operation returning the request to send, typed by its query, path and body, an `Answer` function giving a JSON answer as its type, and a `Url` function for an image, stream or subtitle a node fetches itself. `types.bs` has an enum per named string enum and an interface per object schema. The types exist only for the compiler, so any file may import `types.bs` at no cost; compare a field with an enum member (`KivoApi.WorkKind.movie`), never a string.
- `source/generated/tokens.bs`: the dark theme's colours and the TV type scale and layout, written from `shared/tokens.json` by `./gradlew :tokens:rokuTokens` in `clients/core/`. `:tokens:test` fails while it's stale.
- `display/`: `shared/display`'s words and language tables, packaged as they are (`bsconfig.json`) and read by `source/shared/display.bs`.
- `images/` contains the channel poster and splash from `shared/brand/render.sh`. Regenerate the backdrop shade with `rsvg-convert -o images/scrim.png scripts/scrim.svg`.

Roku shares product behavior with the other TV clients. Its remote shortcuts, focus model and native controls are platform-specific. See `PARITY.md` for differences.

It finds the server at a typed address, HTTPS first, as the other apps do, and signs in with a code to approve on a signed-in device, shown with a QR code of its link that the server draws (`getDeviceCodeQr`), or with a password. Books aren't on the TV, as on Android TV: audiobook libraries, book rows and books in lists, search and person pages are left out. Then:

- Home: the rows the TV shows, Continue Watching and a videos library's landscape, a list's ending in See all. Left from a row's first card opens the menu (Search, Home, Lists, the pinned libraries, More libraries, Settings).
- `*` on a work opens its menu. OK opens details and Play starts available media. The menu offers Play or Resume, Play from beginning, Mark as watched, Remove from the open list or from Continue Watching, Go to series and Go to library.
- A title's page keeps Play or Resume and Audio & Subtitles or Choose season above the shelves. Down moves through the actions into the shelves. Press `*` on an action to restart, change Watchlist or watched status, or open the series or library.
- Libraries: a grid per library that reads a page at a time around the focus, with a summary above it. Press Up from the first row for View options. Switch sections, sort, filter or jump to a letter there. The device remembers the section, sort and filters.
- Lists, an open list, a collection, a person's page and search, in the Android TV app's order and words.
- Settings in Android TV's sections: Account (switch account, change server, link a device, sign out), Playback, Audio, Subtitles, Quality, Home rows, Libraries and About.
- The player: Roku's Video node and its own controls. Up or `*` opens Playback Settings when the key reaches the app. Roku may reserve `*` for system options. Kivo offers audio, subtitles, the dialogue boost, quality for this video, version, stream info and an episode's previous and next ones. Skip shows in an intro, recap or credits marker; up next counts down near an episode's end as the user's autoplay has it, asking "Still watching?" after three in a row; the seek bar shows previews from the server's BIF file. A play says what the Roku decodes, asked of the device (`source/shared/capabilities.bs`), so the server sends the file where it can, else HLS; the player reports its position every ten seconds, stops the play when it ends or Back leaves, loads the same play again after a lost connection, retries as a transcode once when the media fails, and then says why with Try again, Play another version and Back.
- Deep links from Roku's search and home screen, at launch or while running: a movie or an episode plays, anything else opens its page. Back on Home asks "Exit Kivo?".

Every request runs on its own `ApiTask`.

## Build

```
npm ci
npm run build
```

This compiles the app with BrighterScript (`bsc`), checks it with bslint, and writes `build/kivo-roku.zip`. `npm run check` compiles the app and its tests without packaging, as CI does.

The app builds with BrighterScript 0.73, which reads the generated interfaces but doesn't check them. `npm run check:types` checks the app against them with BrighterScript 1 (an alpha, so only for this check): a misspelt field, a wrong argument or a body missing a required field fails it. It also compiles `typecheck/bad.bs`, which must fail on its misspelt field, so a check that stopped reading the types can't pass. Name a component field something other than a built-in method (`items`, `next`, `count`), which BrighterScript 1 reads as the method. A handler reads its answer through the operation's `Answer` function, one handler per request, or one branching on a field tagged on its task when two requests share the work; a handler that only needs to know it worked reads the status, never the body. A refused request's problem is `KivoDisplay.problemOf(response)`. An answer kept on `m` is read through the screen's accessor (`shownWork()`, `currentUser()`), because a field on `m` has no type. It expects BrighterScript 1 at `node_modules/.bin/bsc1`, or at `BSC1`.

## Sideload

Turn on developer mode on the Roku (Home three times, Up twice, Right, Left, Right, Left, Right), open the address it shows in a browser and upload `build/kivo-roku.zip`, or let `bsc` do it: `npx bsc --deploy --host <roku-ip> --password <dev-password>`.

## Tests

The Rooibos tests in `tests/` hold the track words to the shared vectors (`shared/display/vectors/tracks.json`), which the web client's and the core's tests also read, and read typed addresses as the core does. For a device run, `npm run build:tests` writes `build/kivo-roku-tests.zip`, which prints its results to the Roku's debug console (port 8085) when sideloaded. CI compiles them. The local simulator can run them too.

## Preview without hardware

Build first, then run the third-party BrightScript simulator from a terminal. The preview script repackages a separate copy of the compiled app with sample data and stubbed API and probe tasks. Keep the simulator registry ephemeral and use sample input only. The preview deliberately fails playback. To see artwork, pass `--art /path/to/sample-art` to the preview script. Use a dedicated folder with a landscape `backdrop.jpg` and portrait JPEG files ending in `.jpg`. Only the preview zip includes those files.

```sh
npm run build
python3 scripts/preview.py Detail
npx --yes --package=brs-node@2.7.3 brs-cli --snapshot build/detail.png build/preview.zip
```

Use arrows, Return for OK, Delete for Back, End for Play, Insert for options, Ctrl+S for a snapshot and Ctrl+C to quit. Try `Series`, `Home`, `Library`, `Lists`, `Rows`, `Settings`, `Search`, `Link`, `Server` or `Player` in place of `Detail`. From the last detail action, press Down for the shelf and Up to return. Open a related movie and press Back to check focus restoration. On Series choose a different season and verify the episode codes.

```sh
npm run build:tests
npx --yes --package=brs-node@2.7.3 brs-cli build/kivo-roku-tests.zip
```

Read the Rooibos result before quitting. Only sideload `build/kivo-roku.zip` for real use. Simulator fonts, key dispatch, streaming, hardware decode and memory behavior may differ on a device.

## Not done yet

`PARITY.md` has each one with its reason. In short: finding servers on the network, subtitle search, playback speed, YouTube trailers, live events, and loading skeletons.

Hardware checks include a connection lost while playing and paused, Auto quality away from home, images (the server serves WebP), HLS with fMP4 segments, a version in parts, Back from the player, subtitle and audio switches inside an HLS stream, Skip and up next, BIF previews while seeking, a deep link, the exit dialog, the card badges' sizes, the keyboard dialogs of password sign-in and Link a device, the sign-in QR code scanned from a phone across the room, and the settings' two panes.
