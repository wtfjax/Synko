"""Boot a disposable Linux kernel with a newc RAM disk and the shipped binary.
No drive or network is attached. Inputs live under build/universal/qa.
"""
import sys,subprocess,os,stat,struct,re
from pathlib import Path

def disk(output,entries):
    with output.open('wb') as w:
        def pad():
            w.write(bytes((-w.tell())%4))
        for ino,(name,mode,content,maj,minor) in enumerate(entries+[("TRAILER!!!",0,b"",0,0)],1):
            raw=name.encode()+b'\0'
            header=(ino,mode,0,0,2 if stat.S_ISDIR(mode) else 1,0,len(content),0,0,maj,minor,len(raw),0)
            w.write(b'070701'+''.join('%08x'%n for n in header).encode()+raw)
            pad();w.write(content);pad()
        w.write(bytes((-w.tell())%512))

def boot(arch):
    u=Path(__file__).resolve().parents[3]/'build/universal'
    qa=u/'qa'
    lib=qa/arch
    machine={'amd64':'x86_64','arm64':'aarch64'}[arch]
    exe=qa/'qemu'/('qemu-system-'+machine+('.exe' if os.name=='nt' else ''))
    out=qa/('ram-'+arch+'.cpio')
    entries=[(name,stat.S_IFDIR|0o755,b'',0,0) for name in ['dev','proc','sys','tmp','lib','lib64','etc']]
    entries.append(('dev/console',stat.S_IFCHR|0o600,b'',5,1))
    for name,path in [('init',qa/('init-'+arch)),('synko',u/('synko-linux-'+arch)),('link.test',qa/('test-'+arch))]:
        if name!='link.test' or path.exists():entries.append((name,stat.S_IFREG|0o755,path.read_bytes(),0,0))
    for f in lib.glob('*.so.*'):
        p='lib64/' if f.name.startswith('ld-linux-x86') else 'lib/'
        entries.append((p+f.name,stat.S_IFREG|0o755,f.read_bytes(),0,0))
    disk(out,entries)
    args=['-machine','pc,accel=tcg','-cpu','max'] if arch=='amd64' else ['-machine','virt,accel=tcg','-cpu','max']
    console='ttyS0' if arch=='amd64' else 'ttyAMA0'
    args += ['-L',str(qa/'qemu/share'),'-display','none','-nodefaults','-serial','stdio','-monitor','none','-no-reboot','-nic','none','-m','384','-smp','1','-kernel',str(qa/('linux-'+arch)),'-initrd',str(out),'-append','console='+console+' quiet reboot=t panic=2 rdinit=/init']
    if os.name=='nt':
        import ctypes
        ctypes.windll.kernel32.SetErrorMode(1)
    try:
        job=subprocess.run([str(exe),*args],cwd=exe.parent,stdin=subprocess.DEVNULL,capture_output=True,timeout=630)
        log=job.stdout+job.stderr
    except subprocess.TimeoutExpired as ex:log=(ex.stdout or b'')+(ex.stderr or b'')+b'\nTIMEOUT\n'
    (qa/('guest-'+arch+'.log')).write_bytes(log)
    print(arch,log.decode('utf-8','replace')[-2500:],flush=True)
    if b'SYNKO_GUEST_PASS' not in log:raise RuntimeError('guest test failed')

if __name__=='__main__':boot(sys.argv[1])
