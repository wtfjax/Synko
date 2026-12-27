"""Exercise the Android service in Robolectric. Only --fetch uses the network."""
import argparse
import hashlib
import os
from pathlib import Path, PurePosixPath
import subprocess
import tempfile
from urllib.request import urlopen
import zipfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
BUILD = ROOT / 'build'
CENTRAL = 'https://repo.maven.apache.org/maven2/'
GOOGLE = 'https://dl.google.com/dl/android/maven2/'


def digest(path):
    sha = hashlib.sha256()
    with path.open('rb') as f:
        for chunk in iter(lambda: f.read(256 * 1024), b''):
            sha.update(chunk)
    return sha.hexdigest()


def dependencies(cache, work, fetch):
    for line in (HERE / 'dependencies.txt').read_text('ascii').splitlines():
        expected, relative = line.split('  ')
        source = PurePosixPath(relative)
        if source.is_absolute() or '..' in source.parts or source.suffix not in {'.jar', '.aar'}:
            raise ValueError(relative)
        path = cache / source.name
        if not path.exists():
            if not fetch:
                raise FileNotFoundError(f'Run once with --fetch to obtain {path.name}')
            base = GOOGLE if relative.startswith('androidx/') else CENTRAL
            print('Fetching', path.name, flush=True)
            tmp = work / (source.name + '.part')
            with urlopen(base + relative, timeout=120) as response, tmp.open('xb') as out:
                for data in iter(lambda: response.read(256 * 1024), b''):
                    out.write(data)
            if digest(tmp) != expected:
                raise ValueError('Download SHA-256 mismatch: ' + path.name)
            tmp.replace(path)
        if path.is_symlink() or digest(path) != expected:
            raise ValueError('Cached SHA-256 mismatch: ' + path.name)
        if path.name.startswith('android-all-instrumented-'):
            continue  # Loaded per Android version via robolectric.dependency.dir
        if path.suffix == '.aar':
            unpacked = work / (path.stem + '.jar')
            with zipfile.ZipFile(path) as archive:
                unpacked.write_bytes(archive.read('classes.jar'))
            yield unpacked
        else:
            yield path


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--platform', type=Path, required=True, help='Android SDK platforms/android-35 directory')
    parser.add_argument('--cache', type=Path, default=BUILD / 'robolectric')
    parser.add_argument('--classes', type=Path, default=BUILD / 'android-07' / 'classes',
                        help='Directory of compiled Android application classes')
    parser.add_argument('--fetch', action='store_true', help='Allow fetching missing pinned test dependencies')
    options = parser.parse_args()
    cache = options.cache.resolve()
    classes = options.classes.resolve()
    sdk = options.platform.resolve() / 'android.jar'
    if not sdk.is_file() or not (classes / 'br/com/synko/previa/LocalAlerts.class').is_file():
        parser.error('Check --platform and build the Android package first')
    java = Path(os.environ['JAVA_HOME']) / 'bin'
    cache.mkdir(exist_ok=True, parents=True)
    with tempfile.TemporaryDirectory(dir=cache) as temp:
        work = Path(temp)
        cp = os.pathsep.join(map(str, [work, classes, sdk, *dependencies(cache, work, options.fetch)]))
        subprocess.run([java / 'javac', '-J-Xmx140m', '-encoding', 'UTF-8', '-proc:none',
                        '-cp', cp, '-d', work, HERE / 'LocalAlertsTest.java',
                        HERE / 'PairingTest.java'], check=True)
        for api in (29, 35):
            print('Android API', api, flush=True)
            subprocess.run([java / 'java', '-Xmx256m', '-XX:ActiveProcessorCount=2', '-XX:+UseSerialGC',
                            '-Dfile.encoding=UTF-8', '-Drobolectric.offline=true',
                            f'-Drobolectric.enabledSdks={api}', f'-Drobolectric.dependency.dir={cache}',
                            '-cp', cp, 'org.junit.runner.JUnitCore', 'br.com.synko.previa.LocalAlertsTest',
                            'br.com.synko.previa.PairingTest'],
                           check=True, cwd=work, timeout=180)


if __name__ == '__main__':
    main()
