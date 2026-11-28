"""Generate additional T08 raster oracles; never rewrites the frozen T02 fixtures."""
import base64, json, math, sys
from pathlib import Path
import PIL
from PIL import Image
assert PIL.__version__ == '13.0.0', PIL.__version__
rows=[]
for channels in (1,4):
 for w,h in ((17,13),(61,47)):
  data=bytes((i*73+i//13*17)%256 for i in range(w*h*channels))
  im=Image.frombytes('L' if channels==1 else 'RGBA',(w,h),data)
  for ow,oh in ((9,7),(31,23),(w,h)):
   for f in range(6):
    out=im.resize((ow,oh),f)
    rows.append(dict(name=f'resize-{channels}-{w}-{ow}-{f}',width=w,height=h,channels=channels,input=base64.b64encode(data).decode(),ow=ow,oh=oh,filter=f,output=base64.b64encode(out.tobytes()).decode()))
  for angle in (-31,0,12.3,45):
   c,s=math.cos(math.radians(angle)),math.sin(math.radians(angle))
   ow,oh=math.ceil(abs(c)*w+abs(s)*h),math.ceil(abs(s)*w+abs(c)*h)
   a=(c,s,w/2-c*ow/2-s*oh/2,-s,c,h/2+s*ow/2-c*oh/2)
   for f in (0,2,3):
    work=im.convert('RGBa') if channels==4 and f else im
    out=work.transform((ow,oh),Image.Transform.AFFINE,a,f)
    if channels==4 and f:out=out.convert('RGBA')
    rows.append(dict(name=f'affine-{channels}-{w}-{angle}-{f}',width=w,height=h,channels=channels,input=base64.b64encode(data).decode(),ow=ow,oh=oh,filter=f,matrix=a,output=base64.b64encode(out.tobytes()).decode()))
Path(sys.argv[1]).write_text(json.dumps(rows,separators=(',',':'))+'\n')
