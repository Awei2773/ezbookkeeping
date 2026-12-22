import {mkdtempSync,copyFileSync,writeFileSync,rmSync,readFileSync} from 'node:fs'
import {spawnSync} from 'node:child_process'
const dir=mkdtempSync('./negative-')
try{
 for(const file of ['input.json','handlers.mjs','suite.mjs','node.mjs'])copyFileSync(file,dir+'/'+file)
 const wrong=JSON.parse(readFileSync('expected.json'))
 wrong.refunded[0]+=1
 writeFileSync(dir+'/expected.json',JSON.stringify(wrong))
 const r=spawnSync(process.execPath,['node.mjs'],{cwd:dir,encoding:'utf8'})
 if(!r.status||!r.stderr.includes('Error: refund actual='))throw Error('Failure control did not produce the expected error')
 console.log('Negative control PASS: detected a one-fen error')
}finally{rmSync(dir,{recursive:true,force:true})}
