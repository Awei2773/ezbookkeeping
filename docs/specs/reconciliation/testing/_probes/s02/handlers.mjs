import {http,HttpResponse} from 'msw'
import data from './input.json' with {type:'json'}
export const root='/api/v1/reconciliation/'
export function simulation(origin,{failOnce=false,dropOnce=false}={}){
 const book={...data.initial,expense:0,tx:[]},done=new Set(),requests=new Map()
 const ok=result=>HttpResponse.json({success:true,result})
 const err=(status,n,message)=>HttpResponse.json({success:false,errorCode:n,errorMessage:message},{status})
 const base=origin+root+'batches/'
 const snapshot=()=>[book.card,book.wallet,book.fund,book.expense,book.tx.length]
 const handlers=[
  http.get(base+'progress.json',({request})=>{
   const id=new URL(request.url).searchParams.get('requestId')
   return requests.has(id)?ok(requests.get(id).result):err(404,990004,'NOT_FOUND')
  }),
  http.post(base+'commit.json',async({request})=>{
   const {requestId:id,batchId:b,eventIds:ids,previewRev:rev}=await request.json()
   if(!id||!Object.hasOwn(data.batches,b)||!Array.isArray(ids)||!ids.length||
      new Set(ids).size!==ids.length||!ids.every(i=>data.batches[b].includes(i)))return err(400,990001,'BAD_SELECTION')
   const key=JSON.stringify([b,rev,[...ids].sort()])
   const old=requests.get(id)
   if(old)return old.key===key?ok(old.result):err(409,990002,'REQUEST_CONFLICT')
   if(rev!==1)return err(409,990003,'STALE_PREVIEW')
   const items=[]
   for(const eventId of ids){
    const e=data.events[eventId]
    let state;const reused=done.has(eventId)
    if(reused)state='succeeded'
    else if(e.requires&&!done.has(e.requires))state='waiting'
    else if(failOnce&&eventId==='pay'){failOnce=false;state='failed'}
    else{
     for(const [k,v] of Object.entries(e.delta))book[k]+=v
     book.expense+=e.expense
     book.tx.push(...e.tx)
     done.add(eventId);state='succeeded'
    }
    items.push({eventId,state,reused,transactionIds:done.has(eventId)?e.tx:[]})
   }
   const result={commandId:'cmd-'+id,state:items.some(i=>['failed','waiting'].includes(i.state))?'partial':'completed',items}
   requests.set(id,{key,result})
   if(dropOnce){dropOnce=false;return HttpResponse.error()}
   return ok(result)
  }),
  http.all(origin+'/api/*',()=>err(501,990005,'NO_FIXTURE'))
 ]
 return {handlers,snapshot}
}
