"""Offline checks for an unsigned Synko iPhone IPA. Uses Python 3.10+ only."""
from __future__ import annotations
import argparse
import hashlib
from pathlib import Path, PurePosixPath
import plistlib
import re
import struct
import zipfile
import xml.etree.ElementTree as ET


def require(value, name):
    if not value:
        raise ValueError(name)


VOICE_PATH = "@rpath/whisper.framework/whisper"
MODEL_SHA = "422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898"
WHISPER_SHA = "64129343da044b08012ad143af5f148281e34581d673fa4045971fc9d0aab9ae"

def macho(exe: bytes, minimum: str, framework=False):
    magic, cpu, sub, typ, count, total, flags, reserved = struct.unpack_from("<8I", exe)
    require((magic, cpu, typ) == (0xFEEDFACF, 0x0100000C, 6 if framework else 2), "expected arm64 Mach-O")
    require((framework or flags & 0x200000) and flags & 1, "requires PIE and resolved imports")
    require(count < 600 and total + 32 <= len(exe), "load command bounds")
    cursor = 32
    commands = set()
    dylibs = []
    segs = {}
    version = tuple(map(int, minimum.split(".")))
    for _ in range(count):
        cmd, length = struct.unpack_from("<II", exe, cursor)
        require(8 <= length <= 32 + total - cursor and length % 8 == 0, "invalid command length")
        part = exe[cursor:cursor + length]
        commands.add(cmd)
        if cmd == 0x32:
            platform, target = struct.unpack_from("<II", part, 8)
            require(platform == 2, "expected iOS device, not a simulator")
            require((target >> 16, target >> 8 & 255) == version[:2], "deployment target mismatch")
        elif cmd in (0xd, 0x8000001c):
            path = part[struct.unpack_from("<I", part, 8)[0]:].split(b"\x00", 1)[0].decode("ascii")
            require((cmd == 0xd and framework and path == VOICE_PATH) or
                    (cmd == 0x8000001c and not framework and path == "@executable_path/Frameworks"), "unexpected install path "+path)
        elif cmd in (0xc, 0x80000018, 0x8000001f, 0x80000023):
            start = struct.unpack_from("<I", part, 8)[0]
            path = part[start:].split(b"\x00", 1)[0].decode("ascii")
            require(path.startswith(("/System/Library/Frameworks/", "/usr/lib/")) or
                    (not framework and path == VOICE_PATH), "unexpected dependency " + path)
            require(".." not in path.split("/"), "invalid dylib path")
            dylibs.append(path)
        elif cmd == 0x19:
            name, vm, vs, off, size, prot, initial = struct.unpack_from("<16s4Q2I", part, 8)
            name = name.rstrip(b"\x00").decode()
            require(off + size <= len(exe), "segment outside executable")
            require((initial & 6) != 6, "writable executable segment")
            segs[name] = (off, size)
        elif cmd == 0x80000028:
            entry = struct.unpack_from("<Q", part, 8)[0]
        cursor += length
    require(cursor == 32 + total, "load command size")
    require(0x1d not in commands, "expected unsigned binary")
    if framework:
        require({0x32, 0xd}.issubset(commands) and b"_whisper_full" in exe, "invalid recognition framework")
        return len(dylibs)
    require({0x32, 0x80000028, 0xe, 0x8000001c}.issubset(commands), "missing platform, entry or loader")
    require(VOICE_PATH in dylibs, "missing local dictation")
    start, size = segs["__TEXT"]
    require(start + total + 32 <= entry < start + size and entry % 4 == 0, "bad entry point")
    require({"__TEXT", "__DATA", "__LINKEDIT"}.issubset(segs), "incomplete executable")
    for fw in ["UIKit", "WebKit", "Network", "Security", "AVFAudio", "PhotosUI", "QuickLook", "AudioToolbox", "UserNotifications"]:
        require(any(p.endswith("/" + fw) for p in dylibs), "missing " + fw)
    for name in [b"SynkoController", b"SynkoScene", b"SynkoApp", b"Synko-1|",
                 b"requestAuthorizationWithOptions:completionHandler:", b"addNotificationRequest:withCompletionHandler:",
                 b"userNotificationCenter:willPresentNotification:withCompletionHandler:"]:
        require(name in exe, "missing app component " + str(name))
    return len(dylibs)


