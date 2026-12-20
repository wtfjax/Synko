param(
    [Parameter(Mandatory=$true)][string]$Jdk,
    [Parameter(Mandatory=$true)][string]$Platform,
    [Parameter(Mandatory=$true)][string]$JsonJar
)
$ErrorActionPreference = 'Stop'
$repo = (Resolve-Path "$PSScriptRoot\..\..").Path
$androidJar = (Resolve-Path "$Platform\android.jar").Path
$json = (Resolve-Path $JsonJar).Path
if ((Get-FileHash $json).Hash -ne '3EA61B2A06E31EDF1C91134FE9106B0EBB16628BE169F3DB75BC7A2B06B45796') { throw 'Expected org.json:json:20250517.' }
$work = (New-Item -ItemType Directory -Path "$repo\build\tests\ios-$([Guid]::NewGuid().ToString('N'))" -Force).FullName
$java = (Resolve-Path "$Jdk\bin\java.exe").Path
$javac = (Resolve-Path "$Jdk\bin\javac.exe").Path
$compiler = "$env:SystemRoot\Microsoft.NET\Framework64\v4.0.30319\csc.exe"
$before = @($env:SYNKO_WINDOWS_PROBE,$env:SYNKO_JAVA,$env:SYNKO_JAVA_CP)
Push-Location "$repo\ios\Core"
try {
    $files = [IO.File]::ReadAllText("$repo\windows\Files.cs").Replace(
        'Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Synko","Local")',
        'Environment.GetEnvironmentVariable("SYNKO_TEST_DIR")').Replace(
        'Path.Combine(Downloads(),"Synko")','Path.Combine(Root,"Recebidos")').Replace(
        'Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Synko","iPhone")',
        'Environment.GetEnvironmentVariable("SYNKO_TEST_DIR")').Replace(
        'Path.Combine(Downloads(),"Synko-iPhone")','Path.Combine(Root,"Recebidos")')
    $wire = [IO.File]::ReadAllText("$repo\windows\Wire.cs").Replace(
        'var range=Lan.Route(target);','var range=target=="127.0.0.1"?new Lan{Address=IPAddress.Loopback}:null;').Replace(
        'client.BeginConnect(IPAddress.Parse(target),Port,null,null)','client.BeginConnect(IPAddress.Loopback,TestPort.Value,null,null)')
    if ([regex]::Matches($files,[regex]::Escape('Root=Environment.GetEnvironmentVariable("SYNKO_TEST_DIR")')).Count -ne 2 -or
        [regex]::Matches($files,[regex]::Escape('Inbox=Path.Combine(Root,"Recebidos")')).Count -ne 3 -or
        !$wire.Contains('TestPort.Value') -or !$wire.Contains('new Lan{Address=IPAddress.Loopback}')){throw 'Test isolation check failed.'}
    [IO.File]::WriteAllText("$work\Files.cs",$files,[Text.Encoding]::UTF8)
    [IO.File]::WriteAllText("$work\Wire.cs",$wire,[Text.Encoding]::UTF8)
    $env:SYNKO_WINDOWS_PROBE="$work\WindowsProbe.exe"
    $flags = @('/nologo','/target:exe','/platform:x64','/codepage:65001','/langversion:5','/r:System.Drawing.dll',
        '/r:System.Web.Extensions.dll','/r:System.Security.dll','/r:System.IO.Compression.dll','/r:System.IO.Compression.FileSystem.dll',
        "/out:$env:SYNKO_WINDOWS_PROBE","$work\Files.cs","$repo\windows\LinkClient.cs","$work\Wire.cs","$repo\windows\Session.cs","$PSScriptRoot\WindowsProbe.cs")
    & $compiler @flags
    if($LASTEXITCODE -ne 0){throw 'Windows probe failed to compile.'}
    [IO.File]::WriteAllText("$work\SystemClock.java",'package android.os; public class SystemClock {public static long elapsedRealtime(){return System.nanoTime()/1000000L;}}')
    [IO.File]::WriteAllText("$work\Log.java",'package android.util; public class Log {public static int i(String name,String msg){System.err.println(msg);return 0;}}')
    $env:SYNKO_JAVA=$java
    $env:SYNKO_JAVA_CP="$work;$json;$androidJar"
    & $javac -encoding UTF-8 -cp $env:SYNKO_JAVA_CP -d $work "$work\SystemClock.java" "$work\Log.java" "$repo\android\Wire.java" "$repo\android\Session.java" "$repo\android\AddressBook.java" "$repo\android\Arrival.java" "$PSScriptRoot\ContactsProbe.java" "$PSScriptRoot\AndroidProbe.java" "$PSScriptRoot\AndroidArrival.java"
    if($LASTEXITCODE -ne 0){throw 'Android probe failed to compile.'}
    & $java -Xmx96m -cp $env:SYNKO_JAVA_CP br.com.synko.previa.AndroidArrival
    if($LASTEXITCODE -ne 0){throw 'Android notifications failed.'}
    & $java -Xmx96m -cp $env:SYNKO_JAVA_CP br.com.synko.previa.ContactsProbe
    if($LASTEXITCODE -ne 0){throw 'Android contacts failed.'}
    go test -v -count=1 -timeout 180s ./link
    if($LASTEXITCODE -ne 0){throw 'A test failed.'}
    Write-Host 'Windows / perfil para iPhone'
    & $compiler @flags '/define:SYNKO_IPHONE'
    if($LASTEXITCODE -ne 0){throw 'Windows iPhone probe failed to compile.'}
    go test -v -count=1 -run '^TestWindowsInterop$' -timeout 120s ./link
    if($LASTEXITCODE -ne 0){throw 'iPhone profile test failed.'}
} finally {
    Pop-Location
    $env:SYNKO_WINDOWS_PROBE,$env:SYNKO_JAVA,$env:SYNKO_JAVA_CP=$before
    $actual=(Resolve-Path -LiteralPath $work).Path
    if ((Split-Path -Parent $actual) -eq "$repo\build\tests" -and (Split-Path -Leaf $actual) -match '^ios-[a-f0-9]{32}$' -and $actual -eq $work){
        Remove-Item -LiteralPath $actual -Recurse -Force
    }
}
