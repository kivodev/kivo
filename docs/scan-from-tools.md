# Scanning from other tools

Kivo watches library folders and rescans them on a schedule. Network shares often don't report changes, so new files there can wait for the next rescan. A tool or script that adds, replaces or removes media can tell Kivo which folders changed, and Kivo scans only those.

Create an API key in Admin › API keys, then send the paths:

```sh
curl -fsS http://<server>:8484/api/v1/scan \
  -H "Authorization: Bearer $KIVO_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"paths": ["/media/tv/Severance"]}'
```

Kivo answers `202` and scans in the background.

- Give absolute paths as Kivo sees them. If the other tool runs in its own container, its path for the same folder may differ, so translate it first.
- A path can be a folder or a file, and one request can have several.
- If a file was overwritten in place under the same name, send the file's own path, not a folder further up.
- For a folder that was removed, send its old path. Kivo scans the nearest folder above it that still exists.
- If any path isn't in a library folder, Kivo answers `400`, says which one in `errors`, and scans nothing.

API keys have full admin access, so keep them private.
