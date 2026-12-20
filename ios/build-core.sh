#!/bin/bash
# Xcode pre-build phase. Use local dependencies and Xcode's signing identity.
set -euo pipefail
export PATH="/opt/homebrew/bin:/usr/local/go/bin:/usr/local/bin:$PATH"
export GOTOOLCHAIN=local GOPROXY=off GOWORK=off
cd "$SRCROOT"
out="$DERIVED_FILE_DIR/Go"
resources="$TARGET_BUILD_DIR/$UNLOCALIZED_RESOURCES_FOLDER_PATH"
mkdir -p "$out" "$resources"
if command -v node >/dev/null && node -e 'process.exit(Number(process.versions.node.split(".")[0]) < 18 ? 1 : 0)' >/dev/null 2>&1; then
    SYNKO_IOS_OUTPUT="$out" node ../tools/build.mjs --iphone
elif [[ -s Generated/Synko.html && -s Generated/Interface.sha256 ]]; then
    /usr/bin/shasum -a 256 -c Generated/Interface.sha256 >/dev/null || {
        echo "error: A interface mudou. Instale Node.js 22+ para recompilar." >&2; exit 1;
    }
    cp Generated/Synko.html "$out/Synko.html"
else
    echo "error: Instale Node.js 22+ ou use o pacote do projeto com a interface pronta." >&2
    exit 1
fi
cp "$out/Synko.html" "$resources/Synko.html"

case "$PLATFORM_NAME" in
    iphoneos) suffix=""; speech_slice="ios-arm64" ;;
    iphonesimulator) suffix="-simulator"; speech_slice="ios-arm64_x86_64-simulator" ;;
    *) echo "error: Escolha um iPhone ou simulador de iPhone." >&2; exit 1 ;;
esac
speech="$SRCROOT/../build/speech"
model="ggml-base-q5_1.bin"
fw="$speech/build-apple/whisper.xcframework/$speech_slice/whisper.framework"
if [[ ! -f "$fw/whisper" || ! -f "$speech/$model" ]]; then
    echo 'error: Prepare o ditado com python3 tools/speech.py ios na raiz do projeto.' >&2
    exit 1
fi
echo "422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898  $speech/$model" | shasum -a 256 -c -
cp "$speech/$model" "$resources/"
ditto "$fw" "$out/whisper.framework"
embedded="$TARGET_BUILD_DIR/$FRAMEWORKS_FOLDER_PATH/whisper.framework"
mkdir -p "$embedded"
cp "$fw/Info.plist" "$fw/whisper" "$embedded/"
chmod +x "$embedded/whisper"
if [[ "${CODE_SIGNING_ALLOWED:-NO}" == YES && -n "${EXPANDED_CODE_SIGN_IDENTITY:-}" ]]; then
    /usr/bin/codesign --force --sign "$EXPANDED_CODE_SIGN_IDENTITY" --timestamp=none "$embedded"
fi
# The ZIP contains both arm64 archives. A machine with a recent Go toolchain
# rebuilds the package. An older installation must not fetch an update.
if ! command -v go >/dev/null || ! go env GOVERSION | /usr/bin/awk -F'[. ]' '
    { sub(/^go/,"",$1); good = ($1+0 > 1 || ($1+0 == 1 && $2+0 >= 25)) }
    END { exit !good }
'; then
    if [[ "$ARCHS" == arm64 && -s "Generated/$PLATFORM_NAME/libSynko.a" ]]; then
        /usr/bin/shasum -a 256 -c "Generated/$PLATFORM_NAME/Core.sha256" >/dev/null || {
            echo "error: O núcleo mudou. Instale Go 1.25+ e recompile." >&2; exit 1;
        }
        cp "Generated/$PLATFORM_NAME/libSynko.a" "Generated/$PLATFORM_NAME/libSynko.h" "$out/"
        exit 0
    fi
    echo "error: Instale Go 1.25+ para esta arquitetura, ou use o projeto pré-compilado para iPhone arm64." >&2
    exit 1
fi
SDK="$(xcrun --sdk "$PLATFORM_NAME" --show-sdk-path)"
clang_path="$(xcrun --sdk "$PLATFORM_NAME" --find clang)"
export CC="\"$clang_path\""
export CGO_ENABLED=1 GOOS=ios
export GOCACHE="$PROJECT_TEMP_DIR/go-cache"
cd Core
archives=()
for arch in $ARCHS; do
    case "$arch" in
        arm64) export GOARCH=arm64 ;;
        x86_64) export GOARCH=amd64 ;;
        *) echo "error: Arquitetura não suportada: $arch" >&2; exit 1 ;;
    esac
    flags="-target $arch-apple-ios$IPHONEOS_DEPLOYMENT_TARGET$suffix -isysroot \"$SDK\""
    export CGO_CFLAGS="-O2 -g0 $flags"
    export CGO_LDFLAGS="$flags"
    folder="$out/$arch"
    mkdir -p "$folder"
    go build -buildmode=c-archive -tags netgo,osusergo -buildvcs=false -trimpath \
        -ldflags="-s -w -buildid=" -o "$folder/libSynko.a" ./bridge
    cp "$folder/libSynko.h" "$out/libSynko.h"
    archives+=("$folder/libSynko.a")
done
if [[ ${#archives[@]} -eq 1 ]]; then
    cp "${archives[0]}" "$out/libSynko.a"
else
    xcrun lipo -create "${archives[@]}" -output "$out/libSynko.a"
fi
