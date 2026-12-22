import {http,HttpResponse as R} from 'msw'
export function handlers(host){
 const log=new Map()
 let paid=false
 return [http.all(host+'/api/v1/*',async({request:r})=>{
  const {pathname:path,searchParams:q}=new URL(r.url)
  const err=(status,errorCode,errorMessage)=>R.json({success:false,errorCode,errorMessage,path},{status})
  const ok=result=>R.json({success:true,result})
  if(r.headers.get('authorization')!=='Bearer demo')return err(401,202001,'unauthorized')
  if(path.endsWith('/get.json')){
   const id=q.get('id')
   if(!paid||!['901','902'].includes(id))return err(400,990006,'missing')
   return ok({id,type:3,sourceAccountId:id==='901'?'11':'12',sourceAmount:id==='901'?5000:2500,time:1772755200,categoryId:'31'})
  }
  if(path.endsWith('/progress.json')){
   if(!!q.get('requestId')===!!q.get('commandId'))return err(400,990001,'locator')
   const v=q.get('requestId')?log.get(q.get('requestId')):[...log.values()].find(x=>x.result.commandId===q.get('commandId'))
   return v?ok(v.result):err(404,990004,'missing')
  }
  const x=await r.json(),{requestId:id,eventIds}=x
  if(!id||eventIds?.length!==1||eventIds[0]!=='pay')return err(400,990001,'invalid')
  const sig=JSON.stringify([path,x.batchId,x.commandId,x.previewRev,eventIds])
  if(log.has(id))return log.get(id).sig===sig?ok(log.get(id).result):err(409,990002,'conflict')
  const retry=path.endsWith('/retry.json')
  if(retry){
   if(x.commandId!=='cmd-a'||!log.has('a')||paid)return err(409,990003,'not retryable')
   paid=true
  }else if(x.previewRev!==1||x.batchId!=='early')return err(409,990003,'stale')
  const item=paid?{state:'succeeded',transactionIds:['901','902'],reused:!retry}:{state:'failed',reason:'WRITE_ROLLED_BACK',transactionIds:[],reused:false}
  const counts={total:1,failed:0,queued:0,waiting:0,running:0,stale:0,stopped:0,succeeded:0}
  counts[item.state]++
  const result={batchId:'early',requestId:id,commandId:'cmd-'+id,items:[{eventId:'pay',...item}],counts,state:paid?'completed':'partial'}
  log.set(id,{sig,result});return ok(result)
 })]
}
