"""Build the local, CPU-only dictation engines. Python 3.10+, Zig 0.14.1,
Android NDK r29 (mobile only). Does not download anything at app runtime.
Run from any directory. Caches third-party inputs in build/speech.
"""
import argparse
import hashlib
import os
from pathlib import Path
import shutil
import subprocess
import sys
import urllib.request
import zipfile

ROOT = Path(__file__).resolve().parents[1]
CACHE = ROOT / 'build/speech'
SOURCE = CACHE / 'whisper.cpp-1.9.6'
CODE = ROOT / 'speech'
MODEL = CACHE / 'ggml-base-q5_1.bin'
APPLE = CACHE / 'build-apple/whisper.xcframework'
MODEL_HASH = '422f1ae452ade6f30a004d7e5c6a43195e4433bc370bf23fac9cc591f01a8898'
# Published release, 96ec4d9823e9d0211944172da35f9f29134af990.
ARTIFACTS = {
    MODEL.name: ('https://huggingface.co/ggerganov/whisper.cpp/resolve/5359861c739e955e79d9a303bcbc70fb988958b1/ggml-base-q5_1.bin?download=true', MODEL_HASH),
    'whisper.cpp-v1.9.6.zip': ('https://codeload.github.com/ggml-org/whisper.cpp/zip/refs/tags/v1.9.6',
                              'b30a7eb598a85356d85ef31e1116b2dd22edeeb45393262cc2ee40ba64745011'),
    'whisper-b5907-xcframework.zip': ('https://github.com/ggml-org/whisper.cpp/releases/download/b5907/whisper-b5907-xcframework.zip',
                                     '2482ad38f3c8f25a0521d284c9ad3e5838aaa812f57c936f32624b9b7b1bc36c'),
    'miniaudio.h': ('https://raw.githubusercontent.com/mackron/miniaudio/f40cf03f80cdb7e741d43e53b7e706e8c1394bcf/miniaudio.h',
                    '7e4f3f13c8fe66df2080ac3dd12a89193e3c2463cb7f067c798abd7331cd8ee6'),
}
BASE = 'ggml.c ggml.cpp ggml-alloc.c ggml-backend.cpp ggml-backend-meta.cpp ggml-opt.cpp ggml-threading.cpp ggml-quants.c gguf.cpp ggml-backend-dl.cpp ggml-backend-reg.cpp'.split()
CPU = 'ggml-cpu.c ggml-cpu.cpp repack.cpp hbm.cpp quants.c traits.cpp amx/amx.cpp amx/mmq.cpp tiled/tiled.cpp tiled/tiled-kernel.cpp binary-ops.cpp unary-ops.cpp vec.cpp ops.cpp'.split()
TARGETS = {
    'windows-amd64': 'x86_64-windows-gnu',
    'windows-avx2': 'x86_64-windows-gnu',
    'linux-amd64': 'x86_64-linux-gnu.2.31',
    'linux-avx2': 'x86_64-linux-gnu.2.31',
    'linux-arm64': 'aarch64-linux-gnu.2.31',
    'darwin-amd64': 'x86_64-macos.13.0',
    'darwin-avx2': 'x86_64-macos.13.0',
    'darwin-arm64': 'aarch64-macos.13.0',
    'android-arm64-v8a': 'aarch64-linux-android29',
    'android-armeabi-v7a': 'armv7a-linux-androideabi29',
    'android-x86_64': 'x86_64-linux-android29',
    'android-x86': 'i686-linux-android29',
}
def digest(path):
    h = hashlib.sha256()
    with open(path,'rb') as stream:
        for block in iter(lambda:stream.read(1024*1024), b''):
            h.update(block)
    return h.hexdigest()

def dependency(name):
    url, expected = ARTIFACTS[name]
    target = CACHE / name
    if not target.exists():
        print('Baixando', name, flush=True)
        part = target.with_suffix('.part')
        with urllib.request.urlopen(url,timeout=180) as response, open(part,'wb') as out:
            shutil.copyfileobj(response,out)
        if digest(part) != expected:
            raise SystemExit('Download incorreto: '+name)
        part.replace(target)
    if digest(target) != expected:
        raise SystemExit('Hash incorreto: '+str(target))
    return target

def prepare(targets):
    CACHE.mkdir(parents=True,exist_ok=True)
    dependency(MODEL.name)
    if 'ios' in targets:
        package = dependency('whisper-b5907-xcframework.zip')
        with zipfile.ZipFile(package) as z:
            for name in z.namelist():
                if name == 'build-apple/whisper.xcframework/Info.plist' or (
                    '/ios-' in name and '/whisper.framework/' in name):
                    z.extract(name,CACHE)
    if any(t in TARGETS for t in targets):
        archive = dependency('whisper.cpp-v1.9.6.zip')
        with zipfile.ZipFile(archive) as z:
            for item in z.namelist():
                if item.startswith(tuple(SOURCE.name+'/'+s+'/' for s in ('include','src','ggml/include','ggml/src'))):
                    dest = CACHE / item
                    if not item.endswith('/') and (not dest.exists() or dest.read_bytes()!=z.read(item)):
                        z.extract(item,CACHE)
        template = (SOURCE/'ggml/src/ggml-version.h.in').read_text()
        (CACHE/'ggml-version.h').write_text(template.replace('@GGML_VERSION@','1.0.0').replace('@GGML_BUILD_COMMIT@','96ec4d98'))
        if any(t.startswith(('windows','linux')) for t in targets):
            dependency('miniaudio.h')

