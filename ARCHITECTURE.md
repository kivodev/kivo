# Kivo architecture

This document covers how Kivo is put together: the parts, the main flows, and the reasons behind the larger design choices. It's for people working on Kivo. Implementation details live in the code.

## What Kivo is

Kivo is a self-hosted media server for one household or a group of friends. It catalogues movies, TV shows, other videos and audiobooks from folders on disk, describes them with metadata from online providers, and streams them to Kivo's own apps on phones, tablets, TVs and browsers.

Its main goals:

- **Watch state is never lost.** Moving, renaming, upgrading or re-identifying a file keeps its history and resume position.
- **Play the file whenever possible.** Kivo prefers playing a file as it is, then repackaging it, and transcodes only what a device can't play, showing the reason.
- **Responsive.** Browsing stays quick during a large first scan, and a far seek in a transcode starts quickly.
- **Safe on the internet.** Every request is authenticated and authorized, and no long-lived secret appears in a URL.
- **Easy to run.** One container (or one binary) with a config directory, a data directory and a cache. The project runs no cloud account, relay or telemetry service.

## The pieces

```mermaid
flowchart TB
    subgraph apps["Apps"]
        ios["iPhone & iPad<br/>(SwiftUI)"]
        atv["Android TV<br/>(Compose)"]
        web["Web client<br/>(React, TypeScript)"]
        tizen["Samsung TV<br/>(packaged web client)"]
        webos["LG TV<br/>(packaged web client)"]
        cast["Cast receiver<br/>(static page)"]
    end

    core["Shared Kotlin core"]

    subgraph gen["Generated API clients, one OpenAPI contract"]
        kt["Kotlin client"]
        ts["TypeScript types"]
    end

    server["Kivo server<br/>(Go, one process)"]
    db[("SQLite database")]
    ff["ffmpeg / ffprobe<br/>(child processes)"]
    media["Media folders<br/>(read-only)"]

    ios --> core
    atv --> core
    core --> kt
    web --> ts
    tizen --> ts
    webos --> ts
    kt -- "HTTPS + WebSocket<br/>(live events)" --> server
    ts -- "HTTPS + WebSocket<br/>(live events)" --> server
    cast -- "HTTPS: plays, media" --> server
    server --> db
    server --> ff
    server --> media
```

### The server

The server is one Go process (`server/cmd/kivo`). `run` in `server.go` creates the directories, opens the database and passes it to `newServer` in `wiring.go`, which constructs the services and registers background tasks in display order. `run` starts workers and listeners, drains HTTP requests and stops the workers before closing the database. It serves the HTTP API and the web client, runs the background work, and plans transcodes. It runs ffmpeg and ffprobe as child processes, one per job, so a crash or hang costs one job and never the server. Container parsing that Kivo does itself, such as reading Matroska cues and MP4 boxes, runs in-process.

State lives in SQLite, opened by the pure-Go `ncruces/go-sqlite3` driver, so the server builds without cgo and cross-compiles easily. Queries are SQL files compiled by sqlc. Everything that can be rebuilt (artwork, preview thumbnails, extracted subtitles, transcode segments) lives in the cache directory and can be deleted at any time. Artwork, previews, extracted subtitles, and marker fingerprints share a free-space monitor. At startup each service clears only its own unfinished cache writes.

The server's packages live under `server/internal`, one component per package, arranged in layers. A component may import components in its own layer or below, never above, and the imports must stay acyclic:

```
 cmd/kivo   builds every component, wires them together, runs them
 api        HTTP, WebSocket, authentication, access, diagnostics
 serving    playback  downloads
 planning   mediaplan
 transcoding transcode
 pipeline   scan  metadata  identify  previews  markers  subtitles
 domain     catalog  workquery  userstate  query
 accounts   users  auth
 runtime    store  config  tasks  activity  discovery
 leaves     fault  id  events  disk  keylock  atomicfile  cachedir  egress
            media  parse  version  delivery
```

The main components:

