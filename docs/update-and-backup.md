# Updating, backing up and restoring

These commands assume the container is named `kivo` and its folders are the ones in the [README](../README.md#server). Change the paths to yours. On Windows, see [the end](#windows).

## Updating

Download the new image, remove the container, then run the same `docker run` command as before:

```sh
docker pull ghcr.io/kivodev/kivo:latest
docker stop kivo
docker rm kivo
```

Your library, accounts and watch history are in `/data`, so removing the container doesn't touch them. To choose when you move to a new version, use its number instead of `latest`, such as `ghcr.io/kivodev/kivo:0.7.2`.

When a new version changes the database, Kivo first saves a copy beside it, such as `/data/kivo.db.v81.snapshot`. The number is the database's version, not Kivo's. These copies aren't removed automatically. Once you're happy with the new version you can delete them.

## Backing up

Kivo backs up its database every night to `/data/backups` and keeps the newest seven. The database holds your accounts, libraries, settings and watch history.

Those backups are on the same disk as the database, and don't include images you uploaded or subtitles Kivo downloaded. To keep everything, and be safe from a failed disk, copy `/data` and `/config` to another one, with Kivo stopped:

```sh
docker stop kivo
cp -a /path/to/data /path/to/config /path/to/backup/
docker start kivo
```

You don't need `/cache`, which Kivo rebuilds. Kivo never backs up your media.

## Restoring

Restoring replaces the database, so anything since the backup is lost, such as watch history. Stop Kivo, restore the backup you want, then start it again:

```sh
docker stop kivo
docker run --rm \
  -v /path/to/config:/config \
  -v /path/to/data:/data \
  ghcr.io/kivodev/kivo:latest \
  kivo restore -config /config/server.toml /data/backups/kivo-20261220-090000.000.db
docker start kivo
```

If you set `PUID` and `PGID` on your container, pass the same ones here with `-e`.

## Going back to an earlier version

An earlier version can't open a database that a newer one has changed. Stop Kivo, restore the copy saved before the update, such as `/data/kivo.db.v81.snapshot`, then remove the container and run the earlier version by its number.

## Windows

To update, choose Quit from the tray icon, then run the new installer, or replace the folder with the new zip's. Your library is in `%ProgramData%\Kivo`, which neither one touches.

Backups are in `%ProgramData%\Kivo\backups`. To restore one, quit Kivo and run this in PowerShell from Kivo's folder:

```powershell
.\kivo.exe restore "$env:ProgramData\Kivo\backups\kivo-20261220-090000.000.db"
```
