param(
    [string]$Jdk = $env:JAVA_HOME,
    [string]$Tools = (Join-Path "$env:ANDROID_HOME" 'build-tools\35.0.0'),
    [string]$Compiler = 'ISCC.exe'
)
$ErrorActionPreference = 'Stop'
$root = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$dist = Join-Path $root 'dist'
$exe = Join-Path $dist 'Synko.exe'
$apk = Join-Path $dist 'Synko.apk'
$out = Join-Path $dist 'release'
$bin = (Resolve-Path -LiteralPath $Tools).Path
$java = (Resolve-Path -LiteralPath (Join-Path $Jdk 'bin\java.exe')).Path
$iscc = (Get-Command -Name $Compiler -CommandType Application | Select-Object -First 1).Source
$versionInfo = (Get-Item -LiteralPath $exe).VersionInfo
$version = ([version]$versionInfo.FileVersion).ToString(3)
$manifest = [xml](Get-Content -LiteralPath "$root\android\AndroidManifest.xml" -Raw -Encoding utf8)
$androidVersion = $manifest.manifest.GetAttribute('versionName', 'http://schemas.android.com/apk/res/android')
$androidBuild = $manifest.manifest.GetAttribute('versionCode', 'http://schemas.android.com/apk/res/android')
if ($versionInfo.ProductName -ne 'Synko' -or $versionInfo.FileVersion -ne "$version.0" -or $version -ne $androidVersion) {
    throw 'As versoes do Android e do Windows devem coincidir.'
}
$badging = & "$bin\aapt2.exe" dump badging $apk
if ($LASTEXITCODE -ne 0 -or !$badging[0].StartsWith("package: name='br.com.synko.previa' versionCode='$androidBuild' versionName='$version'")) {
    throw 'O pacote Android nao corresponde ao manifesto.'
}
& $java -Xmx128m -jar "$bin\lib\apksigner.jar" verify --verbose --print-certs $apk
if ($LASTEXITCODE -ne 0) { throw 'Verifique a assinatura do APK.' }
& "$bin\zipalign.exe" -c 4 $apk
if ($LASTEXITCODE -ne 0) { throw 'O APK precisa ser alinhado.' }
& node.exe "$root\tools\build.mjs"
if ($LASTEXITCODE -ne 0) { throw 'A interface nao foi gerada.' }
Add-Type -AssemblyName System.IO.Compression.FileSystem
$archive = [IO.Compression.ZipFile]::OpenRead($apk)
try {
    $entry = $archive.GetEntry('assets/Synko.html')
    if ($null -eq $entry) { throw 'Interface ausente no APK.' }
    $stream = $entry.Open()
    try { $pageHash = (Get-FileHash -InputStream $stream -Algorithm SHA256).Hash }
    finally { $stream.Dispose() }
} finally { $archive.Dispose() }
if ($pageHash -ne (Get-FileHash -LiteralPath "$dist\Synko.html").Hash) {
    throw 'Compile o Android com a interface atual antes de gerar a versao.'
}
& node.exe -e "const fs=require('node:fs');if(!fs.readFileSync(process.argv[1]).includes(fs.readFileSync(process.argv[2])))process.exit(1)" $exe "$dist\Synko.html"
if ($LASTEXITCODE -ne 0) { throw 'Compile o Windows com a interface atual antes de gerar a versao.' }

New-Item -ItemType Directory -Force -Path $out | Out-Null
$setup = Join-Path $out "Synko-$version-Windows-x64-Setup.exe"
$android = Join-Path $out "Synko-$version-Android.apk"
& $iscc --quiet --no-ide-signtools "$root\installer\Synko.iss"
if ($LASTEXITCODE -ne 0 -or (Get-Item -LiteralPath $setup).VersionInfo.FileVersion.Trim() -ne "$version.0") {
    throw 'Falha ao criar o instalador para a versao solicitada.'
}
Copy-Item -LiteralPath $apk -Destination $android -Force
$sums = foreach($file in @($setup,$android)){
    (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLowerInvariant() + '  ' + [IO.Path]::GetFileName($file)
}
[IO.File]::WriteAllText("$out\SHA256SUMS.txt", ($sums -join [Environment]::NewLine) + [Environment]::NewLine, [Text.Encoding]::ASCII)
Get-Item -LiteralPath $setup,$android,"$out\SHA256SUMS.txt" | Select-Object Name,Length
