import {mkdirSync,copyFileSync} from 'node:fs'
import {createServer} from 'vite'
import {chromium} from 'playwright'
import binary from '@sparticuz/chromium'
binary.setGraphicsMode=false
mkdirSync('public',{recursive:true})
copyFileSync('node_modules/msw/lib/mockServiceWorker.js','public/mockServiceWorker.js')
const server=await createServer({server:{host:'127.0.0.1',port:5179,strictPort:true},configFile:false})
let browser
try{
 await server.listen()
 browser=await chromium.launch({args:binary.args,executablePath:await binary.executablePath()})
 const page=await browser.newPage()
 page.on('pageerror',e=>console.error(e.message))
 await page.goto(server.resolvedUrls.local[0])
 await page.waitForFunction(()=>window.out)
 const out=await page.evaluate(()=>window.out)
 if(out.error)throw Error(out.error)
 console.log('Chromium PASS',out.log.length,out.log.join(', '))
}finally{await browser?.close();await server.close()}
