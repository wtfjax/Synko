"""Package the native macOS bundle and the two Linux architectures.
Run from the checkout. Requires Pillow and rcodesign (ad hoc signature only).
Does not upload anything or ask for a signing key.
"""
import argparse
import contextlib
import gzip
import hashlib
import io
import os
import plistlib
import shutil
import stat
import struct
import subprocess
import tarfile
import tempfile
import zipfile
from pathlib import Path

from PIL import Image

ROOT = Path(__file__).resolve().parents[1]
VERSION = '0.7.0'
OUT = ROOT / 'dist/universal' / VERSION
BUILD = ROOT / 'build/universal'
SPEECH = ROOT / 'build/speech'
MODEL = SPEECH / 'ggml-base-q5_1.bin'
ART = ROOT / 'ios/App/Assets.xcassets/AppIcon.appiconset/Synko.png'
APP = 'br.com.synko.Synko'
NAME = 'Synko-' + VERSION
LICENSES = [ROOT / 'LICENSE', ROOT / 'assets/licenses/Lucide.txt', ROOT / 'assets/licenses/Manrope.txt', ROOT / 'assets/licenses/Ditado.txt',
            ROOT / 'ios/Go-LICENSE.txt', ROOT / 'desktop/purego-LICENSE.txt']


@contextlib.contextmanager
def staging(target):
    """A cancelled build must not replace a complete installer with a partial one."""
    with tempfile.TemporaryDirectory(prefix='package-', dir=BUILD) as tmp:
        part = Path(tmp) / target.name
        yield part
        if not part.is_file() or not part.stat().st_size:
            raise ValueError('Empty package: ' + target.name)
        os.replace(part, target)


def current_binary(name):
    data = (BUILD / name).read_bytes()
    page = (BUILD / 'Synko.html').read_bytes()
    if not page or page not in data or page != (ROOT / 'desktop/Synko.html').read_bytes():
        raise ValueError('Rebuild the application with the current UI before packaging: ' + name)
    return data


def zip_add(z, name, data, executable=False):
    item = zipfile.ZipInfo(name, (2026, 12, 18, 0, 5, 0))
    item.create_system = 3
    item.external_attr = (stat.S_IFREG | (0o755 if executable else 0o644)) << 16
    z.writestr(item, data, compress_type=zipfile.ZIP_DEFLATED, compresslevel=8)


def icon(size):
    with Image.open(ART) as image:
        png = io.BytesIO()
        image.convert('RGBA').resize((size, size), Image.Resampling.LANCZOS).save(png, format='PNG')
        return png.getvalue()


def icns():
    chunks = []
    for k, length in [('icp4', 16), ('icp5', 32), ('icp6', 64), ('ic07', 128),
                      ('ic08', 256), ('ic09', 512), ('ic10', 1024)]:
        data = icon(length)
        chunks.append(k.encode() + struct.pack('>I', len(data)+8) + data)
    data = b''.join(chunks)
    return b'icns' + struct.pack('>I', len(data)+8) + data


def combined(voice=False):
    header = bytearray(struct.pack('>II', 0xcafebabe, 2) + bytes(40))
    for i, (arch, target) in enumerate([('amd64', 0x01000007), ('arm64', 0x0100000c)]):
        binary = (SPEECH / ('darwin-' + arch) / 'SynkoVoice').read_bytes() if voice else current_binary('synko-darwin-' + arch)
        magic, cpu, subtype, kind = struct.unpack_from('<IIII', binary)
        assert (magic, cpu, kind) == (0xfeedfacf, target, 2)
        header.extend(bytes((-len(header)) % 16384))
        struct.pack_into('>IIIII', header, 8 + 20*i, cpu, subtype, len(header), len(binary), 14)
        header.extend(binary)
    return bytes(header)


