param([Parameter(Mandatory=$true)][string]$SDK, [string]$OutputPath)
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$sdkDir = (Resolve-Path -LiteralPath $SDK).Path
$net = Join-Path $sdkDir 'lib\net462'
$native = Join-Path $sdkDir 'runtimes\win-x64\native'
$csc = Join-Path $env:SystemRoot 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
& node.exe "$root\tools\build.mjs"
if ($LASTEXITCODE -ne 0) {throw 'Interface invalida.'}
$out = if($OutputPath){[IO.Path]::GetFullPath((Join-Path (Get-Location) $OutputPath))}else{Join-Path $root 'dist\Synko.exe'}
$parameters = @('/nologo','/target:winexe','/platform:x64','/optimize+','/codepage:65001','/langversion:5',
    '/r:System.Windows.Forms.dll','/r:System.Drawing.dll','/r:System.Web.Extensions.dll','/r:System.Security.dll',
    '/r:System.IO.Compression.dll','/r:System.IO.Compression.FileSystem.dll',
    "/win32icon:$root\windows\Synko.ico","/out:$out","/resource:$root\dist\Synko.html,Synko.html",
    "/resource:$native\WebView2Loader.dll,WebView2Loader.dll")
foreach ($file in @('Microsoft.Web.WebView2.Core.dll','Microsoft.Web.WebView2.WinForms.dll')) {
    $parameters += "/r:$net\$file"
    $parameters += "/resource:$net\$file,$file"
}
$parameters += @(Get-ChildItem -LiteralPath "$root\windows" -Filter '*.cs' -File | Select-Object -ExpandProperty FullName)
& $csc @parameters
if ($LASTEXITCODE -ne 0) {throw 'Falha na compilacao para Windows.'}
Get-Item -LiteralPath $out | Select-Object Name,Length
