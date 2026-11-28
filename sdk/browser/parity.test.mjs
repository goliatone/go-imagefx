// Portable test harness: supply a Playwright installation; it is not an SDK dependency.
import test from 'node:test';
import assert from 'node:assert/strict';
import {createRequire} from 'node:module';
import {readFile} from 'node:fs/promises';
import {createServer} from 'node:http';
import {fileURLToPath} from 'node:url';
import {resolve,extname} from 'node:path';
const {chromium}=createRequire(import.meta.url)(process.env.PLAYWRIGHT_MODULE??'playwright');
const root=fileURLToPath(new URL('../../',import.meta.url));
const packageRoot=resolve(root);
const types={'.mjs':'text/javascript','.json':'application/json','.wasm':'application/wasm','.bin':'application/octet-stream'};
test('same pinned artifact in actual browser workers: pixels, failures, cancellation',async()=>{
 const requests=new Map();
 const server=createServer(async(req,res)=>{try{if(req.url==='/'){res.setHeader('Content-Type','text/html');res.end('<!doctype html><title>ImageFX ABI proof</title>');return;}requests.set(req.url,(requests.get(req.url)??0)+1);const path=resolve(packageRoot,'.'+new URL(req.url,'http://test').pathname);if(!path.startsWith(packageRoot+'/'))throw Error('path');const bytes=await readFile(path);res.setHeader('Content-Type',types[extname(path)]??'application/octet-stream');res.end(bytes);}catch{res.writeHead(404);res.end();}});
 await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));
 const browser=await chromium.launch({headless:true});let workers=0;
 try{
  const page=await browser.newPage();page.on('worker',()=>workers++);await page.goto(`http://127.0.0.1:${server.address().port}/`);
  const result=await page.evaluate(async()=>{
   const {ImageFX,decode,encode}=await import('/sdk/browser/client.mjs');
   const {artifactIdentity}=await import('/sdk/browser/artifact.mjs');
   const artifact={...await(await fetch('/wasm/artifact.json')).json(),url:'/wasm/imagefx.wasm'};
   const otherDigest=(artifact.sha256[0]==='0'?'1':'0')+artifact.sha256.slice(1);
   if(artifactIdentity(artifact)===artifactIdentity({...artifact,sha256:otherDigest}))throw Error('cache identity ignored the digest');
   const {cases}=await(await fetch('/testdata/vectors.json')).json();
   const catalog=await(await fetch('/testdata/catalog/catalog-vectors.json')).json();for(const v of catalog.cases)cases.push({...v,name:'catalog/'+v.name,request:'catalog/'+v.request});const client=new ImageFX(artifact);const results=[];
   const digest=async b=>Array.from(new Uint8Array(await crypto.subtle.digest('SHA-256',b)),v=>v.toString(16).padStart(2,'0')).join('');
   for(const vector of cases){const input=await(await fetch('/testdata/'+vector.request)).arrayBuffer();const before=await digest(input);if(await digest(encode(decode(input,false)))!==before)throw Error('encoder roundtrip '+vector.name);const output=await client.runBinary(input);results.push({name:vector.name,sha:await digest(output),expected:vector.responseSHA256});if(await digest(input)!==before)throw Error('caller input changed');}
   const first=cases.find(v=>v.name==='frozen-posterize'),original=await(await fetch('/testdata/'+first.request)).arrayBuffer();const request=decode(original,false);
   if(await digest(encode(request))!==first.requestSHA256)throw Error('JS encoder differs from frozen request');
   const structured=await client.run(request);if(structured.frame.format!==2)throw Error('typed SDK result');
   const warm=new ImageFX({...artifact,url:'/wasm/imagefx.wasm?cache=warm'},{module:client.module});
   if(await digest(await warm.runBinary(original))!==first.responseSHA256)throw Error('cross-client cache reuse changed output');
   warm.close();
   const previewURL='/preview/artifact/preview.wasm';
   const previewSource=await (await fetch(previewURL)).arrayBuffer();
   const preview=new ImageFX({
    ...artifact,id:'goliatone.imagefx.preview',version:'0.1.0',abi:'imagefx-preview-v1',
    sha256:await digest(previewSource),bytes:previewSource.byteLength,url:previewURL+'?cache=next',
   },{module:client.module});
   const previewInput=new TextEncoder().encode(JSON.stringify({Version:1,Composition:{
    Operation:'tone',Image:{Format:2,Width:1,Height:1,Stride:1,Pixels:'Kg=='},Tone:{Contrast:1,Gamma:1},
   }}));
   const previewOutput=JSON.parse(new TextDecoder().decode(await preview.runBinary(previewInput.buffer)));
   if(previewOutput.Composition.Image.Pixels!=='Kg==')throw Error('changed manifest did not render with the preview artifact');
   const failures=[];
   const expect=async(code,work)=>{try{await work();throw Error('expected '+code);}catch(error){if(error.code!==code)throw error;failures.push(code);}};
   const previewLimit=8*1024*1024;
   const maxPreviewInput=new Uint8Array(previewLimit).fill(32);
   maxPreviewInput.set(previewInput);
   await preview.runBinary(maxPreviewInput.buffer);
   await expect('budget',()=>preview.runBinary(new ArrayBuffer(previewLimit+1)));
   preview.close();
   const {validateResponse}=await import('/sdk/browser/codec.mjs');
   const paddedInput=encode({...request,frame:{format:2,width:1,height:2,stride:2,pixels:Uint8Array.of(42,7,213,9)}});
   const paddedOutput=await client.runBinary(paddedInput);
   const frame=decode(paddedOutput).frame;
   if(frame.pixels[1]!==7||frame.pixels[3]!==9)throw Error('guest changed padding');
   frame.pixels[3]=0;
   await expect('invalid',()=>validateResponse(paddedInput,paddedOutput));
   let bad=original.slice(0);new DataView(bad).setUint32(16,999,true);await expect('unsupported',()=>client.runBinary(bad));
   bad=original.slice(0);new DataView(bad).setUint32(44,0xffffffff,true);await expect('invalid',()=>client.runBinary(bad));
   const dither=cases.find(v=>v.name==='frozen-dither');bad=await(await fetch('/testdata/'+dither.request)).arrayBuffer();new DataView(bad).setInt32(64,1,true);await expect('invalid',()=>client.runBinary(bad));
   const untrusted=new ImageFX({...artifact,sha256:'0'.repeat(64)});await expect('artifact',()=>untrusted.runBinary(original));untrusted.close();
   const small=new ImageFX(artifact,{maxWorkingBytes:1});await expect('budget',()=>small.run(request));small.close();
   const aborted=new AbortController();aborted.abort();await expect('cancelled',()=>client.runBinary(original,{signal:aborted.signal}));
   const controller=new AbortController();let started=false;
   const running=client.runBinary(encode({...request,operation:{id:2,version:1,parameters:[.05]},frame:{format:3,width:6000,height:6000,stride:6000,pixels:new Uint8Array(36_000_000).fill(127)},context:{...request.context,dpi:600,originX:0,originY:0,widthMM:254,heightMM:254}}),{signal:controller.signal,onExecuting:()=>{started=true;controller.abort();}});
   await expect('busy',()=>client.runBinary(original));await expect('cancelled',()=>running);if(!started)throw Error('cancelled before guest execution');
   const recovered=await client.runBinary(original);if(await digest(recovered)!==first.responseSHA256)throw Error('cancellation poisoned recovery');
   const timeout=new ImageFX(artifact,{timeoutMs:1});await expect('timeout',()=>timeout.runBinary(original));timeout.close();
   client.close();await expect('closed',()=>client.runBinary(original));
   return {results,failures,artifact:artifact.sha256,userAgent:navigator.userAgent};
  });
  for(const item of result.results)assert.equal(item.sha,item.expected,item.name);
  assert.equal(requests.get('/wasm/imagefx.wasm?cache=warm')??0,0,'verified module is reused across clients');
  assert.equal(requests.get('/preview/artifact/preview.wasm?cache=next'),1,'artifact changes fetch and verify the requested bytes');
  assert.ok(workers>=result.results.length);console.log(JSON.stringify({...result,workers}));
 }finally{await browser.close();await new Promise(resolve=>server.close(resolve));}
});
