# Server and app compatibility

Kivo has one version. The server, the web app inside it and every app are released together under it, such as 0.6.0. An admin updates the server when they choose, and apps update from their stores, so a server and an app are often on different versions.

## The rules

- The server supports every app released in the last three months. It never removes or renames a call that a supported app uses.
- An app works with servers up to six months old. It hides a feature that an older server lacks.

## The check

Each side states the oldest version of the other that it works with.

- The server states the oldest app it supports as `minAppVersion` in `GET /api/v1/server`, which an app reads before sign-in.
- Each app holds the oldest server it works with.

An app compares the two as it connects to a server, before sign-in, and again each time it reconnects, as it does when the server restarts on another version.

- The server's version is older than the app's oldest server: the app shows **This server needs an update**. The person who runs the server updates it.
- The app's version is older than the server's `minAppVersion`: the app shows **Update Kivo**. The person updates the app.
- Otherwise the app shows nothing and goes on.

Either screen takes the place of sign-in and of that server's screens. **Try again** asks the server what it is again, and **Change server** goes to another server. The app stays signed in. Downloads stay on the phone, and the Downloads tab still shows and plays them.

The check compares versions by major, minor and patch alone. A leading `v` and anything from the first hyphen or plus on are ignored, so a dev build such as `0.6.1-dev+56c0018d` is 0.6.1 and an app's `0.6.0+78` is 0.6.0, and a prerelease is never older than the release it names. A version without the three numbers, such as `dev` or a commit hash, and a server that states no `minAppVersion`, never block: the app goes on.

## Pre-1.0 API cutover

The vocabulary change requires a coordinated update. The first compatible
development builds target 0.5.2, the patch after 0.5.1. Both sides reject
older numbered builds using the existing update screen. This is a pre-1.0
exception to the support windows above. Confirm both minimums against the
first release containing the change before publishing. Deploy the Cast
receiver alongside the server. Its status messages still use Cast protocol 3.

The HTTP API stays under `/api/v1`. Rebuild generated clients from
`server/internal/api/openapi.yaml`. Update third-party integrations before
switching, especially those sending these requests.

- Use `libraryId` for work queries and field values, and `afterWorkId` for list moves.
- Use `libraryLayout` entries with `libraryId` and `pinned` for personal order
  and pins, and `libraryAccess` for grants. Send `rowId` and `shown` for Home updates.
- Read `id` on each scheduled task and `taskId` on requests and activity events.
  Task IDs are stable strings such as `scan-libraries`.
- Use `POST /works/{id}/user-state/dismiss` to hide a resume item without clearing its position.
- Send `played` alone to `PATCH /works/{id}/user-state`. Send `versionId`,
  `playedAt` and `positionMs` together to `POST /works/{id}/offline-progress`.
  Existing outbox records keep their original timestamps.
- On each version, read `audioTrackId` and `subtitleTrackId` for what will play.
  An absent subtitle ID means Off. On the work, `rememberSeriesTracks` tells
  you whether the viewer’s setting applies here. Read `savedSeriesTracks` to
  see which preferences exist, even if a track is unavailable. Send
  `automatic` to clear one preference on the series, or `off` to save subtitles off.
- Supply `saveForSeries` only for explicit audio or subtitle choices. Track IDs
  alone select playback. They never request persistence.
- Read and forget missing catalog entries under `/missing-files`. Omit the
  former status filter. This operation leaves files on disk untouched.

## Raising a minimum

Change both minimums deliberately when the contract requires it.

To stop supporting older apps, raise `MinApp` in `server/internal/version/version.go` to the oldest app release that still works, in the change that removes what the older apps used. A test checks that it does not exceed the current development build. Say so in the release notes: people on older apps see **Update Kivo** once their server updates.

To make the apps need a newer server, raise `MIN_SERVER_VERSION` in `clients/core/src/commonMain/kotlin/watch/kivo/player/core/server/Compatibility.kt` for the iPhone, iPad, Android and Android TV apps, and `minServerVersion` in `server/web/src/tv/compatibility.ts` for the Samsung TV app, to the release whose server the app needs. Prefer hiding the feature on older servers, by comparing the server's version with `compareVersions`, and raise the minimum only when the app can't work at all without the newer server.

Keep to the rules above when raising either: a minimum that cuts off an app newer than three months, or a server newer than six, breaks them.

## The web app and the Cast receiver

The web app ships inside the server, so it is always the server's version and makes no check.

The Cast receiver is hosted and always the newest. It and the server state a Cast protocol number (`castProtocol` in `GET /api/v1/server`), and a receiver that speaks another says which side to update.
