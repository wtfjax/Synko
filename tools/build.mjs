import {readFileSync,writeFileSync,readdirSync,mkdirSync} from 'node:fs';
import {createHash} from 'node:crypto';
import {posix} from 'node:path';
import {fileURLToPath} from 'node:url';
import vm from 'node:vm';
const iphone=process.argv.includes('--iphone');
const pcProfile=process.argv.includes('--iphone-pc');
const universal=iphone||process.argv.includes('--universal');
if(universal&&pcProfile)throw Error('Escolha apenas uma plataforma.');
process.chdir(fileURLToPath(new URL('..',import.meta.url)));
// Keep the optional prebuilt iPhone page tied to its actual inputs, including LICENSE.
const manifest=iphone&&!process.env.SYNKO_IOS_OUTPUT ? new Map() : null;
const sha256=data=>createHash('sha256').update(data).digest('hex');
function bytes(path){
  const data=readFileSync(path);
  manifest?.set(posix.relative('ios',path),sha256(data));
  return data;
}
const read = f=>bytes(f).toString('utf8').replace(/^\uFEFF/,'');
const url = (n,t='image/svg+xml')=>'data:'+t+';base64,'+bytes('assets/'+n).toString('base64');
const layout = read('src/base.css')+'\n'+read('src/live.css')+(universal?'\n'+read('src/universal.css'):'');
const style = (iphone?layout.replace('@media(max-width:739px)','@media all')
 .replace(/(?<![-\w])backdrop-filter:([^;}]+)/g,'-webkit-backdrop-filter:$1;backdrop-filter:$1')+'\n'+read('src/iphone.css'):layout)
 .replace('url("@font")','url("'+url('Manrope.woff2','font/woff2')+'")');
const icons = readdirSync('assets/icons').filter(n=>n.endsWith('.svg')).map(n=>{
  const body=read('assets/icons/'+n).split(/<svg[^>]*>/)[1].split('</svg>')[0].trim();
  return '<symbol id="i-'+n.slice(0,-4)+'" viewBox="0 0 24 24">'+body+'</symbol>';
}).join('');
const notices=readdirSync('assets/licenses').filter(n=>n.endsWith('.txt')&&n!=='Fotos.txt').sort().map(n=>n.slice(0,-4)+'\n\n'+read('assets/licenses/'+n));
const licenses=['Synko\n\n'+read('LICENSE'),...notices].join('\n\n');
const images={logo:url('synko.svg'),link:url('link.svg'),licenses:licenses+(universal?'\n\nGo\n\n'+read('ios/Go-LICENSE.txt'):'')+(universal&&!iphone?'\n\npurego\n\n'+read('desktop/purego-LICENSE.txt'):'')};
const extra=iphone?'src/iphone.js':pcProfile?'src/iphone-pc.js':'';
const js=read('src/app.js').replace('/*CONTROLS*/',()=>read('src/messages.js')+'\n'+read('src/compose.js')+'\n'+read('src/media.js')+'\n'+read('src/dictation.js')+(extra?'\n'+read(extra):'')+(universal?'\n'+read('src/universal.js'):''))
 .replace('/*UNIVERSAL*/false',String(universal))
 .replace('/*IPHONE*/false',iphone?'!!window.webkit?.messageHandlers?.synko':'false')
 .replace('/*IPHONE_PC*/false',String(pcProfile));
new vm.Script(js);
const html=read('src/index.html').replace('@logo',images.logo).replace('@appIcon',url('icon.svg')).replace('/*STYLE*/',()=>style)
 .replace('<!--ICONS-->',()=>icons).replace('/*MEDIA*/',()=>JSON.stringify(images).replaceAll('<','\\u003c')).replace('/*SCRIPT*/',()=>js);
if(Buffer.byteLength(html,'utf16le')>=2097120) throw Error('A página excede o limite do controle WebView2.');
const destination=iphone?(process.env.SYNKO_IOS_OUTPUT||'ios/Generated'):pcProfile?'dist/iphone':universal?'build/universal':'dist';
mkdirSync(destination,{recursive:true});writeFileSync(destination+(pcProfile?'/Synko-PC.html':'/Synko.html'),html);
if(manifest){
  manifest.set('../tools/build.mjs',sha256(readFileSync('tools/build.mjs')));
  manifest.set('Generated/Synko.html',sha256(html));
  const rows=[...manifest.keys()].sort().map(path=>manifest.get(path)+'  '+path+'\n');
  writeFileSync(destination+'/Interface.sha256',rows.join(''));
}
console.log('Interface nativa',Buffer.byteLength(html),'bytes');
