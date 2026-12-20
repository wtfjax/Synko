param([Parameter(Mandatory=$true)][string]$SDK, [string]$OutputPath, [switch]$IPhoneProfile, [switch]$Universal)
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$sdkDir = (Resolve-Path -LiteralPath $SDK).Path
$net = Join-Path $sdkDir 'lib\net462'
$native = Join-Path $sdkDir 'runtimes\win-x64\native'
$csc = Join-Path $env:SystemRoot 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
$html = Join-Path $root 'dist\Synko.html'
if ($Universal) {
    if($IPhoneProfile){throw 'Escolha apenas um destino.'}
    $html = Join-Path $root 'build\universal\Synko.html'
    if (!$OutputPath) { $OutputPath = 'build\universal\Synko.exe' }
    & node.exe "$root\tools\build.mjs" --universal
} elseif ($IPhoneProfile) {
    $html = Join-Path $root 'dist\iphone\Synko-PC.html'
    if (!$OutputPath) { $OutputPath = 'dist\iphone\Synko-iPhone-Windows.exe' }
    & node.exe "$root\tools\build.mjs" --iphone-pc
} else {
    & node.exe "$root\tools\build.mjs"
}
if ($LASTEXITCODE -ne 0) {throw 'Interface invalida.'}
$out = if($OutputPath){[IO.Path]::GetFullPath((Join-Path (Get-Location) $OutputPath))}else{Join-Path $root 'dist\Synko.exe'}
$parameters = @('/nologo','/target:winexe','/platform:x64','/optimize+','/codepage:65001','/langversion:5',
    '/r:System.Windows.Forms.dll','/r:System.Drawing.dll','/r:System.Web.Extensions.dll','/r:System.Security.dll',
    '/r:System.IO.Compression.dll','/r:System.IO.Compression.FileSystem.dll',
    "/win32icon:$root\windows\Synko.ico","/out:$out","/resource:$html,Synko.html",
    "/resource:$native\WebView2Loader.dll,WebView2Loader.dll")
if ($IPhoneProfile) { $parameters += '/define:SYNKO_IPHONE' }
foreach ($file in @('Microsoft.Web.WebView2.Core.dll','Microsoft.Web.WebView2.WinForms.dll')) {
    $parameters += "/r:$net\$file"
    $parameters += "/resource:$net\$file,$file"
}
if ($Universal) {
    $parameters += '/define:SYNKO_UNIVERSAL'
    $parameters += "/resource:$root\build\universal\SynkoCore.exe,SynkoCore.exe"
    $parameters += "/resource:$root\build\speech\windows-amd64\SynkoVoice.exe,SynkoVoice.exe"
    $parameters += "/resource:$root\build\speech\windows-avx2\SynkoVoice.exe,SynkoVoiceAvx2.exe"
    $parameters += "/resource:$root\build\speech\ggml-base-q5_1.bin,ggml-base-q5_1.bin"
    foreach($file in 'Program.cs','Files.cs','Wire.cs','LinkClient.cs','Tray.cs'){ $parameters += "$root\windows\$file" }
    $parameters += "$root\desktop\windows\LinkClient.cs"
} else {
    $parameters += @(Get-ChildItem -LiteralPath "$root\windows" -Filter '*.cs' -File | Select-Object -ExpandProperty FullName)
}
& $csc @parameters
if ($LASTEXITCODE -ne 0) {throw 'Falha na compilacao para Windows.'}
Get-Item -LiteralPath $out | Select-Object Name,Length
