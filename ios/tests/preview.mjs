// Offline UI gallery. All example events live here, outside the shipping apps.
import {readFileSync,writeFileSync,mkdirSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {createServer} from 'node:http';
process.chdir(fileURLToPath(new URL('../..',import.meta.url)));
const out='dist/iphone';
mkdirSync(out,{recursive:true});
const read=f=>readFileSync(f,'utf8');
const data=(name,type)=>'data:'+type+';base64,'+readFileSync(name).toString('base64');
const client=()=>read('ios/Generated/Synko.html');
function fixtures({page='chat',night=false,pc=false}){
  let n=0,history=[];
  const base=new Date();base.setHours(9,32,0,0);
  const make=(out,name,size=0,extra={})=>({id:(++n).toString(16).padStart(32,'0'),at:+base+n*49000,kind:size?'file':'text',
    name,out:pc?!out:out,size,s:'done',loaded:size,...extra});
  const online=!['start','pair'].includes(page);
  const address='192.168.1.24';
  const session='f'.repeat(32);
  let current={k:'state',self:pc?'Meu PC':'iPhone',peer:pc?'iPhone':'Meu PC',known:online,state:online?'online':'idle',
    mode:'Wi-Fi local',addr:address,ip:'192.168.1.12',client:false,sid:online?session:''};
  const samples=()=>[
    make(true,'Manda as fotos da viagem?'),
    make(false,'Serra da Mantiqueira.zip',187695120),
    make(true,'Synko-Voz-8s-a0821ef4.m4a',67964),
    make(true,'Pôr do sol.mov',143654912,{s:'running',loaded:103833823,rate:13333333})
  ];
  const library=()=>[
    make(false,'Roteiro de viagem.pdf',723456),
    make(true,'Áudio da trilha.m4a',67964),
    make(false,'Lista da mochila.txt',3107),make(true,'Pôr do sol.mov',143654912),make(false,'Fotos da serra.zip',187695120)
  ];
  const feed=e=>window.synkoReceive(e);
  const note=text=>feed({k:'toast',text});
  const change=fields=>{current={...current,...fields};feed({...current})};
  const reload=()=>feed({k:'sync',items:history.map(m=>({...m}))});
  const append=item=>{history.push(item);feed({k:'item',item:{...item}})};
  const events=window.previewEvents=[];
  const postMessage=raw=>{
    const msg=JSON.parse(raw);
    events.push(msg);
    switch(msg.k){
    case 'sync':
      history=online?(page==='files'?library():samples()):[];
      feed({k:'prefs',color:night?'night':'light',accent:'silver',motion:'auto'});
      reload();change({});
      if(page==='pair')change({state:'pair',code:'64180329'});
      if(['files','home','transfers'].includes(page)){act('back');act('tab:'+page)}
      if(page==='settings')act('settings');
      if(page==='more')act('more');
      break;
    case 'connect':change({state:'pair',known:false,code:'64180329',ip:msg.ip,peer:pc?'iPhone':'Android',client:!pc});break;
    case 'approve':queueMicrotask(()=>change({state:'online',known:true,sid:session,code:''}));break;
    case 'reject':change({state:'idle',known:false,sid:'',code:''});break;
    case 'wake':change({state:current.known?'online':'idle',sid:current.known?session:''});break;
    case 'disconnect':change({state:'off',sid:''});break;
    case 'forget':history=[];reload();change({known:false,state:'off',sid:''});break;
    case 'erase':history=history.filter(m=>m.s==='running'||m.s==='paused');reload();break;
    case 'text':append(make(true,msg.text));break;
    case 'pause':case 'resume':case 'cancel':{
      const m=history.find(x=>x.id===msg.id);
      if(m){m.s=msg.k==='pause'?'paused':msg.k==='cancel'?'cancelled':'running';feed({k:'item',item:{...m}})}
      break;
    }
    case 'sample':append(make(true,'Arquivo de exemplo.txt',113));break;
    case 'pick':{
      const name={folder:'Viagem.zip',audio:'Ensaio.m4a',any:'Notas.txt',document:'Mapa.pdf',photos:'Serra.heic',video:'Vídeo.mov',apk:'Aplicativo.apk'}[msg.type];
      append(make(true,name||'Exemplo.txt',232141));note('Arquivo de exemplo. Nenhum dado foi enviado.');break;
    }
    case 'voice':stopPlayback();note('O áudio é ilustrativo.');break;
    case 'image':case 'pref':break;
    default:note('Recurso disponível no aplicativo instalado.');
    }
  };
  if(pc){
    window.chrome=window.chrome||{};
    Object.defineProperty(window.chrome,'webview',{value:{postMessage,addEventListener(){}}});
  }else Object.defineProperty(window,'webkit',{value:{messageHandlers:{synko:{postMessage}}},configurable:true});
  document.addEventListener('click',e=>{
    const b=e.target.closest('button');
    if(b?.dataset.action==='mic'){e.preventDefault();e.stopImmediatePropagation();note('O microfone fica desligado na prévia.');}
  },true);
}
function screen(opts){
  const raw=opts.pc?read(out+'/Synko-PC.html'):client();
  return raw.replace('<script>const ASSETS',()=>'<script>('+fixtures.toString()+')('+JSON.stringify(opts)+');</script><script>const ASSETS');
}
const font=data('assets/Manrope.woff2','font/woff2'),icon=data('assets/synko.svg','image/svg+xml');
const shell=read('ios/tests/gallery.html').replace('@font',font).replace('@icon',icon)
  .replace('/*PAGE*/',()=>JSON.stringify(client()).replaceAll('<','\\u003c'))
  .replace('/*MOCK*/',()=>fixtures.toString());
writeFileSync(out+'/Synko-iPhone-Previa.html',shell);
if(process.argv.includes('--serve')){
  const server=createServer((req,res)=>{
    if(!/^127\.0\.0\.1:\d+$/.test(req.headers.host||'')){res.writeHead(403);res.end();return}
    const url=new URL(req.url,'http://127.0.0.1');
    if(url.pathname==='/finish'&&req.method==='POST'){
      res.writeHead(204);res.end();server.close();server.closeAllConnections();return;
    }
    if(!['/','/device','/pc'].includes(url.pathname)){res.writeHead(404);res.end();return}
    const opts={page:url.searchParams.get('page')||'chat',night:url.searchParams.has('night'),pc:url.pathname==='/pc'};
    if(!/^\w{1,20}$/.test(opts.page)){res.writeHead(400);res.end();return}
    res.writeHead(200,{'Content-Type':'text/html; charset=utf-8','Cache-Control':'no-store','Permissions-Policy':'camera=(), microphone=(), geolocation=()'});
    res.end(url.pathname==='/'?read(out+'/Synko-iPhone-Previa.html'):screen(opts));
  });
  server.listen(0,'127.0.0.1',()=>console.log('http://127.0.0.1:'+server.address().port+'/'));
  setTimeout(()=>{server.close();server.closeAllConnections()},35*60*1000).unref();
}
