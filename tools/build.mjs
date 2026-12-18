import {readFileSync,writeFileSync,readdirSync,mkdirSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import vm from 'node:vm';
process.chdir(fileURLToPath(new URL('..',import.meta.url)));
const read = f=>readFileSync(f,'utf8').replace(/^\uFEFF/,'');
const url = (n,t='image/svg+xml')=>'data:'+t+';base64,'+readFileSync('assets/'+n).toString('base64');
const style = (read('src/base.css')+'\n'+read('src/live.css')).replace('url("@font")','url("'+url('Manrope.woff2','font/woff2')+'")');
const icons = readdirSync('assets/icons').filter(n=>n.endsWith('.svg')).map(n=>{
  const body=read('assets/icons/'+n).split(/<svg[^>]*>/)[1].split('</svg>')[0].trim();
  return '<symbol id="i-'+n.slice(0,-4)+'" viewBox="0 0 24 24">'+body+'</symbol>';
}).join('');
const licenses=readdirSync('assets/licenses').filter(n=>n.endsWith('.txt')&&n!=='Fotos.txt').sort().map(n=>n.slice(0,-4)+'\n\n'+read('assets/licenses/'+n)).join('\n\n');
const images={logo:url('synko.svg'),link:url('link.svg'),licenses};
const js=read('src/app.js').replace('/*CONTROLS*/',()=>read('src/compose.js')+'\n'+read('src/media.js'));new vm.Script(js);
const html=read('src/index.html').replace('@logo',images.logo).replace('@appIcon',url('icon.svg')).replace('/*STYLE*/',()=>style)
 .replace('<!--ICONS-->',()=>icons).replace('/*MEDIA*/',()=>JSON.stringify(images).replaceAll('<','\\u003c')).replace('/*SCRIPT*/',()=>js);
if(Buffer.byteLength(html,'utf16le')>=2097120) throw Error('A página excede o limite do controle WebView2.');
mkdirSync('dist',{recursive:true});writeFileSync('dist/Synko.html',html);
console.log('Interface nativa',Buffer.byteLength(html),'bytes');