- **`store`** opens the database, runs forward-only migrations, and takes snapshots and backups. It's the only package that knows the SQLite driver.
- **`config`** serves typed settings: bootstrap settings from `server.toml` or `KIVO_*` environment variables, everything else from the database.
- **`catalog`** holds what exists: libraries and their folders, files, tracks, versions, works, people, collections, book series and the search index.
- **`scan`** reconciles the file system into the catalog: it walks and watches folders, probes files and detects moves.
- **`identify`** decides which work each folder and file is, from names, IDs in paths, NFO files and provider searches.
- **`metadata`** fetches provider data and artwork through `egress`, reads NFO files and local artwork, and normalizes it all into the catalog.
- **`media`** is the typed interface to media work: probing, keyframe indexes, artwork re-encoding, transcodes and conversions. Its `ffmpeg` subpackage turns those requests into command lines and its `container` subpackage parses MP4 and Matroska.
- **`transcode`** writes HLS playlists, runs one ffmpeg job per play, handles seeks, paces jobs and stores segments. It also runs download conversions.
- **`delivery`** decides how to deliver each track from the source, client capabilities, quality limits and available encoders. It depends only on `media` and `id` inside the server.
- **`mediaplan`** chooses versions and tracks, remembers series track choices through `userstate`, checks available encoders, coordinates subtitle extraction and starts transcodes for both live and offline use.
- **`playback`** runs live plays, enforces stream limits, authorizes media requests and saves progress.
- **`downloads`** owns the download table and its background tasks. Unfinished downloads stay queued in SQLite. The active worker reports progress and keeps a converted file only when its ready state commits. Neither serving package imports the other in production.
- **`previews`**, **`subtitles`** and **`markers`** prepare work ahead of time: scrub thumbnails, extracted subtitles and fonts, and intro and credits markers.
- **`users`**, **`auth`** and **`userstate`** hold accounts, permissions and sidebar library pins, credentials and sessions, and watch state, lists and each account's Home layout.
- **`workquery`** defines fields, operators, rule groups and sorting for grids and smart lists. It validates requests and saved JSON. When people merge, it rewrites only person rules and `userstate` saves the changes in the merge transaction.
- **`query`** compiles work queries into SQL and answers UI reads, applying the caller's permissions, ordering and pagination. Invalid smart lists stay off Home and return no works.
- **`tasks`** runs all background work, and **`events`** fans out live-update hints.
- **`version`** holds the server's version and checks once a day whether a newer Kivo release is out, for the admin's notice.
- **`api`** exposes it all over HTTP and WebSocket. In `internal/api`, `api.go` registers routes and `handlers.go` groups the generated operations by the services they call. Handlers may combine reads from several services. They run no SQL and hold no domain rules. `media.go` serves live and offline files through the same HTTP range and cache handling. Playback checks the play ID and current grants. Download files require the owner and current download permission.

Tests in `internal/archtest` enforce the layers and check the imports of pure packages such as `delivery`. They also check that only `egress` makes outbound requests, each component writes only the tables and columns it owns, and only `store` begins and ends transactions.

### The API contract

`server/internal/api/openapi.yaml` is the contract between the server and every client. The server generates its request and response types from it with oapi-codegen, and also embeds the spec at run time: each operation's access level is declared there (`x-kivo-access`), and the server refuses to start if an operation lacks one. The web client gets TypeScript types from it with openapi-typescript (`server/web/src/api/schema.d.ts`), and the native apps get a Kotlin client from openapi-generator (`clients/core/openapi`). Generated code is committed and checked in CI, so a change to the spec shows up as a change to every client.

The contract is long-lived and grows by addition. Clients treat enum values as open strings and ignore fields they don't know, so an older app keeps working against a newer server. The values the native apps branch on, such as kinds, sorts, states, track types and deliveries, are Kotlin enums with an `Unknown` case for a value they don't know.

### The shared Kotlin core

The native apps are two UI codebases on one Kotlin Multiplatform core (`clients/core`). Everything that must behave the same on every device lives there: the server connection and sign-in, discovery, the play protocol, capability reports, live events, downloads, settings, format words and the main screens' models. The core imports no UI toolkit and no player; each platform implements a handful of small interfaces (the device, the player engine, book audio, the capability probe, download transport, secure storage and, on phones, the Cast link).

Apps reach the core through two objects in its `session` package: `KivoClient`, one per app, and `KivoSession`, one per signed-in server. The client's state is what the app's root shows: starting, signing in, can't reach the server, or signed in. Each session exposes `home` for the feed and its layout, `lists` for manual lists and the smart list editor, `library` for browsing, search and detail pages, and `workActions` for card actions that survive navigation. They share one cache of recently seen cards. Live events invalidate that cache for the whole session.

The apps use these screen models and actions.

