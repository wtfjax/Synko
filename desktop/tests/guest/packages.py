"""Check the final Debian and portable packages in a diskless Linux guest.

Uses the Debian kernel, static BusyBox, loader, libc and QEMU from the
local QA directory used by boot.py. No host directory or NIC is attached.
"""
import hashlib
import os
import stat
import subprocess
import sys
from pathlib import Path

from boot import disk

ROOT = Path(__file__).resolve().parents[3]
QA = ROOT / 'build/universal/qa'
DIST = ROOT / 'dist/universal/0.7.0'
SCRIPT = """#!/bin/sh
export PATH=/bin:/usr/bin
/bin/busybox --install -s /bin
mount -t proc proc /proc
mount -t sysfs sysfs /sys
mount -t devtmpfs devtmpfs /dev
mount -t tmpfs tmpfs /tmp -o size=140m
ip link set lo up
export HOME=/tmp LD_LIBRARY_PATH=/lib GOMAXPROCS=1 GOMEMLIMIT=132MiB
(
  set -ex
  mkdir -p /tmp/control
  dpkg-deb -e /synko.deb /tmp/control
  grep -qx 'Version: 0.7.0' /tmp/control/control
  grep -qx 'Architecture: @ARCH@' /tmp/control/control
  dpkg-deb -x /synko.deb /
  cd /
  md5sum -c /tmp/control/md5sums
  test -x /usr/bin/synko
  test -f /usr/share/applications/br.com.synko.Synko.desktop
  test -f /usr/share/icons/hicolor/256x256/apps/br.com.synko.Synko.png
  cd /tmp
  tar xzf /synko.tar.gz
  test -x Synko/synko
  test -s Synko/Como-usar.txt
  test -x /usr/lib/synko/SynkoVoice
  test -x Synko/SynkoVoice
  cmp Synko/SynkoVoice /usr/lib/synko/SynkoVoice
  cmp Synko/ggml-base-q5_1.bin /usr/share/synko/ggml-base-q5_1.bin
  for tool in /usr/lib/synko/SynkoVoice Synko/SynkoVoice; do
    status=0
    "$tool" --pcm </dev/null >/tmp/empty || status=$?
    test "$status" = 1
    grep -qx 'failed:empty' /tmp/empty
  done
  echo '@DIGEST@  /usr/bin/synko' | sha256sum -c -
  echo '@DIGEST@  Synko/synko' | sha256sum -c -
  /usr/bin/synko --version
  /usr/bin/synko --autoteste
  ./Synko/synko --version
)
if [ "$?" -eq 0 ]; then echo SYNKO_PACKAGE_PASS; else echo SYNKO_PACKAGE_FAIL; fi
poweroff -f
reboot -f
"""


def check(arch):
    machine, cpu, tty = {'amd64': ('pc', 'x86_64', 'ttyS0'),
                          'arm64': ('virt', 'aarch64', 'ttyAMA0')}[arch]
    name = 'Synko-0.7.0-Linux-' + arch
    lib = QA / arch
    digest = hashlib.sha256((QA.parent / ('synko-linux-' + arch)).read_bytes()).hexdigest()
    script = SCRIPT.replace('@ARCH@', arch).replace('@DIGEST@', digest)
    items = [(x, stat.S_IFDIR | 0o755, b'', 0, 0) for x in
             ['bin', 'lib', 'lib64', 'dev', 'usr', 'etc', 'sys', 'proc', 'tmp']]
    items.extend([('dev/console', stat.S_IFCHR | 0o600, b'', 5, 1),
                  ('bin/busybox', stat.S_IFREG | 0o755, (lib / 'busybox').read_bytes(), 0, 0),
                  ('bin/sh', stat.S_IFLNK | 0o777, b'busybox', 0, 0),
                  ('init', stat.S_IFREG | 0o755, script.encode(), 0, 0)])
    for ext in ['.deb', '.tar.gz']:
        items.append(('synko' + ext, stat.S_IFREG | 0o644, (DIST / (name + ext)).read_bytes(), 0, 0))
    for f in lib.glob('*.so.*'):
        path = ('lib64/' if f.name.startswith('ld-linux-x86') else 'lib/') + f.name
        items.append((path, stat.S_IFREG | 0o755, f.read_bytes(), 0, 0))
    image = QA / ('package-' + arch + '.cpio')
    disk(image, items)
    exe = QA / 'qemu' / ('qemu-system-' + cpu + ('.exe' if os.name == 'nt' else ''))
    cmd = [str(exe), '-L', str(QA / 'qemu/share'), '-machine', machine + ',accel=tcg',
           '-cpu', 'max', '-display', 'none', '-nodefaults', '-serial', 'stdio',
           '-monitor', 'none', '-no-reboot', '-nic', 'none', '-m', '640', '-smp', '1',
           '-kernel', str(QA / ('linux-' + arch)), '-initrd', str(image),
           '-append', 'console=' + tty + ' quiet reboot=t panic=2 rdinit=/init']
    task = subprocess.run(cmd, cwd=exe.parent, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE,
                          stderr=subprocess.STDOUT, timeout=650, creationflags=getattr(subprocess, 'CREATE_NO_WINDOW', 0))
    log = task.stdout
    (QA / ('package-' + arch + '.log')).write_bytes(log)
    print(arch, log.decode(errors='replace')[-1900:], flush=True)
    if task.returncode or b'\nSYNKO_PACKAGE_PASS' not in log or b' OK: TLS' not in log:
        raise RuntimeError('Linux package check failed for ' + arch)


if __name__ == '__main__':
    for architecture in sys.argv[1:] or ['amd64', 'arm64']:
        check(architecture)
