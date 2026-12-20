param(
    [Parameter(Mandatory=$true)]
    [ValidateSet("Windows","Mac","Linux","Android")]
    [string[]]$Targets,
    [string]$WebView,
    [string]$Inno,
    [string]$Signer='rcodesign',
    [string]$Python='python',
    [string]$Jdk=$env:JAVA_HOME,
    [string]$Tools="$env:ANDROID_HOME\build-tools\35.0.0",
    [string]$Platform="$env:ANDROID_HOME\platforms\android-35"
)
# Build local artifacts only. No install, network changes, git or upload.
$ErrorActionPreference="Stop"
$root=(Resolve-Path -LiteralPath "$PSScriptRoot\..").Path
function Invoke-SynkoNativeBuild {
    param([string]$System,[string]$Architecture,[string]$Destination)
    $env:GOOS=$System
    $env:GOARCH=$Architecture
    Push-Location -LiteralPath "$root\desktop"
    try {
        & go build -trimpath -buildvcs=false -ldflags="-s -w -buildid=" -o "$root\build\universal\$Destination" .
        if ($LASTEXITCODE) { throw "Build failed for $System / $Architecture" }
    } finally { Pop-Location }
}
if ($Targets -contains "Windows" -and !$WebView) {throw "Provide -WebView with the extracted Microsoft.Web.WebView2 NuGet files."}
if ($WebView) { $WebView=(Resolve-Path -LiteralPath $WebView).Path }
if ($Inno) { $Inno=(Resolve-Path -LiteralPath $Inno).Path }
if (Test-Path -LiteralPath $Signer -PathType Leaf) { $Signer=(Resolve-Path -LiteralPath $Signer).Path }
$before=@($env:GOOS,$env:GOARCH,$env:CGO_ENABLED,$env:GOWORK)
Push-Location -LiteralPath $root
try {
    $env:CGO_ENABLED="0"
    $env:GOWORK="off"
    [void](New-Item -Path "$root\dist\universal\0.7.0" -ItemType Directory -Force)
    $speech=@()
    if($Targets -contains "Windows"){ $speech+=@("windows-amd64","windows-avx2") }
    if($Targets -contains "Mac"){ $speech+=@("darwin-amd64","darwin-arm64","darwin-avx2") }
    if($Targets -contains "Linux"){ $speech+=@("linux-amd64","linux-arm64","linux-avx2") }
    if ($speech.Count) {
        & $Python tools/speech.py @speech
        if($LASTEXITCODE){throw "Dictation build failed"}
    }
    & node tools/build.mjs --universal
    if($LASTEXITCODE){throw "Interface build failed"}
    Copy-Item -LiteralPath "$root\build\universal\Synko.html" -Destination "$root\desktop\Synko.html"
    if($Targets -contains "Windows"){
        Invoke-SynkoNativeBuild "windows" "amd64" "SynkoCore.exe"
        & "$root\tools\windows.ps1" -SDK $WebView -Universal
        Copy-Item -LiteralPath "$root\build\universal\Synko.exe" -Destination "$root\dist\universal\0.7.0\Synko-0.7.0-Windows-x64.exe"
        if ($Inno) {
            & $Inno --quiet --no-ide-signtools "$root\installer\Synko-05.iss"
            if ($LASTEXITCODE) { throw "Setup failed" }
        }
    }
    if($Targets -contains "Mac"){
        foreach($arch in "amd64","arm64"){ Invoke-SynkoNativeBuild "darwin" $arch "synko-darwin-$arch" }
        & $Python desktop/pack.py --only mac --signer $Signer
        if($LASTEXITCODE){throw "Mac packaging failed"}
    }
    if($Targets -contains "Linux"){
        foreach($arch in "amd64","arm64"){ Invoke-SynkoNativeBuild "linux" $arch "synko-linux-$arch" }
        & $Python desktop/pack.py --only linux
        if($LASTEXITCODE){throw "Linux packaging failed"}
    }
    if($Targets -contains "Android"){
        & "$root\tools\android.ps1" -Jdk $Jdk -Tools $Tools -Platform $Platform
    }
} finally {
    $env:GOOS,$env:GOARCH,$env:CGO_ENABLED,$env:GOWORK=$before
    Pop-Location
}