- **Library grid.** A library's tabs, sort and filters, remembered per device, and its paged grid.
- **Library search.** Each screen gets a `LibrarySearch`. It waits for typing to pause, cancels obsolete requests and keeps the last answer while fetching the next one. Core groups matches in display order. The apps choose labels and which rows to show.
- **Smart lists.** `SmartListEditor` loads editable drafts, previews counts, finds field values and saves validated changes. The native forms own navigation and cancel reads when inputs change.
- **Detail page.** A movie, series, season or episode, with seasons, episodes, versions, track choices and My List. The season picker follows the selection immediately. While the next season loads, Core keeps the previous episodes, their heading and their actions together. Removing a season clears its rows.
- **Video player.** The play controller over the platform's engine, and the screen around it: the next episode, qualities, scrub previews, when the controls hide, and where the player goes when it's done.
- **Playback options.** The video player and Cast remote expose the tracks, versions and qualities their menus can offer. Downloads keep a fixed version and quality and offer only tracks available on the device.
- **Book player.** Chapters, speed and the sleep timer.
- **Cast remote.** The Cast session, what the TV plays, and where to carry on here when casting stops. A handoff sends the current position, version and tracks. Local playback stops only when the remote accepts the request. Later receiver errors appear on the remote.
- **Work actions.** A session can change played status, update list membership or remove a title from Continue Watching or Continue Listening. These actions finish even if the user leaves the screen.

A change the user makes returns done or a problem rather than throwing, so every app reports the same failures. When a live event arrives, open pages and the session cache (`Known`) share the rules in `session/Refreshing.kt` for deciding what changed. For example, finishing an episode can change both its watched mark and the series’ Next Up recommendation. Layout, navigation, words, the player engine and platform services such as Picture in Picture and background transfers stay native.

Each media load has its own callbacks. Android detaches the Media3 listener and position timer before replacing a load, even when a book reuses its player or the media session briefly retains a video player. Apple replaces the AVPlayer item without interrupting Picture in Picture and ignores callbacks from previous items. Each Now Playing session keeps its command registrations until the player closes.

The core talks to the server through the generated `:openapi` module over Ktor, and keeps downloads in a SQLDelight database. Swift sees the core through SKIE, so suspend functions become `async throws` and flows become async sequences.

Its packages under `watch.kivo.player.core` are arranged in layers, enforced by `ArchTest` (including that every domain package stays strictly off the network):

```
 session    KivoClient, KivoSession, Session*, AppleDevice, GridPager, SavedGrids, Known, screen models (VideoPlayer, BookPlayerModel, CastRemote, LibraryGrid, WorkPage)
 transport  downloads (SQLDelight store, transfers, offline play)  server (connection, address trust, discovery, live events, reachability, bandwidth, compatibility, sign-in)
 domain     player  books  cast  catalog  display  settings  (all 100% offline)
 leaves     (root: Load, Done, RequestProblem, internal helpers)  caps
```

### The clients

