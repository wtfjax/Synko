// Compile the shared Synko vector. iOS applies its own mask to a square RGB icon.
import {createRequire} from 'node:module';
import {fileURLToPath} from 'node:url';
import {resolve} from 'node:path';
import {readFileSync,writeFileSync,mkdirSync} from 'node:fs';
const deps=createRequire(process.argv[2]?resolve(process.argv[2],'package.json'):import.meta.url);
const {Resvg}=deps('@resvg/resvg-js'),{PNG}=deps('pngjs');
process.chdir(fileURLToPath(new URL('../..',import.meta.url)));
const svg=readFileSync('assets/icon.svg','utf8').replace(/<rect[^>]+fill="url\(#base\)"[^>]+\/>\s*<path d="M4 [^>]+\/>/,
  '<rect width="100" height="100" fill="url(#base)"/><path d="M0 0H100V100H0Z" fill="none" stroke="url(#shine)" stroke-width="1.2"/>');
mkdirSync('ios/Generated/icons',{recursive:true});
for(const [file,width] of Object.entries({
  'ios/App/Assets.xcassets/AppIcon.appiconset/Synko.png':1024,
  'ios/Generated/icons/AppIcon60x60@2x.png':120,
  'ios/Generated/icons/AppIcon60x60@3x.png':180,
  'ios/Generated/icons/AppIcon40x40@2x.png':80,
  'ios/Generated/icons/AppIcon40x40@3x.png':120,
  'ios/Generated/icons/AppIcon29x29@2x.png':58,
  'ios/Generated/icons/AppIcon29x29@3x.png':87,
  'ios/Generated/icons/AppIcon20x20@2x.png':40,
  'ios/Generated/icons/AppIcon20x20@3x.png':60,
})){
  const raw=new Resvg(svg,{fitTo:{mode:'width',value:width}}).render();
  const png=PNG.sync.read(raw.asPng());
  if(png.width!==width||png.height!==width||png.data.some((c,i)=>i%4===3&&c<255))throw Error('Ícone fora do tamanho ou sem fundo sólido.');
  writeFileSync(file,PNG.sync.write(png,{colorType:2}));
}
console.log('Ícone iOS com RGB opaco e dimensões verificadas.');
