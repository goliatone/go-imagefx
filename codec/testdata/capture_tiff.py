"""Extend capture.py output with TIFF modes/layouts and explicit legacy defects."""
import sys,json,base64,hashlib,subprocess
from pathlib import Path
root=Path(__file__).resolve().parents[4]
manifest=json.loads((root/'tests/fixtures/go-server-migration/manifest.json').read_text())
for name,sha in manifest['source']['files'].items():
 if name=='cyanotype.py' or name.startswith('cyanotype_studio/'):assert hashlib.sha256((root/name).read_bytes()).hexdigest()==sha,name
sys.path.insert(0,str(root));sys.dont_write_bytecode=True
from cyanotype import load_rgba
from PIL import Image,ImageCms
import numpy as np,cv2
out=Path(sys.argv[1]);rows=json.loads((out/'vectors.json').read_text());rows=[r for r in rows if not r['name'].startswith('tiff-') and r['name']!='profile-lab.tiff']
def record(p):
 im,_=load_rgba(p);rows.append(dict(name=p.name,width=im.width,height=im.height,pixels=base64.b64encode(im.tobytes()).decode(),sha256=hashlib.sha256(p.read_bytes()).hexdigest()))
im=Image.open(out/'mode-RGBA.tiff')
for orientation in range(1,9):
 p=out/f'tiff-orientation-{orientation}.tiff';exif=Image.Exif();exif[274]=orientation;im.save(p,exif=exif);record(p)
for mode in ('RGB','RGBA','L','P','1'):
 for compression in ('tiff_lzw','tiff_adobe_deflate','packbits'):
  p=out/f'tiff-{mode}-{compression}.tiff';im.convert(mode).save(p,compression=compression);record(p)
 for layout,args in [('tiled',['-t','-w','16','-l','16']),('planar',['-p','separate'])]:
  if layout=='planar' and mode not in ('RGB','RGBA'):continue
  src=out/f'tiff-{mode}-tiff_lzw.tiff';p=out/f'tiff-{mode}-{layout}.tiff';subprocess.run(['/opt/homebrew/opt/libtiff/bin/tiffcp',*args,str(src),str(p)],check=True,capture_output=True);record(p)
for mode in ('L','RGB'):
 a=np.arange(33*19*(1 if mode=='L' else 3),dtype=np.uint16).reshape((19,33) if mode=='L' else(19,33,3))*17
 p=out/f'tiff-{mode}-16.tiff';cv2.imwrite(str(p),a);record(p)
# Generated LAB profile exercises its mode-specific Little CMS pixel packing.
profile=ImageCms.ImageCmsProfile(ImageCms.createProfile('LAB')).tobytes();lab=ImageCms.profileToProfile(im.convert('RGB'),ImageCms.createProfile('sRGB'),ImageCms.createProfile('LAB'),outputMode='LAB');p=out/'profile-lab.tiff';lab.save(p,icc_profile=profile);record(p)
p=out/'tiff-RGB-jpeg.tiff';im.convert('RGB').save(p,compression='jpeg');record(p)
(out/'vectors.json').write_text(json.dumps(rows,separators=(',',':'))+'\n')

from pathlib import Path
import json,base64,hashlib
from PIL import Image
p=out;rows=json.loads((p/'vectors.json').read_text());source=Image.open(p/'mode-RGBA.tiff');legacy=[]
for row in rows:
 if row['name'] in [f'tiff-orientation-{i}.tiff' for i in range(5,9)]:
  orientation=int(row['name'].split('-')[2].split('.')[0]);correct=source.transpose({5:Image.Transpose.TRANSPOSE,6:Image.Transpose.ROTATE_270,7:Image.Transpose.TRANSVERSE,8:Image.Transpose.ROTATE_90}[orientation]);legacy.append(dict(name=row['name'],legacySize=[row['width'],row['height']],legacyPixelSHA256=hashlib.sha256(base64.b64decode(row['pixels'])).hexdigest(),expectedSize=list(correct.size),expectedPixelSHA256=hashlib.sha256(correct.tobytes()).hexdigest(),reason='Pillow 13 raw RGBA TIFF mmap path misinterprets EXIF-swapped dimensions; explicit source-coordinate transpose is the orientation contract. This supplemental input is not a T02 frozen artifact.'))
  row['width'],row['height']=correct.size;row['pixels']=base64.b64encode(correct.tobytes()).decode();row['oracle']='explicit source-coordinate transpose; see legacy-tiff.json'
(p/'vectors.json').write_text(json.dumps(rows,separators=(',',':'))+'\n');(p/'legacy-tiff.json').write_text(json.dumps(legacy,indent=2)+'\n')
