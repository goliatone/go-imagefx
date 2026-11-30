import test from 'node:test';
import assert from 'node:assert/strict';
import {plan} from './codec.mjs';
const request = {
 operation:{id:1,version:3,parameters:[2]},
 frame:{format:2,width:2,height:1,stride:2,pixels:new Uint8Array([80,90])},
 context:{dpi:300,widthMM:1,heightMM:1,originX:1,originY:0,seed:0n}
};
test('adaptive posterize rejects a partial-origin histogram, while legacy versions remain point operations',()=>{
 assert.throws(()=>plan(request),{code:'invalid'});
 assert.doesNotThrow(()=>plan({...request,operation:{...request.operation,version:2}}));
});
