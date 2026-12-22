import {setupServer} from 'msw/node'
import {run} from './suite.mjs'
const log=await run('http://127.0.0.1:17980',async handlers=>{
 const server=setupServer(...handlers)
 server.listen({onUnhandledRequest:'error'})
 return ()=>server.close()
})
console.log('Node PASS',log.length,log.join(', '))
