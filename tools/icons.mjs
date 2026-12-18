// As saídas já estão no projeto. Dependências opcionais apenas para redesenhar o ícone.
import {readFileSync,writeFileSync} from 'node:fs';
import {fileURLToPath,pathToFileURL} from 'node:url';
import {resolve} from 'node:path';
import {createRequire} from 'node:module';
const require=createRequire(process.argv[2]?resolve(process.argv[2],'package.json'):import.meta.url);
const {Resvg}=require('@resvg/resvg-js');
const {default:pngToIco}=await import(pathToFileURL(require.resolve('png-to-ico')));
process.chdir(fileURLToPath(new URL('..',import.meta.url)));
const mark=readFileSync('assets/synko.svg','utf8')
 .replace('<svg ','<svg x="15" y="15" width="70" height="70" ').replace(' width="64" height="64"','')
 .replace('#1f2227','#c0c3ca').replace('#747980','#ffffff').replace('#242528','#dbdfe4')
 .replace('#17191c','#f4f4f6').replace('#414449','#d8dbe1').replace('#a6aab0','#898c93');
const background=`<svg width="512" height="512" viewBox="0 0 100 100" xmlns="http://www.w3.org/2000/svg">
  <defs><linearGradient id="base" x1=".1" y1="0" x2=".65" y2="1">
    <stop stop-color="#54565b"/><stop offset=".42" stop-color="#1d1e20"/><stop offset="1" stop-color="#08090a"/>
  </linearGradient>
  <linearGradient id="shine" x1=".1" y1="0" x2=".8" y2="1">
    <stop stop-color="#e6e7ea"/><stop offset=".4" stop-color="#505156"/><stop offset=".63" stop-color="#121212"/><stop offset="1" stop-color="#bdbfc2"/>
  </linearGradient></defs>
  <rect x="1" y="1" width="98" height="98" rx="25" fill="url(#base)" stroke="url(#shine)" stroke-width="1.2"/>
  <path d="M4 34 Q4 4 31 4 H56" stroke="#fff" stroke-width=".6" stroke-opacity=".24" fill="none"/>
  ${mark}</svg>`;
const layer=`<svg width="432" height="432" viewBox="0 0 128 128" xmlns="http://www.w3.org/2000/svg">${mark.replace('x="15" y="15"','x="29" y="29"')}</svg>`;
const png=(svg,value)=>new Resvg(svg,{fitTo:{mode:'width',value}}).render().asPng();
writeFileSync('assets/icon.svg',background);
writeFileSync('android/res/drawable-nodpi/foreground.png',png(layer,432));
writeFileSync('windows/Synko.ico',await pngToIco([16,24,32,48,64,128,256].map(w=>png(background,w))));
