"""Compila cópias isoladas do Synko. Os arquivos de produção ficam intactos."""
from pathlib import Path
import argparse, hashlib, os, shutil, subprocess, sys, zipfile

def run(*args):
    subprocess.run(list(map(str, args)), check=True)
def change(text, old, new):
    if text.count(old) != 1:
        raise ValueError('Revisar marcador de versão em ' + old)
    return text.replace(old, new)
def digest(p):
    with open(p, 'rb') as f:
        return hashlib.file_digest(f, 'sha256').hexdigest()

p=argparse.ArgumentParser(description=__doc__)
p.add_argument('target',choices=['android','windows'])
p.add_argument('--root',type=Path,required=True,help='Pasta do código-fonte do Synko')
p.add_argument('--out',type=Path,required=True,help='Pasta de saída dos pacotes de teste')
p.add_argument('--tools',type=Path,help='Pasta build-tools do Android SDK')
p.add_argument('--platform',type=Path,help='Pasta platforms/android-35')
p.add_argument('--apk',type=Path,help='Cópia oficial do APK 0.7.0 para aproveitar os componentes de voz')
p.add_argument('--webview',type=Path,help='Pasta do SDK Microsoft.Web.WebView2')
a=p.parse_args()
for k,v in vars(a).items():
    if isinstance(v,Path):setattr(a,k,v.resolve())
root=a.root
out=a.out
out.mkdir(exist_ok=True,parents=True)
os.chdir(root)
build=root/'build'
directory=build/'previa-rede'
directory.mkdir(parents=True,exist_ok=True)
run('node.exe','tools/build.mjs','--universal')
page=(build/'universal/Synko.html').read_text('utf-8')
page=change(page,"' em Downloads/Synko'","' em Downloads/Synko Teste'")
assert 'pairDisplayed()' in page and 'Ver código' in page
html=directory/'Synko.html'
html.write_bytes(page.encode('utf-8'))
if a.target=='android':
    if not (a.platform and a.tools):p.error('--platform e --tools são obrigatórios')
    java=Path(os.environ['JAVA_HOME'])/'bin'
    sdk=a.platform/'android.jar'
    aapt=a.tools/'aapt2.exe'
    stage=directory/'android'
    for folder in ['assets','src','gen','classes','dex']:
        (stage/folder).mkdir(parents=True,exist_ok=True)
    if a.apk:
        if digest(a.apk)!='e5f787e48a4f58ebf2f9dbc71c3a292caeeea29c457e22a2f824df48a9496b14':
            raise ValueError('O APK precisa ser o original da versão 0.7.0')
        speech=build/'speech'
        resources={'assets/ggml-base-q5_1.bin':speech/'ggml-base-q5_1.bin'}
        for abi in ['arm64-v8a','armeabi-v7a','x86','x86_64']:
            resources['lib/'+abi+'/libsynko_speech.so']=speech/('android-'+abi)/'libsynko_speech.so'
        with zipfile.ZipFile(a.apk) as archive:
            for name,dest in resources.items():
                dest.parent.mkdir(exist_ok=True,parents=True)
                if dest.exists():
                    if hashlib.sha256(archive.read(name)).hexdigest()!=digest(dest):
                        raise ValueError('Revisar arquivo de voz existente: '+name)
                    continue
                with archive.open(name) as src, dest.open('xb') as dst:shutil.copyfileobj(src,dst)
    doc=(root/'android/AndroidManifest.xml').read_text('utf-8')
    for before,after in [('android:versionCode="8"','android:versionCode="9"'),
                         ('android:versionName="0.7.0"','android:versionName="0.7.0-rede.1"'),
                         ('android:label="Synko"','android:label="Synko Teste"')]:
        doc=change(doc,before,after)
    manifest=stage/'AndroidManifest.xml'
    manifest.write_text(doc,encoding='utf-8')
    sources=[]
    for path in sorted((root/'android').glob('*.java')):
        code=path.read_text('utf-8')
        if path.name=='LocalFiles.java':
            code=change(code,'Environment.DIRECTORY_DOWNLOADS+"/Synko/"','Environment.DIRECTORY_DOWNLOADS+"/Synko Teste/"')
        if path.name=='LinkService.java':
            code=change(code,'.setContentTitle("Synko")','.setContentTitle("Synko Teste")')
        if path.name in ('MainActivity.java','Session.java'):
            code=change(code,'Downloads/Synko','Downloads/Synko Teste')
        dest=stage/'src'/path.name
        dest.write_text(code,encoding='utf-8')
        sources.append(dest)
    shutil.copyfile(html,stage/'assets/Synko.html')
    run(aapt,'compile','--dir','android/res','-o',stage/'res.zip')
    run(aapt,'link','-o',stage/'base.apk','-I',sdk,'--manifest',manifest,'--java',stage/'gen',
        '-A',stage/'assets','--rename-manifest-package','br.com.synko.previa.testerede',
        '--custom-package','br.com.synko.previa',stage/'res.zip')
    run(java/'javac.exe','-J-Xmx192m','-encoding','UTF-8','--release','8','-classpath',sdk,
        '-d',stage/'classes',*sources,*(stage/'gen').rglob('*.java'))
    run(java/'jar.exe','cf',stage/'code.jar','-C',stage/'classes','.')
    run(java/'java.exe','-Xmx256m','-cp',a.tools/'lib/d8.jar','com.android.tools.r8.D8','--min-api','29',
        '--lib',sdk,'--output',stage/'dex',stage/'code.jar')
    unsigned=stage/'unsigned.apk'
    shutil.copyfile(stage/'base.apk',unsigned)
    run(sys.executable,'tools/apk.py',unsigned,stage/'dex/classes.dex')
    run(a.tools/'zipalign.exe','-f','-P','16','4',unsigned,stage/'aligned.apk')
    print('APK de teste alinhado. Para instalar, assine aligned.apk com apksigner e sua própria chave de teste.')
