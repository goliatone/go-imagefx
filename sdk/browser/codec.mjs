// Versioned little-endian pixels; no canvas decoding or JSON/base64 raster data.
import {operations} from './operations.mjs';
export const HEADER=112, MAX_PIXELS=40_000_000, MAX_BUFFER=256*1024*1024;
export const MAX_WIRE=MAX_BUFFER+128+256;
export class ImageFXError extends Error {constructor(code,message){super(message);this.name='ImageFXError';this.code=code;}}
const parameter=(key,reason)=>{
 const error=new ImageFXError('invalid','parameter '+key+': '+reason);
 error.field=key; throw error;
};
const fail=(code,message)=>{throw new ImageFXError(code,message);};
const integer=(n,min,max)=>Number.isSafeInteger(n)&&n>=min&&n<=max;
const finitePositive=n=>typeof n==='number'&&Number.isFinite(n)&&n>0;
const header=c=>[c.originX??0,c.originY??0].some(v=>v< -2147483648||v>2147483647)?128:112;
const even=n=>{const f=Math.floor(n),r=n-f;return r===.5?f+(f%2):Math.round(n);};
function frameCheck(f){
 const {width,height,stride,format,pixels,support=new Uint8Array(),supportStride=0}=f;
 const channels=format===1?4:([2,3,4].includes(format)?1:0);
 if(!channels||!integer(width,1,MAX_PIXELS)||!integer(height,1,MAX_PIXELS)||!integer(stride,width*channels,MAX_BUFFER))fail('invalid','raster shape');
 if(width*height>MAX_PIXELS||pixels.byteLength+support.byteLength>MAX_BUFFER)fail('budget','raster bytes');
 if(!(pixels instanceof Uint8Array)||!(support instanceof Uint8Array)||pixels.byteLength!==stride*height)fail('invalid','raster length');
 if(support.length ? !integer(supportStride,width,MAX_BUFFER)||support.length!==supportStride*height : supportStride!==0)fail('invalid','support shape');
 if(format===4)for(let y=0;y<height;y++)for(let x=0;x<width;x++)if(![0,255].includes(pixels[y*stride+x]))fail('invalid','binary transmission');
}
export function plan(request,maxWorkingBytes=2*1024**3){
 const {operation,frame:f,context:c}=request;frameCheck(f);
 const d=operations.find(d=>d.ID===operation.id&&d.Version===operation.version);if(!d)fail('unsupported','operation');
 const v=operation.parameters;if(f.format!==d.Input||!Array.isArray(v)||v.length!==d.Parameters.length)fail('invalid','operation input');
 for(let i=0;i<v.length;i++){const p=d.Parameters[i],n=v[i];if(typeof n!=='number'||!Number.isFinite(n)||n<p.Min||n>p.Max||(p.Integer&&!Number.isInteger(n)))parameter(p.Name,'value outside descriptor bounds');}
 const {dpi,widthMM,heightMM,originX=0,originY=0,seed=0n,channel=0,pass=0}=c;
 if(![dpi,widthMM,heightMM].every(finitePositive)||dpi>9600||!integer(originX,-Number.MAX_SAFE_INTEGER,Number.MAX_SAFE_INTEGER)||!integer(originY,-Number.MAX_SAFE_INTEGER,Number.MAX_SAFE_INTEGER)||!integer(channel,0,0xffffffff)||!integer(pass,0,0xffffffff)||typeof seed!=='bigint'||seed<0n||seed>0xffffffffffffffffn)fail('invalid','physical context');
 const id=operation.id;let cellPx=1,scratch=0;
 if(([2,8,11,12,17,18,19].includes(id)||(id===1&&operation.version>=3))&&(originX!==0||originY!==0))fail('invalid','full-frame origin required');
 if(id===3&&v[0]>=v[2]||id===4&&(v[2]>v[1]||v[1]>v[0])||id===13&&v[4]>v[3]/2||id===14&&v[1]>v[4]/2)fail('invalid','parameter relationship');
 if([2,8].includes(id)){cellPx=Math.max(1,Math.floor(v[0]*dpi/25.4+.5));scratch+=Math.ceil(f.width/cellPx)*36;}
 if(id===22&&v[0]+v[1]+v[2]===0)parameter('red','positive mixer weight required');
 if(id===9&&operation.version>=2&&operation.version<=6){
  if(originX!==0||originY!==0)fail('invalid','full-frame origin required');
  if(v[13]<=0||v[12]+v[13]>1+1e-12)parameter('phaseWeight','invalid exposure interval');
  if(operation.version===6&&v[19]!==Math.round(v[19]*100)/100)parameter('densityContrast','Use whole percentage points.');
  const [mode,shape]=v, floor=mode===2?2:1;
  const m=Math.max(floor,Math.ceil(v[5]*dpi/25.4)),gap=Math.max(floor,Math.ceil(v[6]*dpi/25.4));
  const envelope=[m,2*m,m,Math.ceil(m*Math.SQRT2),3*m,m][shape];
  scratch=f.width*f.height*3+f.width*32+256*1024;
  if(mode===1){
   cellPx=Math.floor(v[4]*dpi/25.4+.5);
   if(cellPx<envelope||cellPx<gap)parameter('markMm','stamp too small');
  }else{
   const raw=dpi/v[3];cellPx=even(raw);
   if(raw<4||raw>256||cellPx<envelope+gap)parameter('lpi','screen period');
   if(shape===5){
    if(m+gap>=cellPx)parameter('lpi','no growth interval');
   }else{
    const distance=(x,y)=>[x*x+y*y,x*x+4*y*y,Math.max(x*x,y*y),(x+y)**2,Math.max(x*x,y*y,9*Math.min(x*x,y*y))][shape];
    const edge=cellPx-gap,high=distance(edge,edge);
    let first=0,last=0;
    for(let y=0;y<cellPx;y++)for(let x=0;x<cellPx;x++){
     const d=distance(Math.abs(2*x+1-cellPx),Math.abs(2*y+1-cellPx));
     if(d<=envelope**2)first++;
     if(d<high)last++;
    }
    if(shape===2)last=cellPx*cellPx-gap*gap;
    if(Math.max(1,first)>=Math.min(cellPx*cellPx-1,last))parameter('lpi','no growth interval');
   }
   scratch+=cellPx*cellPx*64;
  }
 }else if([9,10].includes(id)){
  const continuous=id===10&&v[2]===0,lpi=id===9?v[0]:v[1];if(!continuous){if(dpi/lpi<4||dpi/lpi>256)fail('invalid','screen cells');cellPx=even(dpi/lpi);}
  if(id===9&&v[2]<=0)fail('invalid','phase weight');scratch=f.pixels.byteLength*3+cellPx*cellPx*24;
  if(id===10&&!continuous&&v[0]!==0){const a=v[0]*Math.PI/180,co=Math.cos(a),si=Math.sin(a),w=f.width,h=f.height;const rw=Math.ceil(Math.abs(w*co)+Math.abs(h*si))+2,rh=Math.ceil(Math.abs(h*co)+Math.abs(w*si))+2,ww=Math.ceil(Math.abs(rw*co)+Math.abs(rh*si))+2,hh=Math.ceil(Math.abs(rh*co)+Math.abs(rw*si))+2;if(rw*rh+ww*hh>200_000_000)fail('budget','screen expansion');scratch+=2*rw*rh+ww*hh;}
 }
 if([11,12].includes(id))scratch=f.pixels.byteLength+f.width*32;
 if(id===16)scratch=f.pixels.byteLength;
 if(id===17)scratch=f.pixels.byteLength+f.width*64;
 if([18,19].includes(id))scratch=f.pixels.byteLength+f.width*f.height+f.width*96;
 if([20,21].includes(id)){const size=v[id===20?1:2];if([size*f.width/widthMM,size*f.height/heightMM].some(n=>!Number.isFinite(n)||n>36_000_000))fail('budget','texture scale');}
 const wireBytes=header(c)+v.length*8+f.pixels.byteLength+(f.support?.byteLength??0),guestBytes=wireBytes+scratch+1048576,workingBytes=7*wireBytes+scratch+1048576;
 if(workingBytes>maxWorkingBytes)fail('budget','working bytes');return {descriptor:d,cellPx,wireBytes,guestBytes,workingBytes};
}
export function encode(request) {
 const p=plan(request),{operation,frame,context:c}=request;
 const {width,height,stride,format,pixels,support=new Uint8Array(),supportStride=0}=frame;
 const {dpi,widthMM,heightMM,originX=0,originY=0,seed=0n,channel=0,pass=0}=c;
 const h=header(c),buffer=new ArrayBuffer(p.wireBytes),view=new DataView(buffer),bytes=new Uint8Array(buffer);
 [0x31584649,h===128?2:1,h,0,operation.id,operation.version,format,width,height,stride,supportStride,pixels.length,support.length,operation.parameters.length].forEach((v,i)=>view.setUint32(i*4,v,true));
 view.setBigUint64(56,seed,true);
 if(h===128){view.setBigInt64(112,BigInt(originX),true);view.setBigInt64(120,BigInt(originY),true);}else{view.setInt32(64,originX,true);view.setInt32(68,originY,true);}
 [dpi,widthMM,heightMM].forEach((v,i)=>view.setFloat64(72+i*8,v,true));view.setUint32(96,channel,true);view.setUint32(100,pass,true);
 let at=h;for(const v of operation.parameters){view.setFloat64(at,v,true);at+=8;}bytes.set(pixels,at);bytes.set(support,at+pixels.length);return buffer;
}
export function decode(buffer,response=true) {
 if(!(buffer instanceof ArrayBuffer)||buffer.byteLength<HEADER||buffer.byteLength>MAX_WIRE)fail('invalid','wire length');
 const v=new DataView(buffer),u=o=>v.getUint32(o,true),h=u(8);
 if(u(0)!==0x31584649||!((u(4)===1&&h===112)||(u(4)===2&&h===128))||buffer.byteLength<h||u(12)!==Number(response))fail('invalid','wire header');
 if(response&&u(104)!==0)fail(({1:'invalid',2:'unsupported',3:'budget'})[u(104)]??'invalid','guest refused request');
 if(!response&&(u(104)!==0||u(108)!==0)||h===128&&(u(64)!==0||u(68)!==0))fail('invalid','request flags');
 if(u(52)>32||h+8*u(52)+u(44)+u(48)!==buffer.byteLength)fail('invalid','wire lengths');
 let at=h;const parameters=[];for(let i=0;i<u(52);i++){parameters.push(v.getFloat64(at,true));at+=8;}
 const result={operation:{id:u(16),version:u(20),parameters},frame:{format:u(24),width:u(28),height:u(32),stride:u(36),supportStride:u(40),pixels:new Uint8Array(buffer,at,u(44)),support:new Uint8Array(buffer,at+u(44),u(48))},context:{seed:v.getBigUint64(56,true),originX:h===128?Number(v.getBigInt64(112,true)):v.getInt32(64,true),originY:h===128?Number(v.getBigInt64(120,true)):v.getInt32(68,true),dpi:v.getFloat64(72,true),widthMM:v.getFloat64(80,true),heightMM:v.getFloat64(88,true),channel:u(96),pass:u(100)},cellPx:u(108)};
 frameCheck(result.frame);result.effectiveGrainMM=[2,8].includes(result.operation.id)?result.cellPx*25.4/result.context.dpi:0;return result;
}
export function validateResponse(input,output) {
 const a=decode(input,false),b=decode(output,true),x=a.frame,y=b.frame,p=plan(a);
 const same=(left,right)=>left.length===right.length&&left.every((v,i)=>v===right[i]);
 if(b.operation.id!==a.operation.id||b.operation.version!==a.operation.version||!same(a.operation.parameters,b.operation.parameters)||Object.keys(a.context).some(k=>a.context[k]!==b.context[k])||y.format!==p.descriptor.Output||x.width!==y.width||x.height!==y.height||x.stride!==y.stride||x.supportStride!==y.supportStride||!same(x.support,y.support)||b.cellPx!==p.cellPx)fail('invalid','response identity/shape/support');
 const rowBytes=x.width*(x.format===1||y.format===1?4:1);
 if(rowBytes<x.stride)for(let row=0;row<x.height;row++){
  const start=row*x.stride+rowBytes,end=(row+1)*x.stride;
  if(!same(x.pixels.subarray(start,end),y.pixels.subarray(start,end)))fail('invalid','pixel row padding changed');
 }
 if(x.format===1)for(let row=0;row<x.height;row++)for(let col=0;col<x.width;col++)if(x.pixels[row*x.stride+4*col+3]!==y.pixels[row*y.stride+4*col+3])fail('invalid','source alpha changed');
 return b;
}
