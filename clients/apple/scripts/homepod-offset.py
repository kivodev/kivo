#!/usr/bin/env python3
"""Show packet offsets near a reported cut. Never prints the file name or tags."""
from pathlib import Path
import argparse
import subprocess

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument("file", type=Path)
parser.add_argument("second", type=float, nargs="?", default=88.85)
parser.add_argument("--audio", type=int, default=0, help="audio ordinal, starting at zero")
args = parser.parse_args()
if args.second < 0 or args.audio < 0 or not args.file.is_file():
    parser.error("Choose an existing local file, nonnegative time and audio ordinal.")
proc = subprocess.run(["ffprobe", "-v", "error", "-select_streams", f"a:{args.audio}",
    "-read_intervals", f"%{args.second+5:.3f}", "-show_packets", "-show_entries",
    "packet=pts_time,pos", "-of", "compact=p=0:nk=0", str(args.file.resolve())],
    capture_output=True, text=True)
if proc.returncode:
    parser.error("ffprobe could not read audio packets.")
packets = []
for line in proc.stdout.splitlines():
    fields = dict(field.split("=", 1) for field in line.split("|") if "=" in field)
    try:
        packets.append((float(fields["pts_time"]), int(fields["pos"])))
    except (KeyError, ValueError):
        continue
if not packets:
    parser.error("No timed packets with file offsets for that track.")
pts, offset = min(packets, key=lambda pair: abs(pair[0] - args.second))
if abs(pts-args.second) > 0.5:
    parser.error("No audio packet within half a second of that time.")
print(f"Nearest audio PTS {pts:.3f} s, packet starts at byte {offset:,} ({offset/1e6:.2f} MB).")
print("This is a file offset. Compare with observed loaded ranges for a start at zero.")
