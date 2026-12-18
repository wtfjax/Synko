// Geração opcional. Os PNGs prontos ficam ao lado do arquivo .iss.
import {readFileSync,writeFileSync} from 'node:fs';
import {createRequire} from 'node:module';
import {resolve} from 'node:path';
import {fileURLToPath} from 'node:url';
const require=createRequire(process.argv[2]?resolve(process.argv[2],'package.json'):import.meta.url);
const {Resvg}=require('@resvg/resvg-js');
process.chdir(fileURLToPath(new URL('.',import.meta.url)));
const logo=readFileSync('../assets/icon.svg','utf8');
function save(name,svg,width){
  const image=new Resvg(svg,{fitTo:{mode:'width',value:width}}).render();
  writeFileSync(name+'.png',image.asPng());
}
save('mark',logo,144);
const badge=logo.replace('width="512" height="512"','x="156" y="337" width="180" height="180"');
for(const dark of [false,true]){
  const ink=dark?'#ffffff':'#393e48',paper=dark?'#050506':'#f7f8fa';
  const glint=dark?'#a9aab2':'#ffffff';
  const stops=dark?['#09090a','#202124','#050505']:['#fcfdff','#e1e4e8','#f5f6f8'];
  const lines=Array.from({length:42},(_,n)=>
    `<path d="M-50 ${615+n*5} C214 ${740+n*5} 332 ${718+n*9} 560 ${421+n*14}" stroke="${glint}" stroke-width="1" opacity="${dark?0.10:0.59}"/>`).join('');
  const halos=[224,184,143].map((r,n)=>`
    <circle cx="246" cy="427" r="${r}" fill="${paper}" fill-opacity=".13" stroke="url(#edge)" stroke-width="2.7" opacity="${.7+n*.14}"/>
    <path d="M${246-r} 427a${r} ${r} 0 0 1 ${r} ${-r}" stroke="${ink}" stroke-opacity=".10" stroke-width="1.5"/>`).join('');
  save(dark?'night':'silver',`<svg xmlns="http://www.w3.org/2000/svg" width="492" height="942" viewBox="0 0 492 942" fill="none">
  <defs>
    <linearGradient id="ground" x1="0" y1=".1" x2=".85" y2="1">
      <stop stop-color="${stops[0]}"/><stop offset=".55" stop-color="${stops[1]}"/><stop offset="1" stop-color="${stops[2]}"/>
    </linearGradient>
    <linearGradient id="edge" x1="0" y1="0" x2=".9" y2="1">
      <stop stop-color="${glint}"/><stop offset=".39" stop-color="${ink}" stop-opacity=".04"/><stop offset=".75" stop-color="${glint}" stop-opacity=".75"/><stop offset="1" stop-color="${ink}" stop-opacity=".1"/>
    </linearGradient>
    <radialGradient id="shade">
      <stop stop-color="#08090b" stop-opacity=".5"/><stop offset="1" stop-color="#08090b" stop-opacity="0"/>
    </radialGradient>
  </defs>
  <rect width="492" height="942" fill="url(#ground)"/>
  <path d="M-20 45Q92 245 413 88 T600 40V-30H-20Z" fill="${paper}" opacity=".65"/>
  <path d="M-20 115Q320 204 540 -50" stroke="${glint}" stroke-width="2" opacity=".6"/>
  <path d="M-15 560Q160 771 522 511V960H-15Z" fill="${paper}" opacity=".6"/>
  <path d="M-15 550Q160 770 522 526" stroke="${glint}" opacity=".65" stroke-width="2"/>
  ${lines}
  <path d="M-20 839Q182 638 550 804V960H-20Z" fill="url(#ground)" opacity=".65" stroke="${glint}" stroke-width="2"/>
  ${halos}
  <ellipse cx="246" cy="500" rx="138" ry="54" fill="url(#shade)"/>
  ${badge}</svg>`,492);
}