- **Web** (`server/web`). React and TypeScript, built with Vite, with TanStack Router and Query, hls.js for streams, and JASSUB and libpgs for styled and image subtitles. It holds every admin screen as well as the viewing app, and it's embedded into the server binary at build time. A TV build of the same code (`VITE_KIVO_TV=1`) adds remote-control focus navigation for television screens.
- **iPhone, iPad and Apple TV** (`clients/apple`). SwiftUI, with AVPlayer for playback, its own overlay for styled and image subtitles, background downloads, AirPlay, Picture in Picture, and a Google Cast sender. The Apple TV app plays in the system's player and fills Top Shelf with Continue Watching. Both apps compile the code in `Shared` and use the `KivoUI` framework. The project is generated from `project.yml` with XcodeGen.
- **Android TV, Google TV and Android phones** (`clients/android`). Jetpack Compose with Compose for TV, and Media3 for playback. It runs on Fire TV too. One APK in four modules: `app` picks the TV or phone interface at launch, `tv` and `mobile` hold their screens (the phone's with downloads and a Google Cast sender), and `platform` holds the core's Android implementations, such as the Media3 engine and the downloads' transfers on WorkManager.
- **Samsung TV** (`clients/tizen`). The web client's TV build packaged into a Tizen web app, so the app's code ships in the package and only data, artwork and media come from the server. It keeps an app session's token rather than a cookie, and uses Samsung's own player for direct play.
- **LG TV** (`clients/webos`). The same packaged TV build as a webOS web app, installed in Developer Mode; it isn't in LG's store.
- **Cast receiver** (`clients/chromecast`). A Google Cast Web Receiver: a static page with no build step, no server address and no secret in it. One hosted copy serves every Kivo server, since each cast names its own server.

Design tokens (`shared/tokens.json`) are generated into each client's theme. Display tables (`shared/display/`: names of codecs, languages, playback reasons and so on) are shared by the server, the web client and the Kotlin core, and shared test vectors keep their wording identical. The server names tracks and versions from them (`Track.name`, `Track.fullName`, `Version.name`), and clients show those names as sent.

## How things work

### Scanning and identifying media

Scanning answers "which files are present, new, changed or gone", and identification answers "which work is this", in separate packages. A library has one or more folders. A scan walks each folder, skipping directories whose modification time hasn't changed, and records new and changed files in small batches as it goes. Files that have vanished are only marked gone at the end of a run, after safety checks, so a crash mid-walk or an unmounted disk never makes a library look empty. A folder that's unreadable or suddenly empty is flagged unreachable and left alone. A directory inside it that can't be read is left as it was too, and read again by the next scan. Gone files are hidden at once but their rows are kept for a while, so a file that comes back returns with its history.

Changes are found three ways: a file watcher on local disks (fsnotify), a periodic full rescan as a backstop for network shares that send no events, and a scan on request (from the admin pages or another tool).

Each new or changed file is probed with ffprobe. The probe stores tracks, chapters and a summary, and a hash of the file's first and last bytes. When a new file matches a known file that has disappeared (same size, same edge hash), the scan treats it as a move and keeps the old row's ID and everything attached to it.

Identification runs at the end of each library scan (with a worker pool) and on demand for admin match/refresh actions. It works per top-level folder. It classifies files (extras, ignored files), groups them into versions, and decides which work the folder is. For movies and series, a manual match or unmatch takes precedence. Next come IDs in paths such as `{tmdb-438631}`, then IDs in NFO files, then a title search. An unchanged successful lookup is reused. A provider outage leaves the folder pending for retry. The parser (`parse`) follows the folder and naming conventions people already use, and is tested against published fixture sets in `server/testdata/naming`. Audiobooks are identified from their folder layout and tags and then filled in from Audible.

A probed file appears as a provisional work before any provider answers. Automatic identification and manual fixes plan episode placements before entering the write transaction. Fix Match and Unmatch lock folders in a consistent order and skip any folder already linked to another work. A manual fix applies all affected folders, clears artwork for a replaced identity and schedules one refresh of the root and its matched descendants. Queued work starts after commit. A refresh checks the match revision before saving results or recording a failure, so a correction invalidates any refresh still in flight. Metadata and artwork arrive later from TMDb (movies and shows) and Audible through Audnexus (books), all fetched through `egress`. A movie's trailers on YouTube are kept as links; the thumbnail of each is fetched from YouTube's image server (`i.ytimg.com`) by the server and stored like any artwork, so no app loads anything from YouTube until a trailer is opened there.

### Data model and identity

Kivo separates the **work** (what you watch: a movie, a series, a season, an episode, a book), the **version** (one playable copy: one file for video, or one or more files for an audiobook) and each account's **state** for a work. Works and versions are many-to-many: a double-episode file is one version covering two works.

Every row gets a random UUIDv7. No ID is derived from a path, name or hash, which is what lets files move freely. A root work (a movie, series, video or book) is identified with its folder: renaming the folder keeps the work, and fixing a match re-describes the work in place rather than replacing it, so watch state never has to be moved between works. Cleanup keeps unavailable works with user data and their folder links. A title returning to the same folder can therefore recover its history. Resume positions are elapsed time from the start of the work. Scans leave them unchanged.

Each component is the only writer of its own tables, and writes that span components share one transaction passed in by the caller. Bulk maintenance runs in short batches. Renaming or merging a person or book series is a single edit. Its name, credits or memberships, field locks and indexes commit together. A catalog batch records affected works, including the old season when an episode moves or merges. At the end of the batch it looks up their ancestors together and rebuilds each library entry once.

### Background work

All background work runs as tasks of one in-memory runner (`internal/tasks`): scans, identification, metadata refreshes, previews, markers, subtitle extraction, download preparation, removing libraries and folders, cache prunes and database backups. The Tasks page shows scheduled runs in Library or Maintenance. Direct requests appear under On demand while active and share the same workers. Run now lets an active run continue past the maintenance window. A cancelled item keeps its worker slot and ID until it returns. Its progress disappears immediately. A replacement shows as waiting. Other items can start in free slots. While the runner records a result or waits for a cancelled function to return, it holds at most one request for the next run. Stopping the task clears that request.

Scan on the Libraries page queues one library. Each requested library has its own On demand row. Finding files, reading files and matching each report their own counts. Other on-demand work groups outstanding items by task and shows the current step. Scan all libraries on either page starts the same task as the periodic scan. It checks every library, skipping unchanged directories unless a full walk is due or requested. Stop on a library affects just that library. Stop on the scheduled row ends the sweep. Stop under On demand cancels only the requests in that row, even if a sweep is working on the same library. The task Stop endpoint requires a scope of `run` or `requests`. The scanner decides which watcher paths to combine. The runner takes or drops the entire request under one lock. The API asks for individual progress on scans and a summary for other tasks. Step changes trigger an event immediately, subject to the event bus’s one-second batching. Counts within a step update at most every five seconds. A forced walk only clears the request number it saw when it started, so a later forced scan still lists every directory. The Libraries page reads queued and running scans together. An unreachable folder keeps its catalog entries until the next scheduled or requested scan can read it.

A task's work is either one function or a list of items, and it runs nightly, every so often, or on demand. The runner keeps no durable queue. A task that works through items reads what's pending from its feature's own tables every time it looks for work (for example, the files with no previews at their current generation), and records each outcome in those same tables. A feature can also request items directly. These requests wait in memory and take the next free worker in arrival order. Each worker records whether it took a direct request or an item from the run. The active run counts distinct items as it discovers them. A whole attempt from either source covers that item for the active run. Partial and cancelled requests leave it available to the run. A repeated request keeps its place in line. Requests for an item already running put it at the back of the queue once it finishes, at most once per execution. A restart loses in-memory requests. Unfinished work recorded in feature tables stays pending, and periodic library scans catch missed watcher events. Every file has a generation number that changes when its content does, and background results are committed only if the generation still matches, so a result for an old version of a file is dropped.

Nightly tasks run in a maintenance window the admin sets. On-demand tasks, such as preparing downloads, have no runs. At startup, each on-demand task adds unfinished items to its request queue once. After startup it only responds to new requests. Newly added media is enqueued, so it can be processed immediately. Background ffmpeg runs at low OS priority so it stays out of playback's way.

Metadata refreshes run nightly on each library's refresh days, or at once when asked, and a failed one is listed on the Tasks page for retry. Image files nothing refers to, including any a failed refresh encoded, are removed by the nightly prune.

### A play, from capability report to stream

```mermaid
sequenceDiagram
    participant C as Client
    participant S as Server (playback)
    participant T as Transcode / ffmpeg

    C->>S: Start play: capability report + settings
    Note over S: Decide each track:<br/>direct play / copy / transcode
    Note over S: Check limits, pick encoder
    S->>T: Plan job, playlist
    S-->>C: Play: delivery, tracks, reasons, media URLs
    C->>S: GET file / playlist / segments
    S->>T: Authorize by play
    Note over T: Run ffmpeg from the play position, paced
    loop Every few seconds
        C->>S: Heartbeat (position, track switches)
        Note over S: Save progress
    end
```

**The capability report.** A client starts a play by reporting what the device can decode, measured on the device: each codec it plays, with ceilings such as profile, level, bit depth, resolution, channels and HDR formats, and whether it works in a whole file, inside an HLS stream, or (for subtitles) as a separate file. The report is facts, never policy. User choices (allow direct play, burn subtitles, quality) travel separately, so a decision can tell "can't" apart from "chose not to".

**Selecting media.** Plays, downloads and download estimates use the same planner in `mediaplan`. A `Selection` identifies the work and any requested version and tracks. A track can select its version. With neither specified, the planner keeps a playable resume version. Otherwise it prefers the first playable version in the same edition that avoids video encoding. An omitted subtitle follows preferences, while an explicit zero ID disables subtitles. A start or heartbeat reports track IDs separately from `saveForSeries`. Only deliberate choices listed there can update series preferences. Restarts and periodic reports carry the current tracks without saving them. A queued download keeps its original selections when prepared, even if preferences change.

**The decision.** The server decides each track separately with `delivery.Decide`, a pure function covered by golden tests. The first rung that works wins:

1. **Direct play.** The file as it is, over HTTP range requests.
2. **Direct stream.** The same tracks repackaged into fragmented MP4 over HLS by an ffmpeg copy job. This needs a usable keyframe index in the container.
3. **Audio transcode.** The video is copied and the audio is transcoded.
4. **Video transcode.** On a hardware accelerator when one is available and passed its tests, otherwise on the CPU.

Any track that isn't played directly moves the whole play to HLS, and a burned-in subtitle forces a video transcode. The planner chooses tracks using account and series preferences. It can substitute compatible same-language audio for direct play while preserving explicit choices, commentary and audio descriptions. The delivery decision checks subtitle requirements and direct play, then chooses audio before budgeting the remaining stream bitrate for video. Now Playing, HLS playlists and download conversion estimates use the same total bitrate from that decision.

Every track carries a reason code for its rung, named for the capability or limit it failed, such as an unsupported codec, a bandwidth limit or a missing keyframe index. Clients word these from the shared display tables, so the player's stream info can say exactly why something is transcoding. A play that can't be made at all is refused with its own code, and clients tell "busy, try later" apart from "not playable".

**Transcoding.** A video transcode produces 8-bit SDR H.264, or HEVC where the client plays it and an accelerator can encode it, at no more than 1080p. Each play runs one ffmpeg process from the play position, writing fragmented MP4 to a pipe. Kivo's own splitter (`media/container`, built on mp4ff) cuts it into segments, each served as soon as it's complete, and the full playlist is written up front so the player can seek anywhere. A seek into segments already made is served from disk; a far seek stops the job and starts a new one at the seek point. When a job gets far enough ahead of the player, `transcode` pauses it and resumes it as the player catches up. A play keeps one encoder for its whole life, because all its segments share one initialization segment, and its transcode runs until the play ends. New streams are refused while the cache disk is below a free-space floor.

**Fill-to-cap rate control.** A stream's bitrate is a cap it never exceeds: the lowest of the quality the user picked, the account's or server's remote limit for plays from outside the local networks, and a share of measured bandwidth for Auto. Every encoder runs in VBR with the cap as its peak and an average just under it, so a stream fills its budget and stays inside it, the same way on every backend. The quality menu offers a fixed ladder of caps, each labelled with the height a transcode at that cap is sent at.

**Plays and media URLs.** Plays live in memory. The server serves original files only for direct plays. A cancelled start releases its stream and slots. After publication the session owns the stream, so an individual request can end without stopping playback. The client sends a heartbeat with its position. An HLS play that stops hearing from its client expires after two minutes, stopping its job and saving its last position; a direct-file play leaves active Now Playing and frees its stream-limit slot after two minutes, while keeping a 12-hour dormant lease so paused players can resume or seek without re-creating the session (until explicitly stopped). Media URLs carry the play's random ID rather than a session token. That ID is a narrowly scoped capability: on every request the server resolves the play to its owner and checks current permissions, so revoking access takes effect immediately. On a playback failure the client can request a replacement at the same position with the same version and tracks. The replacement encodes video and audio. If hardware encoding failed, it retries on the CPU. A full software transcode has no further fallback.

**Audio.** The server mixes surround down for stereo clients, keeping dialogue audible, and an optional dialogue boost raises the centre channel. Boost can accompany a video transcode that was already required. It never forces one on its own.

**Subtitles.** Text subtitles go to the client as WebVTT, either as a file or inside the stream. Styled ASS and image-based PGS subtitles are extracted ahead of time, with their fonts, so clients that can draw them get files from the first play, and clients that can't get them burned into the video. A stream can carry unprepared text as WebVTT when the client supports it. If the selected track needs extraction for burn-in or external display, playback waits for that extraction.

### Downloads

The iPhone, iPad and Android phone apps download books, movies and episodes to play without the server. A download is one version of one work, at one of three tiers:

- **Original.** The file as it is, when the device plays it.
- **High.** A 1080p conversion aimed at a quality suitable for any screen, keeping surround audio.
- **Standard.** A smaller 1080p conversion aimed at phone viewing, with stereo audio.

Users decide when to delete their local downloads. Signing out hides them until the same account signs back into the same server. Core scopes offline playback and pending progress to that account. Storage settings show only aggregate usage for other accounts. Clearing every account’s local copies requires explicit confirmation and works even when signed out. Pending progress survives cleanup.

New file requests require a visible work and a version that still belongs to it. Cleanup selects and removes expired rows in one transaction so a concurrent retry cannot lose a requeued download.

Core requests the estimated version and quality. An unavailable video quality is refused to avoid unexpectedly large transfers. In Core, `Downloads` coordinates the device lifecycle. `DownloadRequests` shares one pending request per account and work across callers. `DownloadSync` reconciles the server queue and recovers missing copies. `DownloadStore` writes each file manifest in a transaction under the same lock used by transfers.

For a season or series, Core reads every season before showing a plan. It omits episodes already requested or stored on the device and totals the sizes at each quality available for every remaining playable episode. It submits requests in episode order. An individual refusal leaves later episodes eligible. If the device runs out of space or the server becomes unreachable, Core stops and reports how many requests started, failed or remain unattempted.

The server plans a download the way it plans a play, but always as whole files. It sends the original when the device plays it and it's no larger than the tier allows; otherwise it converts to an MP4 in **one pass**, copying what it can (remuxing when only the container is wrong, copying video and converting audio when that's enough) and encoding video only when it must. Unlike a stream, a conversion aims at a picture quality under the tier's cap rather than filling the cap, so easy material produces smaller files. Subtitles are prepared before a download is ready, so a finished download is complete even if the device goes offline as soon as it has it.

