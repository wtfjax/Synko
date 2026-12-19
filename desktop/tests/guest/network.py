"""Exercise two isolated machines over a private virtual Ethernet cable.

No tap adapter, host address or Internet networking is enabled in the
guests. Both QEMU endpoints use UDP bound to 127.0.0.1 and random ports.
The controller compares the displayed pairing codes before continuing.
"""
from pathlib import Path
import os
import queue
import re
import socket
import stat
import subprocess
import threading
import time

from boot import disk

QA = Path(__file__).resolve().parents[3] / 'build/universal/qa'
SCRIPT = """#!/bin/sh
export PATH=/bin
/bin/busybox --install -s /bin
mount -t proc proc /proc
mount -t sysfs sysfs /sys
mount -t devtmpfs devtmpfs /dev
mount -t tmpfs tmpfs /tmp -o size=150m
ip link set lo up
insmod /e1000.ko
ip link set dev eth0 up
ip addr add 10.86.7.XX/24 broadcast 10.86.7.255 dev eth0
export GOMEMLIMIT=132MiB GOMAXPROCS=1 HOME=/tmp LD_LIBRARY_PATH=/lib
export SYNKO_ISOLATED_LAN=guest
sleep 2
ip addr show dev eth0
/lan.test -test.v -test.timeout=6m -test.run '^TestVirtualLAN$'
echo TEST_EXIT=$?
poweroff -f
reboot -f
"""


def launch(num, ports, *, local_port=None):
    arch, platform, console = [('amd64', 'x86_64', 'ttyS0'), ('arm64', 'aarch64', 'ttyAMA0')][num]
    lib = QA / arch
    output = QA / ('lan-' + arch + '.cpio')
    entries = [(p, stat.S_IFDIR|0o755, b'', 0, 0) for p in ['bin','etc','proc','sys','tmp','dev','lib','lib64']]
    entries += [('dev/console', stat.S_IFCHR|0o600, b'', 5, 1),
                ('bin/busybox', stat.S_IFREG|0o755, (lib/'busybox').read_bytes(), 0, 0),
                ('bin/sh', stat.S_IFLNK|0o777, b'busybox', 0, 0),
                ('init', stat.S_IFREG|0o755, SCRIPT.replace('XX',str(11+num)).encode(), 0, 0)]
    for f in ('e1000.ko','lan.test'):
        entries.append((f,stat.S_IFREG|0o755,(lib/f).read_bytes(),0,0))
    for f in lib.glob('*.so.*'):
        folder = 'lib64/' if f.name.startswith('ld-linux-x86') else 'lib/'
        entries.append((folder+f.name,stat.S_IFREG|0o755,f.read_bytes(),0,0))
    disk(output, entries)
    exe = QA / 'qemu' / ('qemu-system-'+platform+('.exe' if os.name=='nt' else ''))
    device = f'e1000,netdev=wire,mac=52:54:00:12:86:0{1+num},romfile='
    if local_port is None:
        net = f'socket,id=wire,udp=127.0.0.1:{ports[1-num]},localaddr=127.0.0.1:{ports[num]}'
    else:
        if num != 1 or not 1024 <= local_port <= 65535:
            raise ValueError('Expected the ARM guest and an ephemeral loopback port')
        net = ('user,id=wire,net=10.86.7.0/24,ipv6=off,restrict=on,'
               f'hostfwd=tcp:127.0.0.1:{local_port}-10.86.7.12:47682')
    machine = ['pc,accel=tcg', 'virt,accel=tcg'][num]
    args = ['-L',str(QA/'qemu/share'),'-cpu','max','-machine',machine,'-m','320','-smp','1',
            '-nodefaults','-display','none','-serial','stdio','-monitor','none','-no-reboot',
            '-netdev',net,'-device',device,'-kernel',str(QA/('linux-'+arch)),'-initrd',str(output),
            '-append',f'console={console} quiet panic=2 rdinit=/init']
    return subprocess.Popen([str(exe),*args],cwd=exe.parent,stdin=subprocess.PIPE,stdout=subprocess.PIPE,
                            stderr=subprocess.STDOUT,creationflags=getattr(subprocess,'CREATE_NO_WINDOW',0))


def monitor(n,proc,events):
    for line in proc.stdout:
        text=line.decode('utf-8','replace').strip()
        if text: events.put((n,text))
    events.put((n,'STOP'))


def run(host=None):
    if host is None:
        sockets = [socket.socket(socket.AF_INET,socket.SOCK_DGRAM) for _ in range(2)]
        for s in sockets:s.bind(('127.0.0.1',0))
        ports = [s.getsockname()[1] for s in sockets]
        for s in sockets:s.close()
    else:
        with socket.socket(socket.AF_INET,socket.SOCK_STREAM) as probe:
            probe.bind(('127.0.0.1',0))
            port=probe.getsockname()[1]
    events=queue.Queue()
    procs=[]
    try:
        for n in range(2):
            if host is None:
                p=launch(n,ports)
            elif n:
                p=launch(n,None,local_port=port)
            else:
                p=subprocess.Popen([str(host),'-test.v','-test.run=^TestWindowsLinuxGuest$','-test.timeout=5m'],
                        stdin=subprocess.PIPE,stdout=subprocess.PIPE,stderr=subprocess.STDOUT,
                        env=dict(os.environ,SYNKO_TEST_GUEST_PORT=str(port)),creationflags=getattr(subprocess,'CREATE_NO_WINDOW',0))
            procs.append(p)
            threading.Thread(target=monitor,args=(n,p,events),daemon=True).start()
        stages=[('LAN_LISTENING','start'),('LAN_CODE','confirm'),('LAN_DATA_OK','reconnect'),
                ('LAN_AGAIN_OK','exit'),('TEST_EXIT=0',None)]
        for marker,reply in stages:
            seen={}
            end=time.monotonic()+155
            while len(seen)<2:
                n,line=events.get(timeout=max(1,end-time.monotonic()))
                if line.startswith('LAN_CODE '):
                    code=line.split()[1]
                    if not re.fullmatch(r'\d{8}',code):raise ValueError('invalid code format')
                    seen[n]=code
                    print(n,'LAN_CODE [private]',flush=True)
                    continue
                print(n,line[:240],flush=True)
                if line==marker or (host and not n and marker=='TEST_EXIT=0' and line=='PASS'):seen[n]=True
                if '--- FAIL:' in line or 'Kernel panic' in line or line=='STOP' and n not in seen:
                    raise RuntimeError('virtual machine failed at '+marker)
            if marker=='LAN_CODE' and seen[0]!=seen[1]:
                raise ValueError('Pairing codes differ')
            if reply:
                for p in procs:
                    time.sleep(0.15)
                    for character in (reply[0]+'\n').encode():
                        p.stdin.write(bytes([character]))
                        p.stdin.flush()
                        time.sleep(0.065)
        for p in procs:
            if p.wait(timeout=25):raise RuntimeError('test process failed')
        print('SYNKO_WINDOWS_LINUX_PASS' if host else 'SYNKO_LAN_PASS')
    finally:
        for p in procs:
            if p.poll() is None:
                p.terminate()
                p.wait(timeout=10)


if __name__=='__main__':
    import argparse
    args=argparse.ArgumentParser(description=__doc__)
    args.add_argument('--windows', action='store_true', help='Run a native Windows peer against Linux ARM64')
    opt=args.parse_args()
    if opt.windows and os.name!='nt':args.error('needs a Windows host')
    run(QA/'link-windows.test.exe' if opt.windows else None)
