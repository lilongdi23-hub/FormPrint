// Run OCCT off the UI thread, with only geometry returned to the page.
importScripts('occt-import-js.js')
self.onmessage=async ({data:{buffer,ext}})=>{
 try{
  const cad=await occtimportjs({locateFile:f=>new URL(f,self.location.href).href})
  const fn=ext==='brep'?'ReadBrepFile':ext.startsWith('i')?'ReadIgesFile':'ReadStepFile'
  const r=cad[fn](new Uint8Array(buffer),{linearUnit:'millimeter',linearDeflectionType:'absolute_value',linearDeflection:0.05,angularDeflection:0.35})
  if(!r.success||!r.meshes?.length)throw Error('找不到可网格化的曲面或实体。请检查文件是否完整。')
  let length=r.meshes.reduce((n,m)=>n+m.index.array.length*3,0)
  if(length>2200000*9)throw Error('CAD 转换超过 220 万面，请先简化模型。')
  const t=new Float32Array(length);let j=0
  for(const m of r.meshes){
   const p=m.attributes.position.array
   for(const i of m.index.array){t[j++]=p[3*i];t[j++]=p[3*i+1];t[j++]=p[3*i+2]}
  }
  self.postMessage({t},[t.buffer])
 }catch(e){self.postMessage({error:'转换失败。'+(e.message||e)})}
}