def mac(signer):
    with tempfile.TemporaryDirectory(prefix='app-', dir=BUILD) as tmp:
        app = Path(tmp) / 'Synko.app'
        contents = app / 'Contents'
        files = contents / 'Resources'
        binary = contents / 'MacOS/Synko'
        binary.parent.mkdir(parents=True)
        files.mkdir(parents=True)
        binary.write_bytes(combined())
        binary.chmod(0o755)
        voice = binary.with_name('SynkoVoice')
        voice.write_bytes(combined(voice=True))
        fast = binary.with_name('SynkoVoiceAvx2')
        shutil.copyfile(SPEECH / 'darwin-avx2/SynkoVoice', fast)
        voice.chmod(0o755)
        fast.chmod(0o755)
        shutil.copyfile(MODEL, files / MODEL.name)
        plist = dict(CFBundleDevelopmentRegion='pt-BR', CFBundleDisplayName='Synko',
                     CFBundleExecutable='Synko', CFBundleIdentifier=APP, CFBundleIconFile='Synko.icns',
                     CFBundleInfoDictionaryVersion='6.0', CFBundleName='Synko', CFBundlePackageType='APPL',
                     CFBundleShortVersionString=VERSION, CFBundleVersion='7', LSMinimumSystemVersion='13.0',
                     LSApplicationCategoryType='public.app-category.utilities', NSHighResolutionCapable=True,
                     NSPrincipalClass='NSApplication', NSSupportsAutomaticGraphicsSwitching=True,
                     NSLocalNetworkUsageDescription='O Synko usa a rede local para encontrar outros aparelhos e trocar arquivos e mensagens.',
                     NSDownloadsFolderUsageDescription='Os arquivos que você recebe pelo Synko ficam em Downloads/Synko.',
                     NSMicrophoneUsageDescription='O Synko converte sua fala em texto neste Mac. Você revisa a mensagem antes de enviá-la.',
                     NSCameraUsageDescription='O Synko usa a câmera quando você tira uma foto para enviar.')
        (contents / 'Info.plist').write_bytes(plistlib.dumps(plist))
        (files / 'Synko.icns').write_bytes(icns())
        for license in LICENSES:
            shutil.copyfile(license, files / license.name)
        # No remote timestamp service or Developer ID. Sign both slices and resources together.
        subprocess.run([str(signer), 'sign', '--timestamp-url', 'none', str(app)], check=True)
        assert (contents / '_CodeSignature/CodeResources').is_file()
        target = OUT / (NAME + '-macOS-Universal.zip')
        with staging(target) as part:
            with zipfile.ZipFile(part, 'w') as z:
                for f in sorted(app.rglob('*')):
                    if f.is_file():
                        zip_add(z, f.relative_to(tmp).as_posix(), f.read_bytes(), f in (binary, voice, fast))
                zip_add(z, 'Como usar.txt', (ROOT / 'desktop/USO.txt').read_bytes())
            with zipfile.ZipFile(part) as z:
                assert z.testzip() is None
                assert z.getinfo('Synko.app/Contents/MacOS/Synko').external_attr >> 16 & 0o111 == 0o111
        print(target.name, target.stat().st_size)


def tar(files):
    buf = io.BytesIO()
    dirs = set()
    with gzip.GzipFile(fileobj=buf, mode='wb', mtime=0, compresslevel=7) as compressed:
        with tarfile.open(fileobj=compressed, mode='w|', format=tarfile.GNU_FORMAT) as archive:
            for path, (data, mode) in sorted(files.items()):
                parts = path.split('/')
                for level in range(1, len(parts)):
                    sub = '/'.join(parts[:level])
                    if sub not in dirs:
                        info = tarfile.TarInfo('./' + sub)
                        info.type, info.mode = tarfile.DIRTYPE, 0o755
                        info.uname = info.gname = 'root'
                        archive.addfile(info)
                        dirs.add(sub)
                info = tarfile.TarInfo('./' + path)
                info.uname = info.gname = 'root'
                info.size, info.mode = len(data), mode
                archive.addfile(info, io.BytesIO(data))
    return buf.getvalue()


def ar(name, data):
    line = f'{name + "/":<16}{0:<12}{0:<6}{0:<6}{"100644":<8}{len(data):<10}'+chr(96)+'\n'
    assert len(line) == 60
    return line.encode('ascii') + data + (b'\n' if len(data) % 2 else b'')


