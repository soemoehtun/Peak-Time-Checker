import { upload } from '@vercel/blob/client';
export async function uploadCloudFile(file,config){
  const ext=file.name.toLowerCase().endsWith('.xlsx')?'xlsx':file.name.toLowerCase().endsWith('.csv')?'csv':null;
  if(!ext)throw Error('Choose an .xlsx or .csv file.');
  if(!file.size||file.size>config.maxUploadBytes)throw Error('Choose a non-empty file no larger than 30 MiB.');
  const pathname=config.uploadPrefix+crypto.randomUUID()+'.'+ext;
  const result=await upload(pathname,file,{access:'private',handleUploadUrl:'/api/blob-upload',multipart:file.size>5*1024*1024,contentType:ext==='xlsx'?'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet':'text/csv'});
  return {pathname:result.pathname,name:file.name};
}
