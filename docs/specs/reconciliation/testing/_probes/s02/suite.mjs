import {root,simulation} from './handlers.mjs'
import expected from './expected.json' with {type:'json'}
export async function run(origin,start){
 const log=[]
 function eq(label,a,b){
  if(JSON.stringify(a)!==JSON.stringify(b))throw Error(label+' actual='+JSON.stringify(a))
  log.push(label)
 }
 const base=origin+root+'batches/'
 const send=(requestId,batchId='early',eventIds=['pay','fund'],previewRev=1)=>fetch(base+'commit.json',{
  method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({requestId,batchId,eventIds,previewRev})
 }).then(r=>r.json())
 async function scenario(options,body){
  const sim=simulation(origin,options)
  const stop=await start(sim.handlers)
  try{await body(sim.snapshot)}finally{await stop()}
 }
 await scenario({failOnce:true},async snap=>{
  eq('initial',snap(),expected.empty)
  eq('missing original',(await send('r0','middle',['refund'])).result.items[0].state,'waiting')
  eq('waiting has no effect',snap(),expected.empty)
  const first=await send('a')
  eq('partial',first.result.items.map(i=>i.state),['failed','succeeded'])
  eq('fund only',snap(),expected.partial)
  eq('same request',await send('a','early',['fund','pay']),first)
  eq('different body',(await send('a','early',['pay'])).errorCode,990002)
  eq('stale',(await send('b','early',['pay'],0)).errorCode,990003)
  eq('still unchanged',snap(),expected.partial)
  eq('new command for failed event',(await send('c','early',['pay'])).result.items[0].transactionIds,['901','902'])
  eq('both legs',snap(),expected.paid)
  eq('business replay',(await send('d')).result.items.map(i=>i.reused),[true,true])
  eq('no duplicate',snap(),expected.paid)
  await send('e','middle',['refund'])
  eq('refund',snap(),expected.refunded)
  await send('f','middle',['refund'])
  eq('refund once',snap(),expected.refunded)
  eq('unknown API blocked',(await fetch(origin+'/api/unknown')).status,501)
 })
 await scenario({dropOnce:true},async snap=>{
  eq('fresh scenario',snap(),expected.empty)
  let dropped=false
  try{await send('lost')}catch{dropped=true}
  eq('lost response',dropped,true)
  const progress=await (await fetch(base+'progress.json?requestId=lost')).json()
  eq('query after loss',progress.result.state,'completed')
  eq('replay after loss',await send('lost'),progress)
  eq('one commit only',snap(),expected.paid)
 })
 return log
}
