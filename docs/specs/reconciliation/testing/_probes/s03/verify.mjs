import assert from 'node:assert/strict'
import {readFileSync,rmSync,mkdtempSync} from 'node:fs'
import {execFileSync,spawn} from 'node:child_process'
import {once} from 'node:events'
import {setupServer} from 'msw/node'
import {parse} from 'yaml'
import Ajv from 'ajv/dist/2020.js'
import {handlers} from './mock.mjs'
const spec=parse(readFileSync('reconciliation.openapi.yaml','utf8'))
const ajv=new Ajv({strict:false})
const validate=s=>ajv.compile({components:spec.components,...s})
const operations={}
for(const [path,ops] of Object.entries(spec.paths))for(const [verb,op] of Object.entries(ops)){
 const check=m=>validate(m.content['application/json'].schema)
 operations[op.operationId]={path,method:verb.toUpperCase(),body:op.requestBody&&check(op.requestBody),
 params:(op.parameters||[]).map(p=>({...p,check:validate(p.schema)})),xor:op['x-exactly-one-query'],
 replies:Object.fromEntries(Object.entries(op.responses).map(([code,o])=>[code,check(o)]))}
}
function valid(fn,v){assert(fn(v),JSON.stringify(fn.errors))}
function semantics(x){
 assert.equal(x.counts.total,x.items.length)
 assert.equal(new Set(x.items.map(i=>i.eventId)).size,x.items.length)
 for(const k of spec.components.schemas.Item.properties.state.enum)assert.equal(x.counts[k],x.items.filter(i=>i.state===k).length)
 for(const i of x.items){
  if(i.state!=='succeeded'){assert(!i.reused);assert.equal(i.transactionIds.length,0)}
  if(['failed','stale','waiting'].includes(i.state))assert(i.reason)
 }
 if(x.state==='completed')assert.equal(x.counts.succeeded,x.counts.total)
}
async function suite(origin){
 const log=[]
 async function call(id,args,status=200,auth=true,negative=false){
  const op=operations[id],url=new URL(op.path,origin)
  const init={method:op.method,headers:auth?{Authorization:'Bearer demo'}:{}}
  if(op.body){valid(op.body,args);init.headers['Content-Type']='application/json';init.body=JSON.stringify(args)}
  else{
   for(const p of op.params)if(p.required||p.name in args)valid(p.check,args[p.name])
   if(op.xor&&!negative)assert.equal(op.xor.filter(k=>args[k]).length,1)
   url.search=new URLSearchParams(args)
  }
  const res=await fetch(url,init)
  assert.equal(res.status,status);assert.match(res.headers.get('content-type'),/^application\/json/)
  const reply=await res.json()
  valid(op.replies[status],reply)
  if(status!==200)assert.equal(reply.path,op.path)
  else if(id!=='nativeRead')semantics(reply.result)
  log.push(reply)
  return reply.result??reply.errorCode
 }
 const a={requestId:'a',batchId:'early',previewRev:1,eventIds:['pay']}
 const b={requestId:'b',commandId:'cmd-a',eventIds:['pay']}
 assert.equal(await call('commit',a,401,false),202001)
 const failed=await call('commit',a)
 assert.equal(failed.items[0].state,'failed')
 assert.deepEqual(await call('commit',a),failed)
 assert.equal(await call('commit',{...a,previewRev:2},409),990002)
 assert.deepEqual(await call('progress',{requestId:'a'}),failed)
 await call('progress',{commandId:'cmd-a',requestId:'a'},400,true,true)
 await call('progress',{commandId:'missing'},404)
 await call('nativeRead',{id:'901'},400)
 const success=await call('retry',b)
 assert.equal(success.state,'completed')
 assert.deepEqual(success.items[0].transactionIds,['901','902'])
 assert.deepEqual(await call('retry',b),success)
 assert.deepEqual(await call('progress',{commandId:'cmd-b'}),success)
 assert.deepEqual(await call('progress',{requestId:'a'}),failed)
 await call('retry',{...b,requestId:'c'},409)
 const legs=await Promise.all(['901','902'].map(id=>call('nativeRead',{id,trim_account:true})))
 assert.deepEqual(legs.map(t=>[t.id,t.sourceAccountId,t.sourceAmount]),[['901','11',5000],['902','12',2500]])
 assert.equal((await call('commit',{...a,requestId:'d'})).items[0].reused,true)
 // Mutate fresh copies to ensure the validator catches broken examples.
 const mutations=[
  ()=>valid(operations.commit.body,{...a,eventIds:['pay','pay']}),
  ()=>valid(operations.commit.body,{...a,requestId:undefined}),
  ()=>valid(operations.nativeRead.replies[200],{success:true,result:{...legs[0],sourceAmount:'5000'}}),
  ()=>valid(operations.nativeRead.replies[200],{success:true,result:{...legs[0],id:901}}),
  ()=>valid(operations.commit.replies[401],{success:false,errorCode:202001,errorMessage:'x'}),
  ()=>semantics({...failed,items:[{...failed.items[0],transactionIds:['901']}]}),
  ()=>semantics({...success,counts:{...success.counts,succeeded:0}})
 ]
 for(const mutate of mutations)assert.throws(mutate,assert.AssertionError)
 console.log(origin,log.length,'responses validated;',mutations.length,'mutations rejected')
 return log.sort((a,b)=>JSON.stringify(a.result?.id||'').localeCompare(JSON.stringify(b.result?.id||'')))
}
const origin='http://127.0.0.1:17981'
const server=setupServer(...handlers(origin))
server.listen({onUnhandledRequest:'error'})
let expected
try{expected=await suite(origin)}finally{server.close()}
const dir=mkdtempSync('./tmp-')
let child
try{
 execFileSync('go',['build','-o',dir+'/probe','probe.go'])
 child=spawn(dir+'/probe',[],{stdio:['ignore','pipe','inherit']})
 const [buf]=await once(child.stdout,'data')
 const actual=await suite(String(buf).trim())
 assert.deepEqual(actual,expected)
 console.log('PASS: MSW and Go fixture responses match')
}finally{child?.kill();rmSync(dir,{recursive:true,force:true})}
