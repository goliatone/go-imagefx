import {encode,decode,plan,ImageFXError} from './codec.mjs';
import {artifactIdentity,artifactWireLimit} from './artifact.mjs';
export {encode,decode,plan,ImageFXError};
// Only modules returned by this SDK's verification flow can be reused.
const verifiedModules=new WeakMap();
// One active job; UI priority queues belong to the consumer. A new worker per
// call gives fresh state and hard cancellation even while synchronous WASM runs.
export class ImageFX {
 constructor(artifact,{workerURL=new URL('./worker.mjs',import.meta.url),timeoutMs=10000,maxWorkingBytes=2*1024**3,module}={}){
  if(!Number.isFinite(timeoutMs)||timeoutMs<=0||!Number.isSafeInteger(maxWorkingBytes)||maxWorkingBytes<1)throw new ImageFXError('invalid','worker limits');
  this.module=module;this.artifact={...artifact,url:new URL(artifact.url,globalThis.location.href).href};this.workerURL=workerURL;this.timeoutMs=timeoutMs;this.maxWorkingBytes=maxWorkingBytes;this.active=null;this.closed=false;
 }
 async run(request,options={}){if(options.signal?.aborted)throw new ImageFXError('cancelled','request cancelled');if(this.active)throw new ImageFXError('busy','worker already active');if(this.closed)throw new ImageFXError('closed','worker closed');plan(request,this.maxWorkingBytes);return decode(await this.runBinary(encode(request),options));}
 runBinary(input,{signal,onExecuting}={}){
  if(this.closed)return Promise.reject(new ImageFXError('closed','worker closed'));
  if(this.active)return Promise.reject(new ImageFXError('busy','worker already active'));
  if(signal?.aborted)return Promise.reject(new ImageFXError('cancelled','request cancelled'));
  if(!(input instanceof ArrayBuffer)||input.byteLength>artifactWireLimit(this.artifact.abi)||7*input.byteLength+1048576>this.maxWorkingBytes)return Promise.reject(new ImageFXError('budget','worker byte budget'));
  if(this.artifact.abi==='imagefx-preview-v1' && (64<<20)+7*input.byteLength+1048576>this.maxWorkingBytes)return Promise.reject(new ImageFXError('budget','preview aggregate byte budget'));
  if(this.artifact.abi!=='imagefx-preview-v1'){
  let request;try{request=decode(input,false);}catch(error){return Promise.reject(error);}
  try{const p=plan(request,this.maxWorkingBytes);if(p.guestBytes>this.artifact.memoryBytes)throw new ImageFXError('budget','guest bytes');}catch(error){return Promise.reject(error);}
  }
  const artifact=this.artifact,identity=artifactIdentity(artifact);
  const verified=verifiedModules.get(this.module)===identity?{identity,module:this.module}:undefined;
  return new Promise((resolve,reject)=>{
   const worker=new Worker(this.workerURL,{type:'module'});let timer,settled=false;
   const finish=(error,result)=>{if(settled)return;settled=true;clearTimeout(timer);signal?.removeEventListener('abort',abort);worker.terminate();this.active=null;error?reject(error):resolve(result);};
   const abort=()=>finish(new ImageFXError('cancelled','request cancelled'));
   this.active={cancel:abort};signal?.addEventListener('abort',abort,{once:true});
   timer=setTimeout(()=>finish(new ImageFXError('timeout','worker deadline exceeded')),this.timeoutMs);
   worker.onerror=event=>finish(new ImageFXError('execution',event.message));
   worker.onmessage=({data})=>{
    if(data.type==='executing'){try{onExecuting?.();}catch(error){finish(error);}return;}
    if(!data.ok){finish(new ImageFXError(data.error.code,data.error.message));return;}
    const {verified:result}=data;
    if(result?.identity!==identity||!(result.module instanceof WebAssembly.Module)){
     finish(new ImageFXError('artifact','worker artifact identity mismatch'));return;
    }
    verifiedModules.set(result.module,identity);
    this.module=result.module;
    finish(null,data.output);
   };
   const owned=input.slice(0);worker.postMessage({artifact,input:owned,verified},[owned]);
  });
 }
 close(){this.closed=true;this.active?.cancel();}
}
