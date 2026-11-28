"""Capture T07 portable vectors from hash-verified T02 Python source; never updates T02."""
import argparse,hashlib,json,struct,sys,math,random
from pathlib import Path
from dataclasses import replace
p=argparse.ArgumentParser(description=__doc__);p.add_argument('--source-root',type=Path,required=True);p.add_argument('--output',type=Path,required=True);a=p.parse_args();root=a.source_root.resolve();base=root/'tests/fixtures/go-server-migration';m=json.loads((base/'manifest.json').read_text())
for name,sha in m['source']['files'].items():
 if name=='cyanotype.py' or name.startswith('cyanotype_studio/'):assert hashlib.sha256((root/name).read_bytes()).hexdigest()==sha,name
for name,meta in m['artifacts'].items():assert hashlib.sha256((base/name).read_bytes()).hexdigest()==meta['sha256'],name
sys.path.insert(0,str(root));sys.dont_write_bytecode=True
from PIL import Image
from cyanotype_studio.pipeline_service import runtime
from cyanotype_studio.pipeline_contract import RenderContext,RasterFrame
ids=dict(posterize=1,dither=2,levels=3,curves=4,solarize=5,threshold=6,photographic=7,halftone=9,**{'cumulative-halftone':9,'color-screen':10,'adaptive-threshold':11,'photocopy':12,'hatch':13,'stipple':14,'palette':15,'smoothing':16,'speckle-cleanup':17,'contour':18,'woodcut':19,'grain':20,'distress':21})
formats={'rgba-srgb8':1,'gray-positive8':2,'transmission8':3,'transmission1':4};cases=[];out=a.output;out.mkdir(parents=True,exist_ok=False)
def emit(name,d,instance,image,support,c,outputs=None,films=None):
 plugin,_=runtime().registry.resolve(instance);params=plugin.validate(instance['params']);films=films or (plugin.plan(params,c)['films'] if d['kind']=='treatment' else [{}]);op=ids[d['id'].split('.')[1]];args=[]
 for k in sorted(params):
  v=params[k];spec=d['parameters'][k]
  if k=='algorithm':
   if v=='bayer-4':op=8
   continue
  if spec['type']=='color':v=int(v[1:],16)
  elif spec['type']=='enum':v=spec['options'].index(v)
  args.append(float(v))
 if d['id']=='studio.color-screen':cell=1 if params['pattern']=='continuous' else round(c.dpi/params['lpi'])
 elif 'lpi' in params:cell=round(c.dpi/params['lpi'])
 elif d['id']=='studio.dither':cell=max(1,math.floor(params['grainMm']*c.dpi/25.4+.5))
 else:cell=1
 def wire(pixels,fmt,parameters,response):
  w,h=pixels.size;channels=4 if pixels.mode=='RGBA' else 1;pad=3;stride=w*channels+pad;ss=w+pad if support else 0
  raw=pixels.tobytes();b=b''.join(raw[y*w*channels:(y+1)*w*channels]+b'O'*pad for y in range(h));mask=b''.join(support.tobytes()[y*w:(y+1)*w]+b'O'*pad for y in range(h)) if support else b''
  extended=any(n < -2147483648 or n > 2147483647 for n in c.originPx);header=bytearray(128 if extended else 112);struct.pack_into('<14I',header,0,0x31584649,2 if extended else 1,len(header),int(response),op,1,fmt,w,h,stride,ss,len(b),len(mask),len(parameters));struct.pack_into('<Qii3d4I',header,56,c.seed,0 if extended else c.originPx[0],0 if extended else c.originPx[1],c.dpi,c.widthMm,c.heightMm,7,1,0,cell if response else 0)
  if extended:struct.pack_into('<qq',header,112,*c.originPx)
  return bytes(header)+struct.pack('<'+'d'*len(parameters),*parameters)+b+mask
 for i,film in enumerate(films):
  values=args+([film['phaseStart'],film['seconds']/sum(c.durations)] if op==9 else [])
  expected=outputs[i] if outputs else (plugin.render(RasterFrame(image,d['input'],support),film,params,c).pixels if d['kind']=='treatment' else plugin.apply(RasterFrame(image,d['input'],support),params,c).pixels)
  key=name+('-'+str(i) if len(films)>1 else '');req,res=wire(image,formats[d['input']],values,False),wire(expected,formats[d['output']],values,True)
  for kind,data in [('request',req),('response',res)]:(out/(key+'.'+kind+'.bin')).write_bytes(data)
  cases.append(dict(name=key,plugin=d['id'],request=key+'.request.bin',response=key+'.response.bin',requestSHA256=hashlib.sha256(req).hexdigest(),responseSHA256=hashlib.sha256(res).hexdigest(),instance=json.loads(json.dumps(instance)),context=dict(dpi=c.dpi,widthMm=c.widthMm,heightMm=c.heightMm,origin=list(c.originPx),seed=c.seed,durations=c.durations),film=film))
