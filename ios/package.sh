#!/bin/bash
# Local macOS build. Signing is intentionally left to Xcode and the device owner.
set -euo pipefail
cd "$(dirname "$0")"
out="$PWD/DerivedData"
xcodebuild -project Synko.xcodeproj -scheme Synko -configuration Release \
    -destination 'generic/platform=iOS' -derivedDataPath "$out" \
    CODE_SIGNING_ALLOWED=NO CODE_SIGNING_REQUIRED=NO build
app="$out/Build/Products/Release-iphoneos/Synko.app"
plutil -lint "$app/Info.plist" "$app/PrivacyInfo.xcprivacy"
test -s "$app/Synko.html" && test -x "$app/Synko"
stage="$(mktemp -d "$out/Stage.XXXXXX")"
mkdir -p "$stage/Payload"
ditto "$app" "$stage/Payload/Synko.app"
version="$(/usr/libexec/PlistBuddy -c 'Print :CFBundleShortVersionString' "$app/Info.plist")"
ipa="$out/Synko-$version-iPhone-sem-assinatura.ipa"
ditto -c -k --norsrc --keepParent "$stage/Payload" "$ipa"
unzip -tq "$ipa"
shasum -a 256 "$ipa"
