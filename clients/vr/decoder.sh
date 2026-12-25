#!/bin/sh
# Stage the x64 player dependency locally for a Windows test build.
set -eu
cd "$(dirname "$0")/Builds/Windows"
test -f KivoVR.exe
archive=mpv-dev-x86_64-20261210-git-afd386480c.7z
curl -fLsS "https://github.com/shinchiro/mpv-winbuild-cmake/releases/download/20261210/$archive" -o "$archive"
echo "9f7cb0c52e4e1297aa5ab2e33fe59273b81646a8d93b9361042d8d4c875d3af5  $archive" | shasum -a 256 -c -
tar -xf "$archive" libmpv-2.dll
rm "$archive"
