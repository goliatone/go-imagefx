"""Capture T08 codec/encoder oracles from pinned source into a new directory."""
from pathlib import Path
import sys,json,hashlib,base64
root=Path(__file__).resolve().parents[4]
manifest=json.loads((root/'tests/fixtures/go-server-migration/manifest.json').read_text())
for name,sha in manifest['source']['files'].items():
 if name=='cyanotype.py' or name.startswith('cyanotype_studio/'):assert hashlib.sha256((root/name).read_bytes()).hexdigest()==sha,name
sys.path.insert(0,str(root));sys.dont_write_bytecode=True
from cyanotype import load_rgba
from PIL import Image,ImageCms
out=Path(sys.argv[1]);out.mkdir(exist_ok=True)
rows=[]
for p in (root/'tests/fixtures/go-server-migration/golden/inputs').iterdir():
 im,_=load_rgba(p);data=p.read_bytes();(out/p.name).write_bytes(data);rows.append(dict(name=p.name,width=im.width,height=im.height,pixels=base64.b64encode(im.tobytes()).decode(),sha256=hashlib.sha256(data).hexdigest()))
im=Image.frombytes('RGBA',(33,19),bytes((i*73+i//13*17)%256 for i in range(33*19*4)))
for fmt,extension in [('PNG','png'),('TIFF','tiff'),('WEBP','webp'),('JPEG','jpg')]:
 for mode in (['RGB','L','CMYK'] if fmt=='JPEG' else ['RGBA','RGB','L','LA'] if fmt=='TIFF' else ['RGBA','RGB','L']):
  p=out/f'mode-{mode}.{extension}';im.convert(mode).save(p,format=fmt);expected,_=load_rgba(p);rows.append(dict(name=p.name,width=expected.width,height=expected.height,pixels=base64.b64encode(expected.tobytes()).decode(),sha256=hashlib.sha256(p.read_bytes()).hexdigest()))
for orientation in range(1,9):
 p=out/f'orientation-{orientation}.png';exif=Image.Exif();exif[274]=orientation;im.save(p,exif=exif);expected,_=load_rgba(p);rows.append(dict(name=p.name,width=expected.width,height=expected.height,pixels=base64.b64encode(expected.tobytes()).decode(),sha256=hashlib.sha256(p.read_bytes()).hexdigest()))
(out/'vectors.json').write_text(json.dumps(rows,separators=(',',':'))+'\n')

from pathlib import Path
import json,base64,io,random
from PIL import Image
rows=[]
for w,h in ((17,13),(300,300),(17000,1)):
 for channels in (1,3,4):
  rng=random.Random(9000+channels+w)
  raw=bytes(rng.randrange(256) for _ in range(w*h*channels));im=Image.frombytes({1:'L',3:'RGB',4:'RGBA'}[channels],(w,h),raw)
  stream=io.BytesIO();im.save(stream,format='PNG')
  rows.append(dict(name=f'{w}-{channels}',width=w,height=h,channels=channels,input=base64.b64encode(raw).decode(),output=base64.b64encode(stream.getvalue()).decode()))
(out/'encode.json').write_text(json.dumps(rows,separators=(',',':'))+'\n')