def linux(arch):
    prefix = NAME + '-Linux-' + arch
    binary = current_binary('synko-linux-' + arch)
    assert binary[:6] == b'\x7fELF\x02\x01'
    assert struct.unpack_from('<H', binary, 18)[0] == {'amd64': 62, 'arm64': 183}[arch]
    item = (binary, 0o755)
    guide = ((ROOT / 'desktop/USO.txt').read_bytes(), 0o644)
    licenses = {f.name: (f.read_bytes(), 0o644) for f in LICENSES + [ROOT / 'desktop/godbus-LICENSE.txt']}
    portable = {'Synko/synko': item, 'Synko/Como-usar.txt': guide, 'Synko/Synko.png': (icon(256), 0o644)}
    helpers = {'SynkoVoice': ((SPEECH / ('linux-' + arch) / 'SynkoVoice').read_bytes(), 0o755)}
    if arch == 'amd64':
        helpers['SynkoVoiceAvx2'] = ((SPEECH / 'linux-avx2/SynkoVoice').read_bytes(), 0o755)
    model = (MODEL.read_bytes(), 0o644)
    portable['Synko/' + MODEL.name] = model
    portable.update({'Synko/' + name: payload for name, payload in helpers.items()})
    portable.update({'Synko/Licencas/' + k: v for k, v in licenses.items()})
    with staging(OUT / (prefix + '.tar.gz')) as part:
        part.write_bytes(tar(portable))
        with tarfile.open(part, 'r:gz') as check:
            assert check.extractfile('./Synko/synko').read() == binary
    launcher = f"""[Desktop Entry]
Version=1.0
Type=Application
Name=Synko
GenericName=Local file transfer
GenericName[pt_BR]=Transferência local de arquivos
Comment=Exchange files and messages over a local network
Comment[pt_BR]=Troque arquivos e mensagens na rede local
Exec=/usr/bin/synko
TryExec=/usr/bin/synko
Icon={APP}
Terminal=false
Categories=Network;FileTransfer;Utility;
Keywords=LAN;WiFi;Files;Chat;
Keywords[pt_BR]=Arquivos;Rede;Mensagens;WiFi;
"""
    files = {'usr/bin/synko': item, f'usr/share/applications/{APP}.desktop': (launcher.encode(), 0o644),
             'usr/share/doc/synko/Como-usar.txt': guide}
    files['usr/share/synko/' + MODEL.name] = model
    files.update({'usr/lib/synko/' + name: payload for name, payload in helpers.items()})
    for n in [48, 128, 256, 512]:
        files[f'usr/share/icons/hicolor/{n}x{n}/apps/{APP}.png'] = (icon(n), 0o644)
    files.update({'usr/share/doc/synko/' + k: v for k, v in licenses.items()})
    size = sum((len(data)+1023)//1024 for data, _ in files.values())+32
    control = f"""Package: synko
Version: {VERSION}
Section: net
Priority: optional
Architecture: {arch}
Maintainer: Synko <noreply@users.noreply.github.com>
Installed-Size: {size}
Depends: libc6 (>= 2.34), libgtk-3-0t64 | libgtk-3-0, libwebkit2gtk-4.1-0 (>= 2.40), xdg-utils
Recommends: libpulse0 | libasound2t64 | libasound2
Description: Synko local file transfer and chat
 Exchange files, folders and messages over a local network between Android,
 iPhone, Linux, macOS and Windows devices. No internet account is required.
"""
    sums = ''.join(hashlib.md5(data, usedforsecurity=False).hexdigest()+'  '+path+'\n'
                   for path, (data, mode) in sorted(files.items()))
    meta = tar({'control': (control.encode(), 0o644), 'md5sums': (sums.encode(), 0o644)})
    target = OUT / (prefix + '.deb')
    with staging(target) as part:
        part.write_bytes(b'!<arch>\n' + ar('debian-binary', b'2.0\n') + ar('control.tar.gz', meta) + ar('data.tar.gz', tar(files)))
    print(target.name, target.stat().st_size)


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--signer', default='rcodesign')
    parser.add_argument('--only', choices=['linux','mac'])
    args = parser.parse_args()
    OUT.mkdir(exist_ok=True, parents=True)
    if hashlib.sha256(MODEL.read_bytes()).hexdigest() != '422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898':
        raise ValueError('Unexpected speech model')
    if args.only != 'linux':
        mac(args.signer)
    if args.only != 'mac':
        for arch in ['amd64', 'arm64']:
            linux(arch)
