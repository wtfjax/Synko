param(
    [string]$Jdk=$env:JAVA_HOME,
    [string]$Tools=(Join-Path "$env:ANDROID_HOME" 'build-tools\35.0.0'),
    [string]$Platform=(Join-Path "$env:ANDROID_HOME" 'platforms\android-35')
)
$ErrorActionPreference = 'Stop'
function Invoke-BuildStep {
    param([string]$Command, [string[]]$Parameters)
    & $Command @Parameters
    if ($LASTEXITCODE -ne 0) { throw "Falha na compilacao com $Command ($LASTEXITCODE)." }
}
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$jdkPath = (Resolve-Path -LiteralPath $Jdk).Path
$bin = (Resolve-Path -LiteralPath $Tools).Path
$lib = (Resolve-Path -LiteralPath (Join-Path $Platform 'android.jar')).Path
$dir = Join-Path $root 'build\android-05'
$src = Join-Path $root 'android'
$release = New-Item -ItemType Directory -Path (Join-Path $root 'dist\universal') -Force
$out = Join-Path $release.FullName 'Synko-0.5.0-Android.apk'
$signDir = Join-Path $env:LOCALAPPDATA 'Synko\PreviewBuild'
foreach($path in @("$dir\assets","$dir\classes","$dir\dex","$dir\gen",$signDir)){
    New-Item -ItemType Directory -Path $path -Force | Out-Null
}
Invoke-BuildStep 'node.exe' @("$root\tools\build.mjs","--universal")
Copy-Item -LiteralPath "$root\build\universal\Synko.html" -Destination "$dir\assets\Synko.html"
Invoke-BuildStep "$bin\aapt2.exe" @('compile','--dir',"$src\res",'-o',"$dir\res.zip")
Invoke-BuildStep "$bin\aapt2.exe" @('link','-o',"$dir\app.apk",'-I',$lib,'--manifest',"$src\AndroidManifest.xml",'--java',"$dir\gen",'-A',"$dir\assets","$dir\res.zip")
$sourceList = @(Get-ChildItem -LiteralPath $src -Filter "*.java" -File | Select-Object -ExpandProperty FullName)
$sourceList += @(Get-ChildItem -LiteralPath "$dir\gen" -Recurse -Filter "*.java" -File | Select-Object -ExpandProperty FullName)
Invoke-BuildStep "$jdkPath\bin\javac.exe" (@('-J-Xmx192m','-encoding','UTF-8','--release','8','-classpath',$lib,'-d',"$dir\classes") + $sourceList)
Invoke-BuildStep "$jdkPath\bin\jar.exe" @('cf',"$dir\code.jar",'-C',"$dir\classes",'.')
Invoke-BuildStep "$jdkPath\bin\java.exe" @('-Xmx256m','-cp',"$bin\lib\d8.jar",'com.android.tools.r8.D8','--min-api','29','--lib',$lib,'--output',"$dir\dex","$dir\code.jar")
Add-Type -AssemblyName System.IO.Compression.FileSystem
$apk = [System.IO.Compression.ZipFile]::Open("$dir\app.apk",'Update')
try {
    [System.IO.Compression.ZipFileExtensions]::CreateEntryFromFile($apk,"$dir\dex\classes.dex",'classes.dex') | Out-Null
} finally { $apk.Dispose() }
Invoke-BuildStep "$bin\zipalign.exe" @('-f','4',"$dir\app.apk","$dir\aligned.apk")
# Only the local Windows user can reopen the build password via DPAPI.
$store = Join-Path $signDir 'preview.p12'
$stamp = Join-Path $signDir 'preview.dpapi'
if (!(Test-Path -LiteralPath $stamp)) {
    if (Test-Path -LiteralPath $store) { throw 'Senha local da chave de testes indisponivel.' }
    $random = [Security.Cryptography.RandomNumberGenerator]::Create()
    $bytes = New-Object byte[] 36
    try { $random.GetBytes($bytes) } finally {$random.Dispose()}
    ConvertTo-SecureString ([Convert]::ToBase64String($bytes)) -AsPlainText -Force | ConvertFrom-SecureString | Set-Content -LiteralPath $stamp -Encoding ASCII
    [Array]::Clear($bytes,0,$bytes.Length)
}
$secure = ConvertTo-SecureString (Get-Content -LiteralPath $stamp -Raw).Trim()
try {
    $env:SYNKO_BUILD_UNLOCK = [System.Net.NetworkCredential]::new('build',$secure).Password
    if (!(Test-Path -LiteralPath $store)) {
        Invoke-BuildStep "$jdkPath\bin\keytool.exe" @('-genkeypair','-keystore',$store,'-storetype','PKCS12','-alias','synko-preview','-keyalg','RSA','-keysize','3072','-validity','3650','-dname','CN=Synko Preview','-storepass:env','SYNKO_BUILD_UNLOCK')
    }
    Invoke-BuildStep "$jdkPath\bin\java.exe" @('-Xmx128m','-jar',"$bin\lib\apksigner.jar",'sign','--ks',$store,'--ks-pass','env:SYNKO_BUILD_UNLOCK','--v4-signing-enabled','false','--out',$out,"$dir\aligned.apk")
} finally {
    Remove-Item -LiteralPath Env:\SYNKO_BUILD_UNLOCK -ErrorAction SilentlyContinue
    $secure.Dispose()
}
Invoke-BuildStep "$jdkPath\bin\java.exe" @('-Xmx128m','-jar',"$bin\lib\apksigner.jar",'verify','--verbose',$out)
Invoke-BuildStep "$bin\zipalign.exe" @('-c','4',$out)
Invoke-BuildStep "$bin\aapt2.exe" @('dump','permissions',$out)
Get-Item -LiteralPath $out | Select-Object Name,Length
