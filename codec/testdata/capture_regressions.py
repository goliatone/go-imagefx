"""Capture oriented HEIF and BigTIFF regression oracles into a NEW directory."""
import base64
import hashlib
import json
import subprocess
import sys
from pathlib import Path

root = Path(__file__).resolve().parents[4]
manifest = json.loads((root / 'tests/fixtures/go-server-migration/manifest.json').read_text())
for name, sha in manifest['source']['files'].items():
    if name == 'cyanotype.py' or name.startswith('cyanotype_studio/'):
        assert hashlib.sha256((root / name).read_bytes()).hexdigest() == sha, name
sys.path.insert(0, str(root))
sys.dont_write_bytecode = True
from cyanotype import load_rgba
from PIL import Image
from pillow_heif import register_heif_opener

register_heif_opener()
out = Path(sys.argv[1])
out.mkdir()
image = Image.frombytes('RGBA', (33, 19), bytes((i * 73 + i // 13 * 17) % 256 for i in range(33 * 19 * 4)))
rows = []
def record(path, oracle=None):
    expected, _ = load_rgba(oracle or path)
    rows.append(dict(name=path.name, width=expected.width, height=expected.height,
                     pixels=base64.b64encode(expected.tobytes()).decode(),
                     sha256=hashlib.sha256(path.read_bytes()).hexdigest()))

for orientation in range(1, 9):
    exif = Image.Exif()
    exif[274] = orientation
    path = out / f'heif-orientation-{orientation}.heic'
    image.save(path, format='HEIF', exif=exif)
    record(path)
# tiffcp emits real 64-bit IFDs in both byte orders; no large allocation needed.
source = out / 'source.tiff'
image.save(source)
for name, flag in [('le', '-L'), ('be', '-B')]:
    path = out / f'bigtiff-{name}.tiff'
    subprocess.run(['/opt/homebrew/opt/libtiff/bin/tiffcp', '-8', flag, str(source), str(path)], check=True)
    assert path.read_bytes()[:4] == (b'II+\0' if name == 'le' else b'MM\0+')
    # Pillow 13 cannot read big-endian BigTIFF; it is the same untransformed
    # raster as the little-endian file, which supplies the reference pixels.
    record(path, out / 'bigtiff-le.tiff' if name == 'be' else None)
source.unlink()
(out / 'regressions.json').write_text(json.dumps(rows, separators=(',', ':')) + '\n')