Downloads are a server resource of their own. A download that needs conversion waits in line for the Downloads task, which prepares them in the order they were asked for, at low priority, without counting against the server's transcode limit. If the source is unreadable, the download fails and the user can retry it. Each download reports whether it's waiting or preparing, with its progress and time left. Converted files are kept until the app has them or no longer wants them, or for a limited time.

**Transfer** runs in the platform's background transfer service, so it continues with the app closed and resumes by HTTP range after a drop or relaunch; each file's size and SHA-256 are checked on arrival. Progress made offline goes to an outbox that's sent when the server is reachable, and the newest position wins across devices.

### Live events

Clients keep a WebSocket open to `/api/v1/events` while in the foreground. The server publishes small hints on an in-process bus (`internal/events`): a library changed, a user's watch state changed, a play ended, downloads moved, tasks progressed. Events carry only IDs and counts with a scope (a library, a user, admins), never content. Clients react by refetching through the normal API, which applies the caller's permissions.

Delivery is never promised. Bursty kinds are merged and sent at most once per interval, and a subscriber that falls behind gets a resync frame and refetches what's on screen. Nothing is persisted or replayed.

### Sign-in and device linking

Passwords are hashed with argon2id, and sign-in attempts are throttled per address and per account and address, so one attacker can't lock a user out. Session and API tokens are random, stored only as hashes, and never accepted in query strings.

