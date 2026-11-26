import test from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import {createBridgeHandler,createPublicHandler,sessionId,validObjectPath} from './server.mjs';
const owner='a'.repeat(48),jobId='b'.repeat(48);
const store=new Map();
const storage={async get(path){const value=store.get(path);return value===undefined?null:{statusCode:200,stream:new Blob([value]).stream()};},async put(path,stream){store.set(path,Buffer.from(await new Response(stream).arrayBuffer()));}};
async function listen(handler,t){const server=http.createServer(handler);await new Promise(resolve=>server.listen(0,'127.0.0.1',resolve));t.after(()=>new Promise(resolve=>server.close(resolve)));return `http://127.0.0.1:${server.address().port}`;}
test('object paths and session identities stay scoped',()=>{
 assert.equal(sessionId({headers:{cookie:`x=1; peak_session=${owner}`}}),owner);
 assert.equal(sessionId({headers:{cookie:'peak_session=invalid'}}),null);
 assert(validObjectPath(`uploads/${owner}/sample.csv`));
 assert(!validObjectPath(`uploads/${owner}/../private`));
 assert(!validObjectPath(`uploads/${owner}/bad?token=1`));
});
test('private bridge denies untrusted calls and round trips original bytes',async t=>{
 const base=await listen(createBridgeHandler('key',storage),t);
 const path=`results/${owner}/${jobId}/peaks.xlsx`;
 assert.equal((await fetch(base+'/?path='+path)).status,403);
 const headers={Authorization:'Bearer key'};
 assert.equal((await fetch(base+'/?path='+path,{method:'PUT',headers,body:Buffer.from([0,1,2,255])})).status,200);
 const response=await fetch(base+'/?path='+path,{headers});
 assert.deepEqual(Buffer.from(await response.arrayBuffer()),Buffer.from([0,1,2,255]));
 assert.equal((await fetch(base+'/?path=state/invalid/../secret',{headers})).status,400);
});
test('downloads enforce owner and expiry before streaming a large workbook',async t=>{
 const base=await listen(createPublicHandler(1,storage),t);
 store.set(`state/${owner}/jobs/${jobId}.json`,JSON.stringify({owner,expires:new Date(Date.now()+60000).toISOString(),state:{id:jobId,status:'ready'}}));
 const bytes=Buffer.alloc(5*1024*1024,17);store.set(`results/${owner}/${jobId}/peaks.xlsx`,bytes);
 const path=`/api/analyses/${jobId}/download/xlsx?filename=test.xlsx`;
 assert.equal((await fetch(base+path)).status,404);
 const response=await fetch(base+path,{headers:{cookie:`peak_session=${owner}`}});
 assert.equal(response.status,200);assert.match(response.headers.get('content-disposition'),/test.xlsx/);
 assert.equal((await response.arrayBuffer()).byteLength,bytes.length);
 store.set(`state/${owner}/jobs/${jobId}.json`,JSON.stringify({owner,expires:new Date(0).toISOString(),state:{id:jobId,status:'ready'}}));
 assert.equal((await fetch(base+path,{headers:{cookie:`peak_session=${owner}`}})).status,404);
});
test('upload token is constrained to the current session and 30 MiB',async t=>{
 let options;
 const uploader=async args=>{options=await args.onBeforeGenerateToken(args.body.payload.pathname);return {clientToken:'test'};};
 const base=await listen(createPublicHandler(1,storage,uploader),t);
 const pathname=`uploads/${owner}/abc-def.csv`;
 const response=await fetch(base+'/api/blob-upload',{method:'POST',headers:{'Content-Type':'application/json',cookie:`peak_session=${owner}`},body:JSON.stringify({payload:{pathname}})});
 assert.equal(response.status,200);assert.equal(options.maximumSizeInBytes,30*1024*1024);assert.equal(options.allowOverwrite,false);assert.equal(options.ttlDays,1);
 const wrong=await fetch(base+'/api/blob-upload',{method:'POST',headers:{'Content-Type':'application/json',cookie:`peak_session=${owner}`},body:JSON.stringify({payload:{pathname:`uploads/${jobId}/abc.csv`}})});
 assert.notEqual(wrong.status,200);
});
