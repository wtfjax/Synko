#!/bin/sh
# Build either desktop target from a Unix host, without cross-platform SDKs.
set -eu
cd "$(dirname "$0")/.."
target="$(uname -s)"
if [ "$#" -gt 0 ]; then target="$1"; fi
case "$target" in
  Linux|linux) platform=linux; package=linux ;;
  Darwin|darwin|mac|macOS) platform=darwin; package=mac ;;
  *) echo 'Usage: sh desktop/build.sh [linux|mac]' >&2; exit 2 ;;
esac
python3 tools/speech.py "$platform-amd64" "$platform-arm64" "$platform-avx2"
node tools/build.mjs --universal
cp build/universal/Synko.html desktop/Synko.html
(
  cd desktop
  export GOWORK=off CGO_ENABLED=0 GOOS="$platform"
  for arch in amd64 arm64; do
    GOARCH="$arch" go build -trimpath -buildvcs=false -ldflags="-s -w -buildid=" -o "../build/universal/synko-$platform-$arch" .
  done
)
python3 desktop/pack.py --only "$package" --signer "${RCODESIGN:-rcodesign}"
