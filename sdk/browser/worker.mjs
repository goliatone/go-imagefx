import {ImageFXError,validateResponse} from './codec.mjs';
import {artifactIdentity,artifactWireLimit} from './artifact.mjs';
self.onmessage=async({data})=>{
 try {
  const {artifact,input}=data;
  const maxWire=artifactWireLimit(artifact.abi);
  if(!(input instanceof ArrayBuffer)||input.byteLength>maxWire)throw new ImageFXError('budget','input bytes');
  if(!['imagefx-binary-v1','imagefx-binary-v2','imagefx-preview-v1'].includes(artifact.abi)||artifact.engineABI!=='extension-bytes-v1'||artifact.entryPoint!=='process'||artifact.memoryBytes!==536870912||!Number.isSafeInteger(artifact.bytes)||artifact.bytes<8||artifact.bytes>8*1024*1024||!/^[a-f0-9]{64}$/.test(artifact.sha256))throw new ImageFXError('invalid','artifact manifest');
  const identity=artifactIdentity(artifact),cached=data.verified;
  let module=cached?.identity===identity&&cached.module instanceof WebAssembly.Module?cached.module:undefined;
  if(!module){
  const response=await fetch(artifact.url);if(!response.ok)throw new ImageFXError('artifact','artifact fetch failed');
  // Read incrementally so an invalid server cannot force an unbounded buffer.
  const reader=response.body.getReader(),chunks=[];let size=0;
  while(true){const {value,done}=await reader.read();if(done)break;size+=value.byteLength;if(size>artifact.bytes){await reader.cancel();throw new ImageFXError('budget','artifact bytes');}chunks.push(value);}
  if(size!==artifact.bytes)throw new ImageFXError('artifact','artifact length mismatch');
  const source=new Uint8Array(size);let at=0;for(const chunk of chunks){source.set(chunk,at);at+=chunk.length;}
  const hash=Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',source)),v=>v.toString(16).padStart(2,'0')).join('');if(hash!==artifact.sha256)throw new ImageFXError('artifact','artifact digest mismatch');
  module=await WebAssembly.compile(source);}
  if(WebAssembly.Module.imports(module).length!==0)throw new ImageFXError('denied','guest imports');
  const instance=await WebAssembly.instantiate(module,{}),e=instance.exports;
  if(!(e.memory instanceof WebAssembly.Memory)||typeof e.alloc!=='function'||typeof e.process!=='function')throw new ImageFXError('invalid','guest exports');
  if(artifact.abi==='imagefx-preview-v1'){if(typeof e._initialize!=='function')throw new ImageFXError('invalid','preview initialization');e._initialize();}
  const ptr=e.alloc(input.byteLength)>>>0;if(!ptr||ptr+input.byteLength>e.memory.buffer.byteLength)throw new ImageFXError('invalid','input range');
  new Uint8Array(e.memory.buffer,ptr,input.byteLength).set(new Uint8Array(input));
  self.postMessage({type:'executing'});
  const packed=e.process(ptr,input.byteLength);if(typeof packed!=='bigint')throw new ImageFXError('invalid','output pointer');
  const start=Number(BigInt.asUintN(64,packed)>>32n),length=Number(packed&0xffffffffn);
  if(length>maxWire||start+length>e.memory.buffer.byteLength||e.memory.buffer.byteLength>artifact.memoryBytes)throw new ImageFXError('budget','output range');
  const output=e.memory.buffer.slice(start,start+length);
  if(artifact.abi==='imagefx-preview-v1'){
   const r=JSON.parse(new TextDecoder().decode(output));
   const hash=Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',input)),v=>v.toString(16).padStart(2,'0')).join('');
   if(r.Version!==1||r.Identity!==hash||r.Error)throw new ImageFXError('invalid',r.Error||'preview identity');
  }else validateResponse(input,output);
  self.postMessage({ok:true,output,verified:{identity,module}},[output]);
 }catch(error){self.postMessage({ok:false,error:{code:error.code??'execution',message:error.message??String(error)}});}
};
