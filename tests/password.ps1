param([string]$Jdk=$env:JAVA_HOME,[string]$Platform=(Join-Path "$env:ANDROID_HOME" 'platforms\android-35'))
$ErrorActionPreference='Stop'
$project=(Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..')).Path
$sdk=(Resolve-Path -LiteralPath "$Platform\android.jar").Path
$classes=Join-Path $project 'build\password'
New-Item -ItemType Directory -Path $classes -Force | Out-Null
& "$Jdk\bin\javac.exe" --release 8 -encoding UTF-8 -classpath $sdk -d $classes "$project\android\DirectPassword.java" "$project\tests\DirectPasswordTest.java"
if($LASTEXITCODE){throw 'Erro ao compilar.'}
& "$Jdk\bin\java.exe" '-Dfile.encoding=UTF-8' '-Dstdout.encoding=UTF-8' -cp "$classes;$sdk" br.com.synko.previa.DirectPasswordTest
if($LASTEXITCODE){throw 'Erro na senha.'}