The web client uses an HttpOnly, SameSite cookie. Apps send their session's token in the `Authorization` header. Each app or browser has a client ID, so signing in again from the same device replaces its session rather than adding one. An account can see where it's signed in and sign any session out; a signed-out device is refused at its next request and its event socket closes.

**Device linking** signs in a TV or a phone without typing a password, using an RFC 8628 device authorization grant against the server itself. The new device asks for a short code and shows it along with a QR code of the server's `/link` page. Someone already signed in approves or denies it, at `/link` or from Link a device in an app. The approver sees details the new device can't spoof: its platform, whether it's on the home network, and when it asked. The device polls with a separate secret that never leaves it, so someone who reads the code off the screen can't use it to sign in elsewhere.

**Finding and trusting the server.** The server advertises itself on the local network as a `_kivo._tcp` DNS-SD service (`internal/discovery`), which the apps browse with Bonjour and NSD. An app sends its token to an HTTPS address its certificate vouches for, but to a plain-HTTP address only after that address proves, on the network the device is on now, that it's the same server: the app sends a fresh challenge and the server signs it with its identity key, an ECDSA P-256 key it makes on first start and keeps in its database. The app learns the public key at sign-in and checks every proof against it; an address whose proof doesn't verify isn't trusted, and with no key the app uses only HTTPS addresses. This keeps a token from going to a different server that happens to use the same private address on another network.

