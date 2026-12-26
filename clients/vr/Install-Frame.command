#!/bin/zsh
# Install only on the Lepton endpoint selected by the user.
set -eu
cd "${0:A:h}"
export ADB_MDNS=0 ADB_MDNS_OPENSCREEN=0
adb="$HOME/Library/Android/sdk/platform-tools/adb"
if [[ ! -x "$adb" ]]; then adb="$(command -v adb || true)"; fi
fail() {
    print -r -- "$1"
    read -r "?Press Return to close. "
    exit 1
}
[[ -x "$adb" ]] || fail "Android SDK platform-tools are missing."
apk=KivoVR-0.1.12.apk
[[ -f "$apk" ]] || apk=KivoVR.apk
[[ -f "$apk" ]] || fail "Keep the installer and the Kivo VR APK together."
if [[ -f Frame.sha256 ]]; then
    expected="$(head -1 Frame.sha256)"
    actual="$(shasum -a 256 "$apk" | cut -d ' ' -f 1)"
    [[ "$actual" == "$expected" ]] || fail "APK integrity check failed."
fi
print "Open Lepton Development on your Steam Frame and leave the Android window open."
read -r "host?Frame hostname or Wi-Fi IP [frame.local]: "
host=${host:-frame.local}
[[ "$host" == [a-zA-Z0-9]* && "$host" != *[^a-zA-Z0-9.-]* ]] || fail "Enter only the hostname or IPv4 address."
target="$host:5555"
"$adb" connect "$target" || fail "Check Lepton Development and Wi-Fi, then try again."
device() { "$adb" -s "$target" "$@"; }
model="$(device shell getprop ro.product.model)" || fail "Allow ADB access on the headset, then retry."
abi="$(device shell getprop ro.product.cpu.abilist)" || fail "Could not read Android architecture."
[[ "$abi" == *arm64-v8a* ]] || fail "This device does not support the ARM64 build."
print -r -- "Connected to $model at $target."
read -r "confirm?Install and launch Kivo VR on this Steam Frame? [y/N] "
[[ "$confirm" == [Yy] ]] || exit 0
device install -r "$apk" || fail "Installation failed. No existing app was removed."
device shell am start -W -n watch.kivo.vr/com.unity3d.player.UnityPlayerActivity || fail "Launch failed."
print "Try Explore rooms, then Seat. Use the trigger to select and B to go back."
read -r "?Press Return to close. "
