#!/usr/bin/env python3
"""Run temporary, independent HTTP origins for an AVPlayer comparison."""
import argparse
from contextlib import contextmanager, ExitStack
from ipaddress import IPv4Address
import json
import os
import signal
from pathlib import Path
import secrets
import subprocess
import time
from urllib.error import HTTPError, URLError
from urllib.request import build_opener, ProxyHandler, Request

HTTP = build_opener(ProxyHandler({}))  # keep local traffic off system proxies
ROOT = Path(__file__).resolve().parent


def docker(*args):
    return subprocess.check_output(["docker", *args], text=True).strip()


@contextmanager
def origin(address, port, *args):
    container = docker("run", "-d", "-p", f"{address}::{port}", *args)
    try:
        binding = docker("port", container, f"{port}/tcp").splitlines()[0]
        if not binding.startswith(f"{address}:"):
            raise SystemExit(f"Docker did not bind to {address}.")
        yield "http://" + binding
    finally:
        docker("stop", "-t", "5", container)
        docker("rm", "-v", container)


def api(server, path, body=None, token=None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    data = None if body is None else json.dumps(body).encode()
    req = Request(f"{server}/api/v1/{path}", data, headers)
    with HTTP.open(req, timeout=10) as response:
        return json.load(response)


def wait_for(read, what):
    for _ in range(90):
        try:
            result = read()
            if result:
                return result
        except HTTPError:
            raise
        except (URLError, ConnectionError, TimeoutError):
            pass
        time.sleep(1)
    raise SystemExit(f"Timed out waiting for {what}.")


def kivo(stack, address, clip):
    # Finish first-run setup on localhost before publishing the disposable server.
    volume = docker("volume", "create")
    stack.callback(docker, "volume", "rm", volume)
    args = ("--platform", "linux/amd64", "-v", volume + ":/data",
            "-v", f"{clip}:/media/Clock{clip.suffix}:ro", "-e", "KIVO_UPDATE_CHECK=false",
            "ghcr.io/kivodev/kivo:0.6.2")
    login = dict(username="lab", password=secrets.token_hex(8), kind="app", name="AVPlayer")
    with origin("127.0.0.1", 8484, *args) as local:
        wait_for(lambda: api(local, "server"), "Kivo setup")
        api(local, "setup", login)
    server = stack.enter_context(origin(address, 8484, *args))
    info = wait_for(lambda: api(server, "server"), "Kivo")
    token = api(server, "sessions", login)["token"]
    library = api(server, "libraries", dict(name="Clips", kind="videos", folders=["/media"]), token)
    query = dict(libraryId=library["id"], query=dict(kinds=["video"]))
    items = wait_for(lambda: api(server, "works/query", query, token)["items"], "video scan")
    # Require the original file. Never silently substitute HLS or convert audio.
    caps = dict(file=dict(containers=["mp4"]), subtitles=[],
                video=[dict(codec=c, delivery=["file"]) for c in ("h264", "hevc")],
                audio=[dict(codec="aac", delivery=["file"], maxChannels=2)])
    play = api(server, "plays", dict(workId=items[0]["id"], capabilities=caps,
                                     positionMs=0, subtitleTrackId="off"), token)
    if play["delivery"] != "file" or len(play["parts"]) != 1:
        raise SystemExit("Kivo did not return a single direct file.")
    print(f"Kivo {info['version']} Direct Play confirmed.")
    print(f"Optional Kivo app control only: {server}   lab   {login['password']}")
    return server + "/api/v1/" + play["url"]


def check_ranges(url, clip):
    size = clip.stat().st_size
    with clip.open("rb") as source:
        for start in (0, size // 2, size - 4096):
            end = start + 4095
            req = Request(url, headers={"Range": f"bytes={start}-{end}"})
            with HTTP.open(req, timeout=10) as response:
                source.seek(start)
                if (response.status != 206 or
                        response.headers.get("Content-Range") != f"bytes {start}-{end}/{size}" or
                        response.read(4097) != source.read(4096)):
                    raise SystemExit("Incorrect HTTP range response. Do not use this run.")
    return True


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("clip", type=Path)
    parser.add_argument("--host", type=IPv4Address, default="127.0.0.1", help="Mac LAN IPv4 for a physical TV")
    parser.add_argument("--static-only", action="store_true", help="use nginx alone, without Kivo")
    args = parser.parse_args()
    clip = args.clip.resolve()
    if not clip.is_file() or clip.suffix.lower() not in (".mp4", ".m4v") or clip.stat().st_size < 8192:
        parser.error("Choose an MP4 or M4V clip.")
    if not args.host.is_private or args.host.is_unspecified or args.host.is_multicast:
        parser.error("Use loopback or a private LAN address on this Mac.")
    with ExitStack() as stack:
        path = "/" + secrets.token_hex(16) + ".mp4"
        ranges = ROOT / f"ranges-{time.time_ns()}.log"
        ranges.touch(mode=0o600)
        server = stack.enter_context(origin(
            args.host, 80,
            "-v", f"{ROOT / 'static.conf'}:/etc/nginx/conf.d/default.conf:ro",
            "-v", f"{ranges}:/var/log/nginx/ranges.log",
            "-v", f"{clip}:/usr/share/nginx/html{path}:ro",
            "nginx:alpine",
        ))
        urls = dict(STATIC_CLIP=server + path, SERVER_CLIP="")
        if not args.static_only:
            urls["SERVER_CLIP"] = kivo(stack, args.host, clip)
        for url in urls.values():
            if url:
                wait_for(lambda: check_ranges(url, clip), "HTTP range responses")
        print("Start, middle and end ranges match the source.")
        print(f"Static file request log: {ranges.name}")
        # Rebuilding with a second clip should use the same signing identity.
        suffix = ROOT / ".bundle-suffix"
        if not suffix.exists():
            suffix.write_text(secrets.token_hex(5))
        env = dict(os.environ, **urls, LAB_SUFFIX=suffix.read_text().strip())
        subprocess.run(["xcodegen", "generate"], cwd=ROOT, env=env, check=True)
        print("Run PlaybackLab.xcodeproj in Xcode. Leave this terminal open. Ctrl-C stops the servers.", flush=True)
        while True:
            time.sleep(60)


if __name__ == "__main__":
    signal.signal(signal.SIGTERM, signal.default_int_handler)
    try:
        main()
    except KeyboardInterrupt:
        pass
    except HTTPError as e:
        raise SystemExit(f"Local HTTP {e.code}. Check the file, network and Docker setup.") from None