**Casting.** To cast, a signed-in sender creates a short-lived cast token tied to its session and sends it to the receiver over the Cast channel, with the server's ID and addresses. The receiver picks the address that answers as that server, measures the TV's capabilities, and starts and heartbeats the play itself, so the cast continues after the phone leaves. A cast token reaches only the routes a receiver needs, as an ordinary user, and ends with its session.

**Authorization** is default-deny. Every operation's access level is declared in the spec. Something an account can't see returns 404, the same as something that doesn't exist, and tests call every route without credentials and as an account with no library access to check that nothing leaks.

### HDR tone mapping and hardware acceleration

At startup the server finds the devices that might encode video (Intel Quick Sync and VA-API, AMD VA-API, NVIDIA NVENC) and test-encodes short clips on each through the real segment pipeline, covering each output codec, decoding, tone mapping and subtitle drawing. It uses only what passed. The startup check in `cmd/kivo` reports hardware and configuration problems to the activity feed. Admins can leave it on Automatic, choose one accelerator or turn acceleration off, and the transcoding settings explain why an accelerator can't be used.

The planner builds the delivery input from caller preferences and the selected source. At startup it checks the planned video encode against a fresh device snapshot and uses that same snapshot to select the encoder. The planner finalizes playback with `OpenPlayback` and converts downloads with `ConvertDownload`. Direct playback needs no stream, including when an optional dialogue boost cannot start and the file can play unchanged. Video encodes and boosted streams wait for their first segment. Ordinary remuxes start immediately. If an accelerated job reports an encoder or unclassified process failure before output, the planner retries once on the CPU. After a client reports a failure, the planner decides whether another delivery is possible. Playback owns the replacement session and preserves its position and track choices. Only encoder errors on an accelerated job raise a GPU problem.

