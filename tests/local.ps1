$ErrorActionPreference = 'Stop'
$project = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$compiler = Join-Path $env:SystemRoot 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
$baseDir = Join-Path $project 'build\tests'
$testDir = Join-Path $baseDir ('qa-'+[Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $testDir -Force | Out-Null
$before = $env:SYNKO_TEST_DIR
try {
    $env:SYNKO_TEST_DIR = $testDir
    $work = Join-Path $testDir 'bin'
    New-Item -ItemType Directory -Path $work | Out-Null
    & node.exe "$project\tools\build.mjs"
    if($LASTEXITCODE -ne 0){throw 'Falha na interface.'}
    & node.exe "$project\tests\interface.mjs"
    if($LASTEXITCODE -ne 0){throw 'Falha nos testes da interface.'}
    $text = [IO.File]::ReadAllText("$project\windows\Files.cs")
    $text = $text.Replace('Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Synko","Local")','Environment.GetEnvironmentVariable("SYNKO_TEST_DIR")')
    $text = $text.Replace('Path.Combine(Downloads(),"Synko")','Path.Combine(Root,"Recebidos")')
    if(!$text.Contains('Root=Environment.GetEnvironmentVariable("SYNKO_TEST_DIR")') -or !$text.Contains('Inbox=Path.Combine(Root,"Recebidos")')){throw 'Confira o isolamento dos arquivos de teste.'}
    [IO.File]::WriteAllText("$work\Files.cs",$text,[Text.Encoding]::UTF8)
    $params = @('/nologo','/target:exe','/platform:x64','/codepage:65001','/langversion:5','/r:System.Drawing.dll',
        '/r:System.Web.Extensions.dll','/r:System.Security.dll','/r:System.IO.Compression.dll','/r:System.IO.Compression.FileSystem.dll',
        "/out:$work\Core.exe","$work\Files.cs","$project\windows\LinkClient.cs","$project\windows\Wire.cs","$project\windows\Session.cs","$project\tests\Core.cs")
    & $compiler @params
    if($LASTEXITCODE -ne 0){throw 'Falha na compilacao dos testes.'}
    & "$work\Core.exe"
    if($LASTEXITCODE -ne 0){throw 'Falha nos testes do Windows.'}
    # A cópia de teste tem apenas uma rota, local ao processo, e usa porta escolhida pelo SO.
    $wire = [IO.File]::ReadAllText("$project\windows\Wire.cs")
    $wire = $wire.Replace('var range=Lan.Route(target);','var range=target=="127.0.0.1"?new Lan{Address=IPAddress.Loopback}:null;')
    $wire = $wire.Replace('client.BeginConnect(IPAddress.Parse(target),Port,null,null)','client.BeginConnect(IPAddress.Loopback,TestPort.Value,null,null)')
    if(!$wire.Contains('TestPort.Value') -or !$wire.Contains('new Lan{Address=IPAddress.Loopback}')){throw 'Confira as rotas de teste.'}
    [IO.File]::WriteAllText("$work\Wire.cs",$wire,[Text.Encoding]::UTF8)
    $local = @($params | Where-Object {$_ -notlike '/out:*' -and $_ -ne "$project\windows\Wire.cs" -and $_ -ne "$project\tests\Core.cs"})
    $local = @("/out:$work\LocalLink.exe") + $local + @("$work\Wire.cs","$project\tests\LocalLink.cs")
    & $compiler @local
    if($LASTEXITCODE -ne 0){throw 'Falha ao compilar a sessao de teste local.'}
    & "$work\LocalLink.exe"
    if($LASTEXITCODE -ne 0){throw 'Falha na sessao de teste local.'}
} finally {
    $env:SYNKO_TEST_DIR = $before
    $parent = (Resolve-Path -LiteralPath $baseDir).Path
    $actual = (Resolve-Path -LiteralPath $testDir).Path
    if((Split-Path -Parent $actual) -eq $parent -and (Split-Path -Leaf $actual) -match '^qa-[a-f0-9]{32}$' -and $actual -eq $testDir){
        Remove-Item -LiteralPath $actual -Recurse -Force
    }
}
