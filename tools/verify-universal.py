"""Validate Synko 0.7.0 outputs offline. Does not sign, install, upload or change a device.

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
VERSION = '0.7.0'
OUT = ROOT / 'dist/universal' / VERSION
MODEL = 'ggml-base-q5_1.bin'
MODEL_SHA = '422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898'
PREFIX = f'Synko-{VERSION}-'
IPA = PREFIX + 'iPhone-sem-assinatura.ipa'
MAC = PREFIX + 'macOS-Universal.zip'
PROJECT = PREFIX + 'Projeto.zip'
GUIDE = PREFIX + 'Guia.txt'
MANIFEST = 'SHA256SUMS.txt'
PREVIEW = PREFIX + 'Previa.png'
BUNDLES = {PREFIX + 'Windows.zip': PREFIX + 'Windows-x64-Setup.exe',
           PREFIX + 'Android.zip': PREFIX + 'Android.apk'}
ARCHES = {'amd64': 62, 'arm64': 183}
FILES = sorted([MAC, IPA, PROJECT, GUIDE, PREFIX + 'Android.apk',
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


def voice_model(data):
    check(digest(data).hex()==MODEL_SHA, 'offline speech model')


def android_speech(z):
    asset=z.getinfo('assets/'+MODEL)
    check(asset.compress_type==zipfile.ZIP_STORED, 'speech model must be mapped')
    voice_model(z.read(asset))
    for abi,machine in [('arm64-v8a',183),('armeabi-v7a',40),('x86_64',62),('x86',3)]:
        item=z.getinfo('lib/'+abi+'/libsynko_speech.so')
        z.fp.seek(item.header_offset+26)
        name,extra=struct.unpack('<HH',z.fp.read(4))
        check((item.header_offset+30+name+extra)%16384==0 and item.compress_type==zipfile.ZIP_STORED, 'APK alignment '+abi)
        elf=z.read(item)
        check(elf[:4]==b'\x7fELF' and struct.unpack_from('<H',elf,18)[0]==machine,'ELF architecture '+abi)
        wide=elf[4]==2
        base=struct.unpack_from('<Q' if wide else '<I',elf,32 if wide else 28)[0]
        stride,count=struct.unpack_from('<HH',elf,54 if wide else 42)
        loads=0
        for index in range(count):
            header=base+stride*index
            if struct.unpack_from('<I',elf,header)[0]==1:
                alignment=struct.unpack_from('<Q' if wide else '<I',elf,header+(48 if wide else 28))[0]
                check(alignment>=16384,'ELF alignment '+abi)
                loads+=1
        check(loads and all(b'Java_br_com_synko_previa_Dictation_'+method in elf for method in [b'transcribe',b'cancelNative']), 'Android JNI '+abi)


def verify_slice(data, info, resources, label, expected_id=b'br.com.synko.Synko'):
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
    check(cd[identifier:].split(b'\0')[0] == expected_id, 'identifier')
    slots = (info, parts[2], resources) if resources else (None, parts[2])
    check((specials, width, algo, power, end) == (len(slots), 32, 2, 12, off), 'unexpected code directory')
    check(count == (end + 4095)//4096, 'page count')
    for k, raw in enumerate(slots, 1):
        p = at - k*width
        check((digest(raw) if raw is not None else bytes(width)) == cd[p:p+width], f'{label} special slot {k}')
    for i in range(count):
        p = at + i*width
        check(digest(data[i*4096:min((i+1)*4096, end)]) == cd[p:p+width], f'{label} page {i}')
    print('Mac', label, count, 'pages, ad hoc hashes OK')
    return digest(cd)[:20]


def mac_slices(fat):
    check(struct.unpack_from('>II', fat) == (0xcafebabe, 2), 'universal header')
    last = 48
    for i, (name, expected) in enumerate([('Intel', 0x01000007), ('Apple Silicon', 0x0100000c)]):
        cpu, sub, off, size, align = struct.unpack_from('>5I', fat, 8 + 20*i)
        h = fat[off:off+size]
        check(off >= last and align == 14 and off % 16384 == 0 and cpu == expected and len(h) == size, name)
        check(struct.unpack_from('<4I', h) == (0xfeedfacf, cpu, sub, 2), 'Mac executable')
        yield name, h
        last = off + size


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
        voice_model(z.read(base+'Resources/'+MODEL))
        check('texto' in meta['NSMicrophoneUsageDescription'], 'Mac microphone disclosure')
        resources = z.read(base + '_CodeSignature/CodeResources')
        contents = plistlib.loads(resources)['files2']
        helpers = {'MacOS/SynkoVoice', 'MacOS/SynkoVoiceAvx2'}
        names = {n[len(base):] for n in z.namelist() if n.startswith(base + 'Resources/')}
        check(names | helpers == set(contents), 'resource list')
        for name, entry in contents.items():
            data = z.read(base + name)
            if name not in helpers:
                check(digest(data) == entry['hash2'], name)
                continue
            check(z.getinfo(base + name).external_attr >> 16 & 0o111 == 0o111, name)
            if name.endswith('Avx2'):
                check(struct.unpack_from('<4I', data) == (0xfeedfacf, 0x01000007, 3, 2), name)
                slices = [('Intel', data)]
            else:
                slices = mac_slices(data)
            signed = []
            for arch, part in slices:
                check(b'--capture' in part and b'AudioQueueNewInput' in part, name + ' audio')
                signed.append(verify_slice(part, None, None, name+' '+arch, name.split('/')[-1].encode()))
            check(signed[0] == entry['cdhash'], name + ' nested signature')
            check({cd.hex() for cd in signed} == set(re.findall(r'H"([a-f0-9]{40})"', entry['requirement'])),
                  name + ' nested requirement')
        main = base + 'MacOS/Synko'
        check(z.getinfo(main).external_attr >> 16 & 0o111 == 0o111, main)
        for name, h in mac_slices(z.read(main)):
            check(page in h, 'Mac UI')
            check(all(x in h for x in (b'UNUserNotificationCenter',
                      b'requestAuthorizationWithOptions:completionHandler:',
                      b'addNotificationRequest:withCompletionHandler:',
                      b'userNotificationCenter:willPresentNotification:withCompletionHandler:',
                      b'userNotificationCenter:didReceiveNotificationResponse:withCompletionHandler:')),
                  'Mac local notifications ' + name)
            verify_slice(h, info, resources, name)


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
        check(files['usr/share/doc/synko/godbus-LICENSE.txt'][0] == portable['Synko/Licencas/godbus-LICENSE.txt'][0]
              == (ROOT / 'desktop/godbus-LICENSE.txt').read_bytes(), 'Linux D-Bus license')
        check(all(x in binary for x in (b'org.freedesktop.Notifications', b'.ActionInvoked',
                                       b'im.received', b'notification-open')), 'Linux local notifications ' + arch)
        check(binary[:6] == b'\x7fELF\x02\x01' and struct.unpack_from('<H', binary, 18)[0] == machine, arch)
        check(page in binary, 'Linux UI')
        voice_model(files['usr/share/synko/'+MODEL][0])
        check(files['usr/share/synko/'+MODEL]==portable['Synko/'+MODEL], 'Linux speech model')
        helpers=['SynkoVoice']+(['SynkoVoiceAvx2'] if arch=='amd64' else [])
        for helper in helpers:
            data,mode=files['usr/lib/synko/'+helper]
            check(portable['Synko/'+helper]==(data,0o755) and mode==0o755,helper)
            check(data[:6]==b'\x7fELF\x02\x01' and struct.unpack_from('<H',data,18)[0]==machine and b'--capture' in data,helper+' '+arch)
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
    check(all(k in exe for k in (b'ShowBalloonTip', b'add_BalloonTipClicked', b'ShowArrival',
                                  b'ArrivalOpened')), 'Windows tray notifications')
    for item in ('SynkoVoice.exe','SynkoVoiceAvx2.exe',MODEL):
        check(item.encode() in exe, 'Windows resource '+item)
    model=(ROOT/'build/speech'/MODEL).read_bytes()
    voice_model(model)
    check(model in exe, 'embedded Windows model')
    del model
    mark = b'zlb\x1a'
    check(setup.count(mark) == 1, 'Inno solid block')
    pos = setup.index(mark) + len(mark)
    param = setup[pos]
    check(param <= 28, 'Unexpected LZMA2 dictionary')
    size = (2 + (param & 1)) << (11 + (param >> 1))
    decoder = lzma.LZMADecompressor(format=lzma.FORMAT_RAW, filters=[{'id': lzma.FILTER_LZMA2, 'dict_size': size}])
    payload = decoder.decompress(setup[pos+1:], max_length=len(exe)+(2<<20))
    check(decoder.eof and payload.startswith(inno_compression_input(exe)), 'Windows setup executable mismatch')
    extra = payload[len(exe):]
    for file in ('LICENSE', 'assets/licenses/Lucide.txt', 'assets/licenses/Manrope.txt', 'assets/licenses/WebView2-Notice.txt',
                 'assets/licenses/WebView2.txt', 'assets/licenses/Ditado.txt', 'ios/Go-LICENSE.txt'):
        license = (ROOT / file).read_bytes()
        check(license in extra, file)
        extra = extra.replace(license, b'', 1)
    check(not extra, 'Windows installer payload')
    print('Windows portable + installer payload OK')


def verify_apps():
    page = (ROOT / 'desktop/Synko.html').read_bytes()
    check(b'const universal=true' in page and b"connect-src 'none'" in page and b'previewEvents' not in page, 'desktop UI')
    check(all(tag in page for tag in (b'copyMessage',b'openMessageLink',b'insertDictation',b'Manter em segundo plano')), 'chat features')
    check(all(tag in page for tag in (b'notification-test', b'notification-status', b'notification-open',
                                       b'Avisar ao receber', b'Mostrar pr')), 'notification controls')
    check(not any(tag in page for tag in (b'Abrindo microfone',b'Gravando',b'MediaRecorder')), 'old recorder UI')
    verify_mac(page)
    verify_linux(page)
    verify_windows(page)
    with zipfile.ZipFile(OUT / (PREFIX + 'Android.apk')) as z:
        checked_zip(z)
        check(z.read('assets/Synko.html') == page and z.read('classes.dex').startswith(b'dex\n'), 'Android')
        dex = z.read('classes.dex')
        check(all(k in dex for k in (b'synko_recebidos', b'android.permission.POST_NOTIFICATIONS',
                                     b'br.com.synko.previa.ABRIR_CONVERSA', b'notification-test',
                                     b'notification-open', b'notification-status')), 'Android local notifications')
        manifest = z.read('AndroidManifest.xml')
        check(any('android.permission.POST_NOTIFICATIONS'.encode(enc) in manifest
                  for enc in ('utf-8','utf-16le')), 'Android notification permission')
        android_speech(z)
    print('Android UI + DEX + JNI, model and 16 KiB alignment OK (use apksigner to verify certificate)')
    subprocess.run([sys.executable, str(ROOT / 'ios/tests/verify.py'), str(OUT / IPA), '--project'], check=True)


# Keep the distribution local and narrow. Only project files admitted by Git,
# plus specific pre-built resources for the two Apple targets, are eligible.
FOLDERS = {'src', 'ios', 'tools', 'tests', 'assets', 'installer', 'android', 'desktop', 'windows', 'docs', 'speech'}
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
            entry = zipfile.ZipInfo('Synko/' + name, (2026, 12, 20, 0, 0, 0))
            entry.compress_type = zipfile.ZIP_DEFLATED
            entry.create_system = 3
            entry.external_attr = (stat.S_IFREG | (0o755 if name.endswith('.sh') else 0o644)) << 16
            z.writestr(entry, data)


def verify_project(target):
    with zipfile.ZipFile(target) as z:
        checked_zip(z)
        required = EXTRA | TOP | {'desktop/native_darwin.go', 'desktop/native_linux.go', 'android/LinkService.java',
                                   'ios/Synko.xcodeproj/project.pbxproj', 'desktop/windows/LinkClient.cs', 'windows/Program.cs',
                                   'desktop/USO.txt', 'ios/README.md', 'docs/Guia-0.7.0.txt', 'docs/mac-linux.png',
                                   'docs/conversa-0.7.0.png', 'desktop/webview_linux_test.go', 'desktop/tests/messages.mjs',
                                   'desktop/dictation_test.go', 'desktop/tests/Tray.cs', 'desktop/tests/interface.js',
                                   'speech/voice.c', 'speech/dictate.c', 'speech/android.c', 'speech/mac-input.c',
                                   'tools/speech.py', 'tools/apk.py', 'android/Dictation.java', 'windows/Tray.cs',
                                   'desktop/notifications_linux.go', 'desktop/notifications_darwin.go', 'desktop/godbus-LICENSE.txt',
                                   'desktop/notifications_linux_test.go', 'desktop/notification_queue_test.go',
                                   'android/Arrival.java', 'android/LocalAlerts.java', 'ios/tests/AndroidArrival.java',
                                   'tests/android/LocalAlertsTest.java', 'tests/android/run.py', 'tests/android/dependencies.txt',
                                   'ios/Core/link/notifications.go', 'ios/Core/link/notifications_test.go',
                                   'src/dictation.js', 'src/messages.js', 'assets/licenses/Ditado.txt', 'desktop/dictation.go',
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
    intro = (ROOT / 'docs/Guia-0.7.0.txt').read_text('utf-8').strip()
    return intro + '\n\n' + (ROOT / 'desktop/USO.txt').read_text('utf-8')


def distribution_files():
    """Include optional GitHub downloads only if they match the release exactly."""
    files = FILES.copy()
    preview = (ROOT / 'docs/conversa-0.7.0.png').read_bytes()
    if (OUT / PREVIEW).exists():
        check(app_file(PREVIEW) == preview, 'Preview differs from the README')
        files.append(PREVIEW)
    for bundle, installer in BUNDLES.items():
        if not (OUT / bundle).exists():
            continue
        check(not (OUT / bundle).is_symlink(), bundle)
        with zipfile.ZipFile(OUT / bundle) as z:
            check(sorted(z.namelist()) == sorted([installer, GUIDE, PREVIEW]), bundle + ' contents')
            checked_zip(z)
            check(z.read(installer) == app_file(installer), bundle + ' installer')
            check(z.read(GUIDE) == guide_text().encode('utf-8'), bundle + ' guide')
            check(z.read(PREVIEW) == preview, bundle + ' preview')
        files.append(bundle)
    return sorted(files)


def assemble():
    with tempfile.TemporaryDirectory(prefix='release-', dir=BUILD) as temp:
        pending = Path(temp)
        source_zip(pending / PROJECT)
        verify_project(pending / PROJECT)
        (pending / GUIDE).write_text(guide_text(), encoding='utf-8', newline='\n')
        def value(name):
            return (pending / name).read_bytes() if name in (PROJECT, GUIDE) else app_file(name)
        sums = ''.join(f'{digest(value(name)).hex()}  {name}\n' for name in distribution_files())
        (pending / MANIFEST).write_text(sums, encoding='ascii', newline='\n')
        for name in [PROJECT, GUIDE, MANIFEST]:
            os.replace(pending / name, OUT / name)


def verify_manifest():
    check(app_file(GUIDE) == guide_text().encode('utf-8'), 'Guide differs from the packaged instructions')
    lines = app_file(MANIFEST).decode('ascii').splitlines()
    files = distribution_files()
    check(lines == [f'{digest(app_file(n)).hex()}  {n}' for n in files], 'SHA256SUMS mismatch')
    print('SHA-256 OK for', len(files), 'files')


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
