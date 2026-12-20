"""Append the uncompressed speech model and libraries before zipalign/sign."""
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED, ZIP_STORED
import sys
from speech import CACHE, MODEL, MODEL_HASH, digest, TARGETS

def package(apk, dex):
    if digest(MODEL) != MODEL_HASH:
        raise ValueError('Modelo de voz alterado')
    with ZipFile(apk, 'a') as z:
        if any(name.startswith('lib/') or name in ('classes.dex', 'assets/'+MODEL.name) for name in z.namelist()):
            raise ValueError('Use um APK novo do aapt2')
        z.write(dex, 'classes.dex', compress_type=ZIP_DEFLATED)
        z.write(MODEL, 'assets/'+MODEL.name, compress_type=ZIP_STORED)
        for target in TARGETS:
            if not target.startswith('android-'):
                continue
            abi = target.removeprefix('android-')
            library = CACHE / target / 'libsynko_speech.so'
            z.write(library, f'lib/{abi}/{library.name}', compress_type=ZIP_STORED)

if __name__ == '__main__':
    package(Path(sys.argv[1]), Path(sys.argv[2]))