def compile_engine(platform,objects_only=False):
    target=TARGETS[platform]
    arch='arm' if target.startswith(('arm','aarch')) else 'x86'
    mobile=platform.startswith('android')
    windows=platform.startswith('windows')
    apple=platform.startswith('darwin')
    out=CACHE/platform
    out.mkdir(exist_ok=True)
    output=out/('libsynko_speech.so' if mobile else 'SynkoVoice.exe' if windows else 'SynkoVoice')
    if mobile:
        host={'win32':'windows','darwin':'darwin','linux':'linux'}[sys.platform]
        folder=Path(os.environ['ANDROID_NDK_HOME'])/'toolchains/llvm/prebuilt'/(host+'-x86_64')/'bin'
        def compiler(cpp):
            return [str(folder/(('clang++' if cpp else 'clang')+('.exe' if host=='windows' else ''))), '--target='+target]
    else:
        zig=shutil.which('zig') or str(Path(os.environ.get('ZIG_HOME',''))/'zig')
        def compiler(cpp):
            return [zig,'c++' if cpp else 'cc','-target',target]
    files=['ggml/src/'+n for n in BASE]
    files += ['ggml/src/ggml-cpu/'+n for n in CPU+['arch/'+arch+'/quants.c','arch/'+arch+'/repack.cpp']]
    files += ['src/whisper.cpp']
    if not objects_only:
        files += [os.path.relpath(CODE/f,SOURCE) for f in (['dictate.c','android.c'] if mobile else ['dictate.c','voice.c','mac-input.c' if apple else 'input.c'])]
        # Upstream references the no-op CPU implementation on every target.
        files.append('src/aneforge/whisper-aneforge.cpp')
    flags=['-O2','-g0','-DNDEBUG','-DGGML_USE_CPU','-DGGML_USE_CPU_REPACK',
           '-DWHISPER_VERSION="1.9.6"',
           '-Iinclude','-Iggml/include','-Iggml/src','-Iggml/src/ggml-cpu','-I..',
           '-fvisibility=hidden','-ffunction-sections','-fdata-sections',
           '-ffile-prefix-map='+str(ROOT)+'=.','-Wno-deprecated-declarations']
    if mobile:
        flags += ['-fPIC']
        if target.startswith('armv7'): flags += ['-mfpu=neon']
    if platform.endswith('-avx2'):
        flags+=['-mavx2','-mfma','-mf16c']
    if not (apple or windows):
        flags += ['-D_GNU_SOURCE']
    objects=[]
    for i,f in enumerate(files):
        obj=out/(str(i)+'-'+Path(f).name+'.o')
        cmd=compiler(f.endswith('.cpp'))+flags+(['-std=c++17'] if f.endswith('.cpp') else ['-std=gnu11'])
        if windows and f=='src/whisper.cpp': cmd+=['-D_USE_MATH_DEFINES']
        if apple and f.endswith('mac-input.c'): cmd+=['-DSYNKO_MAC_HELPER']
        cmd+=['-c',f,'-o',str(obj)]
        keyfile=obj.with_suffix('.sha256')
        h=hashlib.sha256(repr(cmd).encode())
        h.update((SOURCE/f).read_bytes())
        if i>=len(BASE)+len(CPU)+3:
            for head in CODE.glob('*.h'): h.update(head.read_bytes())
            if f.endswith('/input.c') or f.endswith('\\input.c'):h.update(ARTIFACTS['miniaudio.h'][1].encode())
        if not (obj.exists() and keyfile.exists() and keyfile.read_text()==h.hexdigest()):
            print(platform,Path(f).name,flush=True)
            subprocess.run(cmd,cwd=SOURCE,check=True)
            keyfile.write_text(h.hexdigest())
        objects.append(str(obj))
    if objects_only:return
    cmd=compiler(True)+objects+['-o',str(output),'-s']
    if mobile:
        cmd+=['-static-libstdc++','-shared','-Wl,--gc-sections,--exclude-libs,ALL,-z,max-page-size=16384,-z,defs','-llog','-landroid','-lm','-ldl']
    elif windows:
        cmd+=['-lole32','-luuid','-lwinmm','-luser32','-Wl,--gc-sections']
    elif apple:
        # The Intel linker omits LC_CODE_SIGNATURE by default. Leave space
        # for the signing tool to add it before sealing the application.
        cmd+=['-Wl,-dead_strip,-headerpad,1000']
    else:
        cmd+=['-lpthread','-ldl','-lm','-Wl,--gc-sections']
    subprocess.run(cmd,cwd=SOURCE,check=True)
    print(output.name,output.stat().st_size,digest(output),flush=True)

def main():
    parser=argparse.ArgumentParser()
    parser.add_argument('targets',nargs='+', choices=['all','ios','android',*TARGETS])
    parser.add_argument('--objects',action='store_true',help='Build only the third-party CPU objects')
    args=parser.parse_args()
    targets=['ios',*TARGETS] if 'all' in args.targets else args.targets
    if 'android' in targets:
        targets=[n for n in targets if n!='android']+[k for k in TARGETS if k.startswith('android')]
    prepare(targets)
    for platform in targets:
        if platform in TARGETS:compile_engine(platform,args.objects)
if __name__=='__main__':main()
