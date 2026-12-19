"""Validate Synko 0.5.0 outputs offline. Does not sign, install, upload or change a device.

For the local build, use --assemble to also create the project ZIP,
the guide and SHA256SUMS.txt. Run without arguments to verify a release.
The Inno payload check is specific to the single solid LZMA2 block in Synko-05.iss.
The ad hoc CodeDirectory check covers data integrity only, not Apple trust.
"""
from __future__ import annotations

import argparse
import hashlib
import io
import lzma
import os
import plistlib
import posixpath
import re
import stat
import struct
import subprocess
import sys
import tarfile
import tempfile
import zipfile
from pathlib import Path, PurePosixPath

ROOT = Path(__file__).resolve().parents[1]
BUILD = ROOT / 'build/universal'
OUT = ROOT / 'dist/universal'
VERSION = '0.5.0'
PREFIX = f'Synko-{VERSION}-'
IPA = PREFIX + 'iPhone-sem-assinatura.ipa'
MAC = PREFIX + 'macOS-Universal.zip'
PROJECT = PREFIX + 'Projeto.zip'
GUIDE = PREFIX + 'Guia.txt'
PREVIEW = PREFIX + 'Mac-Linux.png'
MANIFEST = 'SHA256SUMS.txt'
ARCHES = {'amd64': 62, 'arm64': 183}
FILES = sorted([MAC, IPA, PROJECT, GUIDE, PREVIEW, PREFIX + 'Android.apk',
                PREFIX + 'Windows-x64-Setup.exe', PREFIX + 'Windows-x64.exe'] +
               [PREFIX + 'Linux-' + a + ext for a in ARCHES for ext in ('.tar.gz', '.deb')])


def check(ok, reason):
    if not ok:
        raise ValueError(reason)


def digest(blob):
    return hashlib.sha256(blob).digest()


def app_file(name):
    path = OUT / name
    check(path.is_file() and path.stat().st_size > 0 and not path.is_symlink(), name)
    return path.read_bytes()


def safe_name(s):
    p = PurePosixPath(s)
    return not (p.is_absolute() or '..' in p.parts or '\\' in s or ':' in s or '\0' in s)


def checked_zip(z):
    check(len(set(z.namelist())) == len(z.namelist()) and z.testzip() is None, 'ZIP integrity')
    for entry in z.infolist():
        check(safe_name(entry.filename) and not stat.S_ISLNK(entry.external_attr >> 16), entry.filename)