catalog=runtime().catalog()['plugins'];by={d['id']:d for d in catalog}
for v in json.loads((base/'golden/kernels.json').read_text()):
 d=by[v['instance']['plugin']];c=v['context'];ctx=RenderContext(c['widthPx'],c['heightPx'],c['dpi'],c['widthMm'],c['heightMm'],tuple(c['originPx']),c['channel'],tuple(c['durations']),lambda:False,c['seed']);im=lambda v:Image.open(base/'golden'/v['fixture']).copy()
 emit('frozen-'+d['id'].split('.')[1],d,v['instance'],im(v['input']),im(v['support']),ctx,[im(o) for o in v['outputs']],v.get('plan',{}).get('films'))
# Deterministic non-default/family vectors, odd dimensions, hidden RGB and partial alpha.
rng=random.Random(7331)
for d in catalog:
 key=d['id'].split('.')[1];defaults={k:s['default'] for k,s in d['parameters'].items()};variants=[defaults]
 for k,s in d['parameters'].items():
  choices=s.get('options',[False,True] if s['type']=='boolean' else ([s['min'],s['max']] if 'min' in s else ['#1f4387']))
  for value in choices:variants.append({**defaults,k:value})
 if key=='color-screen':variants += [dict(angle=v,lpi=20,pattern=p) for v in [45,90,135,23.7] for p in ['dots','lines']]
 if key=='levels':variants+=[dict(black=13,white=219,gamma=1.7)]
 if key=='curves':variants+=[dict(shadows=17,midtones=113,highlights=231)]
 if key=='solarize':variants += [dict(threshold=0,strength=v) for v in [.1,.3,.5,.7,.9]]
 for j,params in enumerate(variants):
  instance=dict(instanceId='vector',plugin=d['id'],schemaVersion=d['schemaVersion'],implementationVersion=d['implementationVersion'],params=params)
  plugin,_=runtime().registry.resolve(instance)
  try:plugin.validate(params)
  except ValueError:continue
  w,h=(127,93) if j==0 else (19,13);rgba=Image.frombytes('RGBA',(w,h),bytes(rng.randrange(256) for _ in range(w*h*4)));image=rgba if d['stage']=='image' else rgba.convert('L');support=rgba.getchannel('A') if j%2==0 else None
  ctx=RenderContext(w,h,300,w*25.4/300,h*25.4/300,(-11,17) if key in ['grain','distress','hatch','stipple'] else (0,0),'cyan' if key=='color-screen' else 'blue',(17.,41.,83.),lambda:False,137)
  emit(key+'-'+str(j),d,instance,image,support,ctx)
 if key in ['grain','distress','hatch','stipple']:
  ctx=replace(ctx,originPx=(2**53-1,-(2**53-1)))
  instance['params']=defaults
  emit(key+'-extended-origin',d,instance,image,support,ctx)
(out/'catalog-vectors.json').write_text(json.dumps(dict(baseline=m['source']['commit'],cases=cases),indent=2)+'\n');print('Captured',len(cases),'catalog vectors')