else:
    if not a.webview:p.error('--webview é obrigatório')
    stage=directory/'windows'
    stage.mkdir(exist_ok=True)
    net=a.webview/'lib/net462'
    csc=Path(os.environ['SystemRoot'])/'Microsoft.NET/Framework64/v4.0.30319/csc.exe'
    sources=[]
    for name in ['Program.cs','Files.cs','Wire.cs','LinkClient.cs','Tray.cs']:
        code=(root/'windows'/name).read_text('utf-8-sig')
        if name=='Files.cs':
            code=change(code,'"Synko","Universal"','"Synko Teste","Universal"')
            code=code.replace('Path.Combine(Downloads(),"Synko")','Path.Combine(Downloads(),"Synko Teste")',1)
            assert 'Path.Combine(Downloads(),"Synko Teste")' in code.split('#elif')[0]
        if name in ['Program.cs','Files.cs']:
            code=change(code,'Synko · Universal','Synko · Teste de rede')
        (stage/name).write_text(code,encoding='utf-8-sig')
        sources.append(stage/name)
    sources.append(root/'desktop/windows/LinkClient.cs')
    exe=out/'Synko-Teste-Windows-x64.exe'
    args=['/nologo','/target:winexe','/platform:x64','/optimize+','/codepage:65001','/langversion:5',
          '/define:SYNKO_UNIVERSAL','/win32icon:'+str(root/'windows/Synko.ico'),'/out:'+str(exe)]
    for ref in ['System.Windows.Forms','System.Drawing','System.Web.Extensions','System.Security','System.IO.Compression','System.IO.Compression.FileSystem']:
        args.append('/r:'+ref+'.dll')
    resources={'Synko.html':html,'WebView2Loader.dll':a.webview/'runtimes/win-x64/native/WebView2Loader.dll',
               'SynkoCore.exe':build/'universal/SynkoCore.exe',
               'SynkoVoice.exe':build/'speech/windows-amd64/SynkoVoice.exe',
               'SynkoVoiceAvx2.exe':build/'speech/windows-avx2/SynkoVoice.exe',
               'ggml-base-q5_1.bin':build/'speech/ggml-base-q5_1.bin'}
    for dll in ['Microsoft.Web.WebView2.Core.dll','Microsoft.Web.WebView2.WinForms.dll']:
        args.append('/r:'+str(net/dll))
        resources[dll]=net/dll
    for name,source in resources.items():
        if not source.is_file():raise FileNotFoundError(source)
        args.append('/resource:'+str(source)+','+name)
    run(csc,*args,*sources)
    print(exe.name,exe.stat().st_size,digest(exe))
