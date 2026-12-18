#!/bin/bash
# Copy only the #374 measurements from the developer's own Apple TV.
set -euo pipefail
cd "$(dirname "$0")/.."
if [[ $# -lt 1 || $# -gt 2 ]]; then
    echo "Usage: $0 'Apple TV name or device ID' [bundle-id]" >&2
    xcrun devicectl list devices
    exit 2
fi

bundle="${2:-}"
if [[ -z "$bundle" ]]; then
    bundle="$(xcodebuild -project Kivo.xcodeproj -target KivoTV -configuration Debug -showBuildSettings |
        awk '$1 == "PRODUCT_BUNDLE_IDENTIFIER" {print $3; found=1} END {if (!found) exit 1}')"
fi
folder="$(mktemp -d "$HOME/Downloads/Kivo374.XXXXXX")"
report="$folder/Kivo374.txt"
xcrun devicectl device copy from --device "$1" --domain-type appDataContainer \
    --domain-identifier "$bundle" --source Library/Caches/Kivo374.txt --destination "$report"
if ! grep -q '^KIVO374 .* begin ' "$report" || grep -qv '^KIVO374 ' "$report"; then
    echo "Unexpected report contents. Use the filtered Xcode console instead." >&2
    exit 1
fi
echo "Captured runs in order"
awk '$5 == "begin" {print $3, $6}' "$report"
echo "Review before attaching: $report"
open -R "$report"