HDR sources are tone-mapped to SDR for transcodes, on the GPU when the accelerator supports it and on the CPU otherwise, all to the same target. A Dolby Vision file plays as Dolby Vision on a device that lists its profile, and otherwise by its base layer where that layer is HDR10, HLG or SDR. Profile 7, which can't be rewritten to a single-layer profile, is stripped to HDR10 when its video is copied.

Kivo ships a patched ffmpeg build (jellyfin-ffmpeg) for its GPU tone-mapping filters and driver fixes, as a separate binary in the container image. Running ffmpeg as a separate process keeps the GPL-licensed build at a process boundary and lets it be upgraded on its own.

## Key decisions

**Go and one process.** Most of the server is orchestration, SQL and HTTP, where Go is a good fit, and a pure-Go SQLite driver keeps builds free of cgo. One process with ffmpeg as child jobs is simpler to run than a set of services, and still isolates the part most likely to crash.

**SQLite only.** A household server doesn't need a database server. SQLite in WAL mode, with one writer connection and a read pool, handles the load, and backup is copying a file. The data directory must be on a local disk, since SQLite on network file systems can corrupt.

**Identity that doesn't depend on paths.** Random IDs, move detection by content and the rule that a work is its folder mean watch state survives everything people do to their libraries. A match describes a work; it never moves or merges one.

**The server decides.** Anything two clients would otherwise both work out (the playback rung and its reason, default tracks, next up, sorting, the quality ladder) comes from the server. Clients measure their device, report it and play what they're told. This keeps behavior consistent across platforms and makes new clients cheaper.

**Tasks read their work from the data.** Tasks ask the database what's left rather than keep a queue, so nothing drifts out of step with the data and a restart loses nothing.

**A shared core, native UI.** Policy lives once, in Kotlin, and is tested once. Each platform keeps a native UI and its native player, which suits video playback and TV remote navigation better than a shared UI would.

**One path for outbound requests.** All internet requests go through `egress`, which allows HTTPS to public addresses only, checked on the address actually dialled. A provider response can't point the server at the local network.

## Where things live

```
server/
  cmd/kivo/            main, the admin CLI (reset-password, restore), and the one place components are wired
  internal/            one package per component (see "The server" above)
    api/openapi.yaml   the API contract
    archtest/          tests that enforce layering, egress, table ownership and transactions
    delivery/          track decisions for plays and downloads, with golden tests
    media/container/   MP4 and Matroska parsing, keyframes, the fMP4 segment splitter
    media/ffmpeg/      ffmpeg command lines, accelerator detection
    parse/             the file and folder name parser, for video and audiobook paths
    version/           the server's version, which release-please raises, the version parser and the release check
  web/                 the web client (React, TypeScript), embedded into the server at build
  testdata/naming/     naming fixtures from permissively licensed projects
  docker/              the container entrypoint and an Unraid template
  Dockerfile           the server image, with the web client and ffmpeg
  Makefile             build, test, lint, generate
shared/
  tokens.json          design tokens for every client
  display/             display tables and the test vectors the clients share
  brand/               logos and icons
clients/
  core/                the Kotlin Multiplatform core shared by the native apps
    openapi/           the Kotlin API client, generated from openapi.yaml (client-facing operations)
    tokens/            generators from tokens.json to Compose and SwiftUI themes
  android/             the Android app, for TVs and phones (including benchmark/)
  apple/               the iPhone and iPad app (SwiftUI, XcodeGen); see FIRST-RUN.md
  tizen/               the Samsung TV packaging of the web client's TV build
  webos/               the LG TV packaging of the same build
  chromecast/          the Google Cast Web Receiver
docs/
  reverse-proxy.md     running behind a reverse proxy
  reset-password.md    resetting a password from the command line
  scan-from-tools.md   asking for a scan of changed folders over the API
```