def package(path: Path, source: Path | None = None):
    root = "Payload/Synko.app/"
    with zipfile.ZipFile(path) as z:
        names = z.namelist()
        require(len(names) == len(set(names)), "duplicate ZIP entry")
        for entry in z.infolist():
            name = entry.filename
            require(name == "Payload/" or name.startswith(root), "unexpected outer file")
            require("\\" not in name and ".." not in PurePosixPath(name).parts, "unsafe name")
            require(entry.file_size < 128 << 20 and entry.external_attr >> 28 != 10, "suspicious entry")
            require(not name.endswith((".mobileprovision", ".p12", ".pem", ".key")) and "_CodeSignature/" not in name, "unexpected signature material")
        require(z.testzip() is None, "corrupt zip entry")
        def read(file):
            return z.read(root + file)
        info = plistlib.loads(read("Info.plist"))
        require("$(" not in str(info), "unexpanded build variable")
        require(info["CFBundlePackageType"] == "APPL" and info["CFBundleExecutable"] == "Synko", "app identity")
        require(info["UIDeviceFamily"] == [1] and info["CFBundleSupportedPlatforms"] == ["iPhoneOS"], "wrong device family")
        require(info["UIFileSharingEnabled"] and info["LSSupportsOpeningDocumentsInPlace"], "Documents not available")
        for key in ["NSCameraUsageDescription", "NSMicrophoneUsageDescription", "NSLocalNetworkUsageDescription"]:
            require(info.get(key), "missing purpose " + key)
        scene = info["UIApplicationSceneManifest"]["UISceneConfigurations"]["UIWindowSceneSessionRoleApplication"][0]
        require(scene["UISceneDelegateClassName"] == "SynkoScene", "scene delegate mismatch")
        require(not plistlib.loads(read("PrivacyInfo.xcprivacy"))["NSPrivacyTracking"], "unexpected tracking declaration")
        require(z.getinfo(root + "Synko").external_attr >> 16 & 0o111, "missing executable bit")
        count = macho(read("Synko"), info["MinimumOSVersion"])
        directory = "Frameworks/whisper.framework/"
        fw_info = plistlib.loads(read(directory+"Info.plist"))
        require(fw_info["CFBundleIdentifier"] == "org.ggml.whisper" and fw_info["CFBundleExecutable"]=="whisper", "framework metadata")
        require(z.getinfo(root+directory+"whisper").external_attr >> 16 & 0o111, "framework permissions")
        library = read(directory+"whisper")
        require(hashlib.sha256(library).hexdigest()==WHISPER_SHA, "unexpected framework")
        macho(library, fw_info['MinimumOSVersion'], True)
        require(hashlib.sha256(read("ggml-base-q5_1.bin")).hexdigest()==MODEL_SHA, "incorrect dictation model")
        icons = info["CFBundleIcons"]["CFBundlePrimaryIcon"]["CFBundleIconFiles"]
        if root + "Assets.car" not in names:
            require("AppIcon60x60" in icons, "missing app icon")
            for icon in icons:
                for scale in [2, 3]:
                    blob = read(f"{icon}@{scale}x.png")
                    width = int(icon.rsplit("x", 1)[1]) * scale
                    require(blob.startswith(b"\x89PNG\r\n\x1a\n") and blob[25] == 2, "expected RGB PNG")
                    require(struct.unpack_from(">II", blob, 16) == (width, width), "icon dimensions")
        page = read("Synko.html")
        require(b"messageHandlers.synko.postMessage" in page and b"connect-src 'none'" in page, "invalid offline UI")
        require(not any(s in page for s in [b"function fixtures", b"previewEvents", b"Serra da Mantiqueira"]), "preview data in application")
        require(not re.search(rb'(?:src|href)=["\x27](https?:|//|file:)', page), "external resource")
        if source:
            require(page == (source / "Generated/Synko.html").read_bytes(), "different packaged interface")
            require(plistlib.loads(read("PrivacyInfo.xcprivacy")) == plistlib.loads((source / "App/PrivacyInfo.xcprivacy").read_bytes()), "privacy manifest mismatch")
        print(f'IPA {info["CFBundleShortVersionString"]} | arm64 | iOS {info["MinimumOSVersion"]}+ | {count-1} system libraries + local Whisper | unsigned')


def project(ios: Path):
    ios = ios.resolve()
    config = (ios / "Synko.xcodeproj/project.pbxproj").read_text(encoding="utf-8")
    scheme = ET.parse(ios / "Synko.xcodeproj/xcshareddata/xcschemes/Synko.xcscheme")
    for ref in scheme.iter("BuildableReference"):
        require(ref.attrib["BlueprintIdentifier"] + " /* Synko */ = {" in config, "invalid target identifier")
    for file in list((ios / "App").glob("*.m")):
        require(file.name + " in Sources" in config, "missing native source " + file.name)
    for name in ("dictate.c", "mac-input.c"):
        require(name+" in Sources" in config and (ios.parent/"speech"/name).is_file(), "missing "+name)
    for file in ["README.md", "build-core.sh", "package.sh", "Synko.xcconfig", "App/Info.plist", "App/PrivacyInfo.xcprivacy"]:
        require((ios / file).is_file() and Path(file).name in config, "missing " + file)
    for manifest in ["Interface.sha256", "iphoneos/Core.sha256", "iphonesimulator/Core.sha256"]:
        rows = (ios / "Generated" / manifest).read_text(encoding="utf-8").splitlines()
        require(rows, "empty manifest")
        for row in rows:
            digest, relative = row.split("  ", 1)
            file = (ios / relative).resolve()
            require(file.is_relative_to(ios.parent), "file outside project")
            require(hashlib.sha256(file.read_bytes()).hexdigest() == digest, "mismatch " + relative)
        print(manifest, len(rows), "OK")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("ipa", type=Path)
    parser.add_argument("--project", action="store_true", help="Check the source ZIP with its prebuilt files")
    args = parser.parse_args()
    home = Path(__file__).resolve().parents[1] if args.project else None
    if home:
        project(home)
    package(args.ipa, home)
    print(hashlib.sha256(args.ipa.read_bytes()).hexdigest(), args.ipa.name)