def verify_slice(data, info, resources, label):
    """Validate platform, code pages and special slots of our SHA-256 ad hoc build."""
    cursor, target, blob, off = 32, None, None, None
    for _ in range(struct.unpack_from('<I', data, 16)[0]):
        cmd, length = struct.unpack_from('<II', data, cursor)
        if cmd == 50:  # LC_BUILD_VERSION
            target = struct.unpack_from('<II', data, cursor + 8)
        if cmd == 29:  # LC_CODE_SIGNATURE
            off, size = struct.unpack_from('<II', data, cursor + 8)
            blob = data[off:off + size]
        cursor += length
    check(target == (1, 13 << 16) and blob, 'macOS target or code directory')
    magic, total, n = struct.unpack_from('>III', blob)
    check(magic == 0xfade0cc0 and total <= len(blob), 'signature envelope')
    parts = {}
    for i in range(n):
        typ, start = struct.unpack_from('>II', blob, 12 + 8*i)
        size = struct.unpack_from('>I', blob, start + 4)[0]
        check(size >= 8 and start + size <= total and typ not in parts, 'signature layout')
        parts[typ] = blob[start:start + size]
    cd = parts[0]
    tag, _, _, flags, at, identifier, specials, count, end, width, algo, _, power = struct.unpack_from('>9I4B', cd)
    check(tag == 0xfade0c02 and flags & 2 and len(parts.get(65536, b'')) <= 8, 'expected local signature')
    check(cd[identifier:].split(b'\0')[0] == b'br.com.synko.Synko', 'identifier')
    check((specials, width, algo, power, end) == (3, 32, 2, 12, off), 'unexpected code directory')
    check(count == (end + 4095)//4096, 'page count')
    for k, raw in enumerate((info, parts[2], resources), 1):
        p = at - k*width
        check(digest(raw) == cd[p:p+width], f'{label} special slot {k}')
    for i in range(count):
        p = at + i*width
        check(digest(data[i*4096:min((i+1)*4096, end)]) == cd[p:p+width], f'{label} page {i}')
    print('Mac', label, count, 'pages, ad hoc hashes OK')


def verify_mac(page):
    base = 'Synko.app/Contents/'
    with zipfile.ZipFile(OUT / MAC) as z:
        checked_zip(z)
        info = z.read(base + 'Info.plist')
        meta = plistlib.loads(info)
        check(meta['CFBundleShortVersionString'] == VERSION and meta['LSMinimumSystemVersion'] == '13.0', 'Mac version')
        check(meta['NSLocalNetworkUsageDescription'] and meta['NSDownloadsFolderUsageDescription'], 'Mac permissions')
        check(z.read('Como usar.txt') == (ROOT / 'desktop/USO.txt').read_bytes(), 'Mac instructions')
        check(z.read(base + 'Resources/LICENSE') == (ROOT / 'LICENSE').read_bytes(), 'Mac license')
        resources = z.read(base + '_CodeSignature/CodeResources')
        contents = plistlib.loads(resources)['files2']
        check({n[len(base):] for n in z.namelist() if n.startswith(base + 'Resources/')} == set(contents), 'resource list')
        for name, entry in contents.items():
            check(digest(z.read(base + name)) == entry['hash2'], name)
        main = base + 'MacOS/Synko'
        check(z.getinfo(main).external_attr >> 16 & 0o111 == 0o111, main)
        fat = z.read(main)
        check(struct.unpack_from('>II', fat) == (0xcafebabe, 2), 'universal header')
        last = 48
        for i, (name, expected) in enumerate([('Intel', 0x01000007), ('Apple Silicon', 0x0100000c)]):
            cpu, sub, off, size, align = struct.unpack_from('>5I', fat, 8 + 20*i)
            h = fat[off:off+size]
            check(off >= last and align == 14 and off % 16384 == 0 and cpu == expected and len(h) == size, name)
            check(struct.unpack_from('<4I', h) == (0xfeedfacf, cpu, sub, 2) and page in h, 'Mac executable or UI')
            verify_slice(h, info, resources, name)
            last = off + size


def deb_parts(data):
    check(data.startswith(b'!<arch>\n'), 'Debian header')
    pos, files = 8, {}
    while pos < len(data):
        head = data[pos:pos+60]
        check(len(head) == 60 and head[-2:] == bytes((96, 10)), 'ar entry')
        name = head[:16].strip().rstrip(b'/').decode()
        size = int(head[48:58])
        pos += 60
        check(name not in files and 0 <= size <= len(data)-pos, name)
        files[name] = data[pos:pos+size]
        pos += size + size % 2
    check(list(files) == ['debian-binary', 'control.tar.gz', 'data.tar.gz'] and files['debian-binary'] == b'2.0\n', 'deb format')
    return files


def untar(data):
    files = {}
    with tarfile.open(fileobj=io.BytesIO(data), mode='r:gz') as t:
        for entry in t:
            name = entry.name.removeprefix('./')
            check(safe_name(name) and name not in files and (entry.isfile() or entry.isdir()), name)
            if entry.isdir():
                continue
            files[name] = (t.extractfile(entry).read(), entry.mode)
    return files


def verify_linux(page):
    for arch, machine in ARCHES.items():
        stem = PREFIX + 'Linux-' + arch
        ar = deb_parts(app_file(stem + '.deb'))
        control = untar(ar['control.tar.gz'])
        meta = control['control'][0].decode().splitlines()
        check('Package: synko' in meta and 'Architecture: ' + arch in meta and 'Version: ' + VERSION in meta, arch)
        files = untar(ar['data.tar.gz'])
        hashes = {n: hashlib.md5(data, usedforsecurity=False).hexdigest() for n, (data, _) in files.items()}
        check({n: d for d,n in (row.split('  ', 1) for row in control['md5sums'][0].decode().splitlines())} == hashes, 'deb sums')
        portable = untar(app_file(stem + '.tar.gz'))
        binary, mode = files['usr/bin/synko']
        check(portable['Synko/synko'] == (binary, 0o755) and mode == 0o755, 'executable bits')
        check(files['usr/share/doc/synko/Como-usar.txt'][0] == portable['Synko/Como-usar.txt'][0]
              == (ROOT / 'desktop/USO.txt').read_bytes(), 'Linux guide')
        check(files['usr/share/doc/synko/LICENSE'][0] == portable['Synko/Licencas/LICENSE'][0]
              == (ROOT / 'LICENSE').read_bytes(), 'Linux license')
        check(binary[:6] == b'\x7fELF\x02\x01' and struct.unpack_from('<H', binary, 18)[0] == machine, arch)
        check(page in binary, 'Linux UI')
        print('Linux', arch, 'DEB + tar.gz OK')


def inno_compression_input(exe):
    # The compiler normalizes relative x86 CALL/JMP operands per 64 KiB block before LZMA2.
    data = bytearray(exe)
    instruction = re.compile(rb'[\xe8\xe9]')
    for start in range(0, len(data), 65536):
        pos = start
        limit = min(start + 65536, len(data)) - 4
        while (m := instruction.search(data, pos, limit)):
            i = m.end()
            pos = i + 4
            if data[i + 3] in (0, 255):
                value = int.from_bytes(data[i:i+4], 'little')
                data[i:i+3] = ((value + pos) & 0xffffff).to_bytes(3, 'little')
                if value & 0x800000:
                    data[i+3] ^= 255
    return bytes(data)


def verify_windows(page):
    exe = app_file(PREFIX + 'Windows-x64.exe')
    setup = app_file(PREFIX + 'Windows-x64-Setup.exe')
    for b in [exe, setup]:
        pe = struct.unpack_from('<I', b, 60)[0]
        check(b[:2] == b'MZ' and b[pe:pe+6] == b'PE\0\0\x64\x86', 'Windows x64 format')
        check(VERSION.encode('utf-16le') in b, 'Windows version')
    check(page in exe and b'SynkoCore.exe' in exe, 'Windows UI and engine')
    mark = b'zlb\x1a'
    check(setup.count(mark) == 1, 'Inno solid block')
    pos = setup.index(mark) + len(mark)
    param = setup[pos]
    check(param <= 28, 'Unexpected LZMA2 dictionary')
    size = (2 + (param & 1)) << (11 + (param >> 1))
    decoder = lzma.LZMADecompressor(format=lzma.FORMAT_RAW, filters=[{'id': lzma.FILTER_LZMA2, 'dict_size': size}])
    payload = decoder.decompress(setup[pos+1:], max_length=32 << 20)
    check(decoder.eof and payload.startswith(inno_compression_input(exe)), 'Windows setup executable mismatch')
    extra = payload[len(exe):]
    for file in ('LICENSE', 'assets/licenses/Lucide.txt', 'assets/licenses/Manrope.txt', 'assets/licenses/WebView2-Notice.txt',
                 'assets/licenses/WebView2.txt', 'ios/Go-LICENSE.txt'):
        license = (ROOT / file).read_bytes()
        check(license in extra, file)
        extra = extra.replace(license, b'', 1)
    check(not extra, 'Windows installer payload')
    print('Windows portable + installer payload OK')


def verify_apps():
    page = (ROOT / 'desktop/Synko.html').read_bytes()
    check(b'const universal=true' in page and b"connect-src 'none'" in page and b'previewEvents' not in page, 'desktop UI')
    verify_mac(page)
    verify_linux(page)
    verify_windows(page)
    with zipfile.ZipFile(OUT / (PREFIX + 'Android.apk')) as z:
        checked_zip(z)
        check(z.read('assets/Synko.html') == page and z.read('classes.dex').startswith(b'dex\n'), 'Android')
    print('Android UI + DEX OK (use apksigner to verify certificate)')
    subprocess.run([sys.executable, str(ROOT / 'ios/tests/verify.py'), str(OUT / IPA), '--project'], check=True)
    check(app_file(PREVIEW) == (ROOT / 'docs/mac-linux.png').read_bytes(), 'preview image')


# Keep the distribution local and narrow. Only project files admitted by Git,
# plus specific pre-built resources for the two Apple targets, are eligible.
FOLDERS = {'src', 'ios', 'tools', 'tests', 'assets', 'installer', 'android', 'desktop', 'windows', 'docs'}
TOP = {'README.md', 'LICENSE', '.gitattributes', '.gitignore'}
EXTENSIONS = set('java txt sh mod sum go py cs js png iss json m plist xcprivacy h md xcconfig pbxproj xcscheme c html mjs ps1 css xml woff2 svg ico'.split())
EXTRA = {'desktop/Synko.html', 'ios/Generated/Synko.html', 'ios/Generated/Interface.sha256'}
EXTRA.update(f'ios/Generated/{a}/{v}' for a in ['iphoneos', 'iphonesimulator'] for v in ['Core.sha256', 'libSynko.a', 'libSynko.h'])
EXTRA.update(f'ios/Generated/icons/AppIcon{s}x{s}@{scale}x.png' for s in (20, 29, 40, 60) for scale in (2, 3))
PRIVATE = re.compile(rb'(?:[A-Za-z]:[\\/]+Users[\\/]+|/Users/|/home/)[a-z0-9_.-]+[\\/]|'
                     rb'gh[pousr]_[a-z0-9]{26,}|github_pat_[a-z0-9_]{22,}|-----BEGIN [A-Z ]*PRIVATE KEY-----|'
                     rb'agent-[a-z0-9]{8}-[a-z0-9]{4}-', re.I)


def inputs():
    git = ['git', '-C', str(ROOT)]
    check(Path(subprocess.check_output(git+['rev-parse','--show-toplevel']).decode().strip()).resolve() == ROOT,
          'Assemble from the project checkout')
    items = subprocess.check_output(git + ['ls-files', '-z', '--cached', '--others', '--exclude-standard'])
    names = {name.decode('utf-8') for name in items.split(b'\0') if name}
    names |= EXTRA
    for name in sorted(names):
        path = ROOT / name
        local = PurePosixPath(name)
        check(safe_name(name) and (name in TOP or name in EXTRA or
              local.parts[0] in FOLDERS and local.suffix[1:] in EXTENSIONS), 'Review project file ' + name)
        check(path.is_file() and path.resolve() == path, name)
        blob = path.read_bytes()
        check(not PRIVATE.search(blob), 'Potential private content; review file ' + name)
        yield name, blob


def source_zip(target):
    with zipfile.ZipFile(target, 'w') as z:
        for name, data in inputs():
            entry = zipfile.ZipInfo('Synko/' + name, (2026, 12, 18, 12, 0, 0))
            entry.compress_type = zipfile.ZIP_DEFLATED
            entry.create_system = 3
            entry.external_attr = (stat.S_IFREG | (0o755 if name.endswith('.sh') else 0o644)) << 16
            z.writestr(entry, data)


def verify_project(target):
    with zipfile.ZipFile(target) as z:
        checked_zip(z)
        required = EXTRA | TOP | {'desktop/native_darwin.go', 'desktop/native_linux.go', 'android/LinkService.java',
                                   'ios/Synko.xcodeproj/project.pbxproj', 'desktop/windows/LinkClient.cs', 'windows/Program.cs',
                                   'desktop/USO.txt', 'ios/README.md', 'docs/Guia-0.5.0.txt', 'docs/mac-linux.png',
                                   'tools/universal.ps1', 'desktop/pack.py', 'desktop/build.sh', 'installer/Synko-05.iss'}
        members = set(z.namelist())
        check({'Synko/' + name for name in required}.issubset(members), 'Missing project inputs')
        # Check the archived dependencies, not only the files on the build host.
        # Xcode can reuse either arm64 archive only if the source hashes match.
        for manifest in ('Interface.sha256', 'iphoneos/Core.sha256', 'iphonesimulator/Core.sha256'):
            rows = z.read('Synko/ios/Generated/' + manifest).decode('utf-8').splitlines()
            check(rows, 'Empty Apple manifest ' + manifest)
            if manifest == 'Interface.sha256':
                check(digest(z.read('Synko/LICENSE')).hex() + '  ../LICENSE' in rows, 'Missing Synko license hash')
            for row in rows:
                expected, rel = row.split('  ', 1)
                member = posixpath.normpath(posixpath.join('Synko/ios', rel))
                check(member.startswith('Synko/') and member in members, 'Missing Apple input ' + rel)
                check(digest(z.read(member)).hex() == expected, 'Changed Apple input ' + rel)
        for entry in z.infolist():
            check(entry.filename.startswith('Synko/'), 'Unexpected source ZIP prefix')
            name = entry.filename[len('Synko/'):]
            check((ROOT / name).read_bytes() == z.read(entry), 'Changed source ' + name)
            if name.endswith('.sh'):
                check(entry.external_attr >> 16 & 0o111, name)
        print('Project', len(z.namelist()), 'entries OK')


def guide_text():
    intro = (ROOT / 'docs/Guia-0.5.0.txt').read_text('utf-8').strip()
    return intro + '\n\n' + (ROOT / 'desktop/USO.txt').read_text('utf-8')


def assemble():
    with tempfile.TemporaryDirectory(prefix='release-', dir=BUILD) as temp:
        pending = Path(temp)
        source_zip(pending / PROJECT)
        verify_project(pending / PROJECT)
        (pending / GUIDE).write_text(guide_text(), encoding='utf-8', newline='\n')
        def value(name):
            return (pending / name).read_bytes() if name in (PROJECT, GUIDE) else app_file(name)
        sums = ''.join(f'{digest(value(name)).hex()}  {name}\n' for name in FILES)
        (pending / MANIFEST).write_text(sums, encoding='ascii', newline='\n')
        for name in [PROJECT, GUIDE, MANIFEST]:
            os.replace(pending / name, OUT / name)


def verify_manifest():
    check(app_file(GUIDE) == guide_text().encode('utf-8'), 'Guide differs from the packaged instructions')
    lines = app_file(MANIFEST).decode('ascii').splitlines()
    check(lines == [f'{digest(app_file(n)).hex()}  {n}' for n in FILES], 'SHA256SUMS mismatch')
    print('SHA-256 OK for', len(FILES), 'files')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--assemble', action='store_true', help='Generate ZIP, guide and hashes in dist/universal')
    opt = parser.parse_args()
    verify_apps()
    if opt.assemble:
        assemble()
    else:
        verify_project(OUT / PROJECT)
    verify_manifest()
