"""Derive portable T06 oracles from verified T02 source; output must not exist."""
import argparse, hashlib, json, struct, sys
from pathlib import Path
p=argparse.ArgumentParser(description=__doc__)
p.add_argument('--source-root',type=Path,required=True);p.add_argument('--output',type=Path,required=True)
a=p.parse_args();root=a.source_root.resolve();base=root/'tests/fixtures/go-server-migration'
m=json.loads((base/'manifest.json').read_text())
for name,sha in m['source']['files'].items():
 if name=='cyanotype.py' or name.startswith('cyanotype_studio/'):
  assert hashlib.sha256((root/name).read_bytes()).hexdigest()==sha,name
for name,meta in m['artifacts'].items():assert hashlib.sha256((base/name).read_bytes()).hexdigest()==meta['sha256'],name
sys.path.insert(0,str(root));sys.dont_write_bytecode=True
from PIL import Image
from cyanotype_studio.effects.plugins.posterize import Posterize
from cyanotype_studio.effects.plugins.dither import Dither
from cyanotype_studio.pipeline_contract import RenderContext,RasterFrame
out=a.output;out.mkdir(parents=True,exist_ok=False);cases=[]
def wire(op,pixels,support,params,c,padding=0,response=False,cell=1):
 w,h=pixels.size;stride=w+padding;support_stride=stride if support else 0
 def padded(im):
  if im is None:return b''
  raw=im.tobytes();return b''.join(raw[y*w:(y+1)*w]+bytes([79])*padding for y in range(h))
 image,mask=padded(pixels),padded(support)
 b=bytearray(112)
 fmt=2 if op==1 else (4 if response else 3)
 struct.pack_into('<14I',b,0,0x31584649,1,112,int(response),op,1,fmt,w,h,stride,support_stride,len(image),len(mask),len(params))
 struct.pack_into('<Qii3d4I',b,56,c.seed,c.originPx[0],c.originPx[1],c.dpi,c.widthMm,c.heightMm,c.channel if isinstance(c.channel,int) else 7,1,0,cell if response else 0)
 return bytes(b)+struct.pack('<'+'d'*len(params),*params)+image+mask
def emit(name,op,image,support,params,c,expected=None,padding=0,source='derived frozen source'):
 plugin=Posterize() if op==1 else Dither();kwargs={'levels':int(params[0])} if op==1 else {'grainMm':params[0],'algorithm':'floyd-steinberg'}
 frame=RasterFrame(image,'gray-positive8' if op==1 else 'transmission8',support)
 if expected is None:expected=(plugin.apply(frame,kwargs,c) if op==1 else plugin.render(frame,{},kwargs,c)).pixels
 cell=1 if op==1 else plugin.plan(kwargs,c)['effectiveParams']['cellPx']
 req,res=wire(op,image,support,params,c,padding),wire(op,expected,support,params,c,padding,True,cell)
 for suffix,data in [('request',req),('response',res)]: (out/(name+'.'+suffix+'.bin')).write_bytes(data)
 cases.append({'name':name,'request':name+'.request.bin','response':name+'.response.bin','requestSHA256':hashlib.sha256(req).hexdigest(),'responseSHA256':hashlib.sha256(res).hexdigest(),'source':source})
for case in json.loads((base/'golden/kernels.json').read_text()):
 name=case['instance']['plugin']
 if name not in ('studio.posterize','studio.dither'):continue
 op=1 if name.endswith('posterize') else 2;c=case['context'];ctx=RenderContext(c['widthPx'],c['heightPx'],c['dpi'],c['widthMm'],c['heightMm'],tuple(c['originPx']),c['channel'],tuple(c['durations']),lambda:False,c['seed'])
 image=Image.open(base/'golden'/case['input']['fixture']).copy();support=Image.open(base/'golden'/case['support']['fixture']).copy() if case.get('support') else None
 expected=Image.open(base/'golden'/case['outputs'][0]['fixture']).copy()
 emit('frozen-'+name.split('.')[1],op,image,support,[case['instance']['params']['levels' if op==1 else 'grainMm']],ctx,expected,source='T02 golden/kernels.json '+name)
for levels in range(2,17):
 image=Image.frombytes('L',(256,1),bytes(range(256)));ctx=RenderContext(256,1,300,256*25.4/300,25.4/300,(-13,29),7,(60,),lambda:False,2**64-1)
 emit('posterize-'+str(levels),1,image,None,[levels],ctx,padding=3)
for seed in (0,137,2**64-1):
 for grain in (.05,.15,.254):
  w,h=13,9;image=Image.frombytes('L',(w,h),bytes((x*37+y*23)%256 for y in range(h) for x in range(w)))
  support=Image.frombytes('L',(w,h),bytes(0 if x in (3,4,5) or (x+y)%7==0 else 255 for y in range(h) for x in range(w)))
  ctx=RenderContext(w,h,300,w*25.4/300,h*25.4/300,(0,0),7,(60,),lambda:False,seed)
  emit('diffuse-'+str(seed)+'-'+str(grain),2,image,support,[grain],ctx,padding=2)
(out/'vectors.json').write_text(json.dumps({'baseline':m['source']['commit'],'cases':cases},indent=2)+'\n')
print('Captured',len(cases),'portable exact vectors')
