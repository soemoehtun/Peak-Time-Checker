import http from 'node:http';
import { randomBytes, timingSafeEqual } from 'node:crypto';
import { Readable } from 'node:stream';
import { spawn } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import { get, put } from '@vercel/blob';
import { handleUpload } from '@vercel/blob/client';

const idPattern = /^[a-f0-9]{48}$/;
const maxUpload = 30 * 1024 * 1024;
export function sessionId(req) {
  const value = (req.headers.cookie || '').split(';').map(x=>x.trim()).find(x=>x.startsWith('peak_session='))?.slice(13);
  return idPattern.test(value || '') ? value : null;
}
export function validObjectPath(path) {
  return typeof path === 'string' && path.length < 300 && /^(uploads|state|results)\/[a-f0-9]{48}\/[a-zA-Z0-9_./-]+$/.test(path) && !path.includes('..');
}
function json(res,status,value) {
  res.writeHead(status,{'Content-Type':'application/json','Cache-Control':'no-store'});
  res.end(JSON.stringify(value));
}
async function bodyJSON(req,limit=16384) {
  const chunks=[];let size=0;
  for await(const chunk of req){size+=chunk.length;if(size>limit)throw Error('Request is too large');chunks.push(chunk);}
  return JSON.parse(Buffer.concat(chunks).toString('utf8'));
}
export function createBridgeHandler(key,storage={get,put}) {
  return async(req,res)=>{
    const auth=Buffer.from(req.headers.authorization||''),expected=Buffer.from(`Bearer ${key}`);
    if(auth.length!==expected.length||!timingSafeEqual(auth,expected)){json(res,403,{error:'Forbidden'});return;}
    const path=new URL(req.url,'http://localhost').searchParams.get('path');
    if(!validObjectPath(path)){json(res,400,{error:'Invalid object path'});return;}
    try {
      if(req.method==='GET'){
        const result=await storage.get(path,{access:'private',useCache:false});
        if(!result||result.statusCode!==200){json(res,404,{error:'Not found'});return;}
        res.writeHead(200,{'Content-Type':'application/octet-stream'});
        Readable.fromWeb(result.stream).on('error',()=>res.destroy()).pipe(res);
      }else if(req.method==='PUT'){
        let size=0;
        const limited=Readable.from((async function*(){for await(const chunk of req){size+=chunk.length;if(size>256*1024*1024)throw Error('Object too large');yield chunk;}})());
        await storage.put(path,Readable.toWeb(limited),{access:'private',addRandomSuffix:false,allowOverwrite:true,ttlDays:1});
        json(res,200,{ok:true});
      }else json(res,405,{error:'Method not allowed'});
    }catch{json(res,503,{error:'Private storage is unavailable'});}
  };
}
export function createPublicHandler(goPort,storage={get,put},uploader=handleUpload) {
  return async(req,res)=>{
    const path=new URL(req.url,'http://localhost').pathname;
    try {
      if(path==='/api/cloud-config'&&req.method==='GET'){
        let owner=sessionId(req);
        if(!owner){owner=randomBytes(24).toString('hex');res.setHeader('Set-Cookie',`peak_session=${owner}; Path=/; HttpOnly; SameSite=Lax; Secure`);}
        json(res,200,{cloud:true,uploadPrefix:`uploads/${owner}/`,maxUploadBytes:maxUpload});return;
      }
      if(path==='/api/blob-upload'&&req.method==='POST'){
        const owner=sessionId(req);
        if(!owner){json(res,401,{error:'Start the upload again in this browser.'});return;}
        const origin=req.headers.origin;
        if(origin && new URL(origin).host!==req.headers.host){json(res,403,{error:'Invalid upload origin.'});return;}
        const body=await bodyJSON(req);
        const result=await uploader({request:req,body,onBeforeGenerateToken:async pathname=>{
          if(!validObjectPath(pathname)||!pathname.startsWith(`uploads/${owner}/`)||!/^uploads\/[a-f0-9]{48}\/[a-f0-9-]+\.(xlsx|csv)$/.test(pathname))throw Error('Invalid upload path');
          return {maximumSizeInBytes:maxUpload,allowedContentTypes:['application/vnd.openxmlformats-officedocument.spreadsheetml.sheet','text/csv','application/csv','application/octet-stream'],addRandomSuffix:false,allowOverwrite:false,validUntil:Date.now()+15*60*1000,ttlDays:1};
        }});
        json(res,200,result);return;
      }
      const download=path.match(/^\/api\/analyses\/([a-f0-9]{48})\/download\/xlsx$/);
      if(download&&(req.method==='GET'||req.method==='HEAD')){
        const owner=sessionId(req);
        if(!owner){json(res,404,{error:'This analysis was not found or has expired.'});return;}
        const metadata=await storage.get(`state/${owner}/jobs/${download[1]}.json`,{access:'private',useCache:false});
        if(!metadata||metadata.statusCode!==200){json(res,404,{error:'This analysis was not found or has expired.'});return;}
        const job=await new Response(metadata.stream).json();
        if(job.owner!==owner||job.state?.id!==download[1]||Date.parse(job.expires)<=Date.now()||job.state.status!=='ready'){json(res,404,{error:'This analysis was not found or has expired.'});return;}
        const result=await storage.get(`results/${owner}/${download[1]}/peaks.xlsx`,{access:'private'});
        if(!result||result.statusCode!==200){json(res,404,{error:'The export is unavailable.'});return;}
        const requested=new URL(req.url,'http://localhost').searchParams.get('filename')||'Peak_Values';
        const filename=requested.replace(/[^a-zA-Z0-9_. -]/g,'_').replace(/\.(xlsx|csv)$/i,'').slice(0,120)||'Peak_Values';
        res.writeHead(200,{'Content-Type':'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet','Content-Disposition':`attachment; filename="${filename}.xlsx"`,'Cache-Control':'private, no-store'});
        if(req.method==='HEAD'){res.end();return;}
        Readable.fromWeb(result.stream).on('error',()=>res.destroy()).pipe(res);return;
      }
      // The private bridge is on a separate loopback listener and is never proxied.
      if(path.startsWith('/_bridge')){json(res,404,{error:'Not found'});return;}
      const upstream=http.request({host:'127.0.0.1',port:goPort,path:req.url,method:req.method,headers:{...req.headers,host:'127.0.0.1'},timeout:280000},response=>{
        res.writeHead(response.statusCode,response.headers);response.on('error',()=>res.destroy()).pipe(res);
      });
      upstream.on('error',()=>{if(!res.headersSent)json(res,503,{error:'The processing server is unavailable. Please try again.'});else res.destroy();});
      upstream.on('timeout',()=>upstream.destroy());
      req.on('aborted',()=>upstream.destroy());req.pipe(upstream);
    }catch{if(!res.headersSent)json(res,503,{error:'Could not access private file storage. Please try again.'});else res.destroy();}
  };
}
export async function start(){
  const key=randomBytes(32).toString('hex');
  const bridge=http.createServer(createBridgeHandler(key));
  await new Promise(resolve=>bridge.listen(0,'127.0.0.1',resolve));
  const goPort=Number(process.env.PEAK_GO_PORT||8081);
  const child=spawn(process.env.PEAK_GO_BINARY||'/app/peak-server',['-addr',`127.0.0.1:${goPort}`,'-web',process.env.PEAK_WEB_ROOT||'/app/web/dist'],{env:{...process.env,PEAK_STORE_BRIDGE:`http://127.0.0.1:${bridge.address().port}`,PEAK_STORE_KEY:key},stdio:'inherit'});
  child.on('error',()=>{console.error('Processing server failed to start');process.exit(1);});
  let ready=false;
  for(let attempt=0;attempt<100;attempt++){
    try{const response=await fetch(`http://127.0.0.1:${goPort}/api/health`);if(response.ok){ready=true;break;}}catch{}
    await new Promise(resolve=>setTimeout(resolve,100));
  }
  if(!ready){child.kill();bridge.close();throw Error('Processing server did not start');}
  const server=http.createServer(createPublicHandler(goPort));
  server.requestTimeout=290000;
  server.listen(Number(process.env.PORT||80),'0.0.0.0');
  process.on('SIGTERM',()=>{server.close(()=>{bridge.close();child.kill('SIGTERM');});});
  return {server,bridge,child};
}
if(process.argv[1] && import.meta.url===pathToFileURL(process.argv[1]).href)start().catch(()=>{console.error('Hosting adapter startup failed');process.exit(1);});
