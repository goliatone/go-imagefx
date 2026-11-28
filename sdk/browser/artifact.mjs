import {MAX_WIRE} from './codec.mjs';

// The preview envelope has its own ceiling (preview.MaxWire in the Go ABI).
export function artifactWireLimit(abi) {
 return abi==='imagefx-preview-v1'?8*1024*1024:MAX_WIRE;
}

export function artifactIdentity(artifact) {
 return JSON.stringify([
  artifact.id,artifact.version,artifact.sha256,artifact.bytes,
  artifact.abi,artifact.engineABI,artifact.entryPoint,artifact.memoryBytes,
 ]);
}
