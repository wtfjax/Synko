import {readFileSync,writeFileSync,readdirSync,mkdirSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import vm from 'node:vm';
const iphone=process.argv.includes('--iphone');
const pcProfile=process.argv.includes('--iphone-pc');
const universal=iphone||process.argv.includes('--universal');
if(universal&&pcProfile)throw Error('Escolha apenas uma plataforma.');
process.chdir(fileURLToPath(new URL('..',import.meta.url)));
const read = f=>readFileSync(f,'utf8').replace(/^\uFEFF/,'');
const url = (n,t='image/svg+xml')=>'data:'+t+';base64,'+readFileSync('assets/'+n).toString('base64');
const layout = read('src/base.css')+'\n'+read('src/live.css')+(universal?'\n'+read('src/universal.css'):'');
const style = (iphone?layout.replace('@media(max-width:739px)','@media all')
 .replace(/(?<![-\w])backdrop-filter:([^;}]+)/g,'-webkit-backdrop-filter:$1;backdrop-filter:$1')+'\n'+read('src/iphone.css'):layout)
 .replace('url("@font")','url("'+url('Manrope.woff2','font/woff2')+'")');
const icons = readdirSync('assets/icons').filter(n=>n.endsWith('.svg')).map(n=>{
  const body=read('assets/icons/'+n).split(/<svg[^>]*>/)[1].split('</svg>')[0].trim();
  return '<symbol id="i-'+n.slice(0,-4)+'" viewBox="0 0 24 24">'+body+'</symbol>';
}).join('');
const licenses=readdirSync('assets/licenses').filter(n=>n.endsWith('.txt')&&n!=='Fotos.txt').sort().map(n=>n.slice(0,-4)+'\n\n'+read('assets/licenses/'+n)).join('\n\n');
const images={logo:url('synko.svg'),link:url('link.svg'),licenses:licenses+(universal?'\n\nGo\n\n'+read('ios/Go-LICENSE.txt'):'')+(universal&&!iphone?'\n\npurego\n\n'+read('desktop/purego-LICENSE.txt'):'')};
const extra=iphone?'src/iphone.js':pcProfile?'src/iphone-pc.js':'';
const js=read('src/app.js').replace('/*CONTROLS*/',()=>read('src/compose.js')+'\n'+read('src/media.js')+(extra?'\n'+read(extra):'')+(universal?'\n'+read('src/universal.js'):''))
 .replace('/*UNIVERSAL*/false',String(universal))
 .replace('/*IPHONE*/false',iphone?'!!window.webkit?.messageHandlers?.synko':'false')
 .replace('/*IPHONE_PC*/false',String(pcProfile));
new vm.Script(js);
const html=read('src/index.html').replace('@logo',images.logo).replace('@appIcon',url('icon.svg')).replace('/*STYLE*/',()=>style)
 .replace('<!--ICONS-->',()=>icons).replace('/*MEDIA*/',()=>JSON.stringify(images).replaceAll('<','\\u003c')).replace('/*SCRIPT*/',()=>js);
if(Buffer.byteLength(html,'utf16le')>=2097120) throw Error('A página excede o limite do controle WebView2.');
const destination=iphone?(process.env.SYNKO_IOS_OUTPUT||'ios/Generated'):pcProfile?'dist/iphone':universal?'build/universal':'dist';
mkdirSync(destination,{recursive:true});writeFileSync(destination+(pcProfile?'/Synko-PC.html':'/Synko.html'),html);
console.log('Interface nativa',Buffer.byteLength(html),'bytes');
