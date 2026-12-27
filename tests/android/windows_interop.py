"""Run a Windows engine against the packaged Android service on loopback."""
import argparse
import json
import os
from pathlib import Path
import subprocess
import tempfile

from run import ROOT, HERE, BUILD, dependencies


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--platform', type=Path, required=True, help='Android SDK platforms/android-35 folder')
    parser.add_argument('--cache', type=Path, default=BUILD / 'robolectric')
    parser.add_argument('--classes', type=Path, default=BUILD / 'android-07' / 'classes',
                        help='Directory of compiled Android application classes')
    parser.add_argument('--fetch', action='store_true', help='Fetch pinned dependencies, once')
    args = parser.parse_args()
    cache = args.cache.resolve()
    cache.mkdir(parents=True, exist_ok=True)
    classes = args.classes.resolve()
    sdk = args.platform.resolve() / 'android.jar'
    if not sdk.is_file() or not (classes / 'br/com/synko/previa/LinkService.class').is_file():
        parser.error('Check --platform and compile the app first')
    java = Path(os.environ['JAVA_HOME']) / 'bin'
    core = ROOT / 'ios/Core'
    with tempfile.TemporaryDirectory(dir=cache) as directory:
        work = Path(directory)
        cp = os.pathsep.join(map(str, [work, classes, sdk, *dependencies(cache, work, args.fetch)]))
        subprocess.run([java / 'javac', '-J-Xmx140m', '-encoding', 'UTF-8', '-proc:none',
                        '-cp', cp, '-d', work, HERE / 'WindowsPairingTest.java'], check=True)
        overlay = work / 'overlay.json'
        mapping = {str(core / 'link/windows_pairing_test.go'): str(HERE / 'windows_pairing_test.go')}
        overlay.write_text(json.dumps({'Replace': mapping}), encoding='utf-8')
        env = dict(os.environ, SYNKO_JAVA=str(java / ('java.exe' if os.name == 'nt' else 'java')),
                   SYNKO_ANDROID_CACHE=str(cache), SYNKO_ANDROID_WORK=str(work), SYNKO_ANDROID_CP=cp)
        subprocess.run(['go', 'test', '-overlay', str(overlay), '-count=1', '-timeout', '210s',
                        '-v', '-run', '^TestWindowsAndroidService$', './link'],
                       check=True, env=env, cwd=core, timeout=270)


if __name__ == '__main__':
    main()
