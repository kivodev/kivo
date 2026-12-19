#!/bin/bash
# Moving test pattern, elapsed seconds and a quiet, continuous stereo tone.
set -eu
ffmpeg -hide_banner -loglevel error -stats -n \
    -f lavfi -i 'testsrc2=size=1280x720:rate=24' \
    -f lavfi -i 'testsrc=size=640x360:rate=24:decimals=0' \
    -f lavfi -i 'sine=frequency=440:sample_rate=48000:beep_factor=2' \
    -filter_complex '[1:v]crop=192:96:384:136[clock];[0:v][clock]overlay=60:48' \
    -t 210 -c:v libx264 -preset veryfast -pix_fmt yuv420p -g 48 -b:v "${1:-2700}k" \
    -c:a aac -ac 2 -b:a 128k -af volume=0.35 -movflags +faststart "clock-${1:-2700}.mp4"
