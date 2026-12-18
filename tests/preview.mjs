// Página reservada a testes da interface. Só escuta no endereço do próprio PC.
// Não importa chaves, mensagens ou credenciais de aparelhos. O build não inclui este arquivo.
import http from 'node:http';
import {readFileSync} from 'node:fs';
import {fileURLToPath} from 'node:url';
const page=fileURLToPath(new URL('../dist/Synko.html',import.meta.url));
const shell=`<script>
(()=>{
  const options=new URLSearchParams(location.search),mobile=!options.has('pc');
  const dark=options.has('black');
  let id=0,seq=0;
  const emit=data=>window.synkoReceive(data);
  const stamp=new Date();stamp.setHours(10,18,0,0);
  const row=(out,name,bytes=0,options={})=>({id:(++id).toString(16).padStart(32,'0'),kind:bytes?'file':'text',out:mobile?out:!out,name,size:bytes,s:'done',at:stamp.getTime()+1000*36*seq++,...options});
  const state={k:'state',self:mobile?'POCO X5 5G':'Meu PC',peer:mobile?'Meu PC':'POCO X5 5G',mode:'Wi-Fi Direct',addr:'192.168.49.1',state:'online',known:true};
  const list=[
    row(false,'Separei as fotos da viagem.'),
    row(true,'Manda os originais por aqui?'),
    row(false,'Serra da Mantiqueira.zip',257961328),
    row(false,'Roteiro da viagem.pdf',1589785),
    row(true,'Chegaram! Vou te passar o vídeo.'),
    row(true,'Pôr do sol.mp4',82832500)
  ];
  if(options.has('active'))Object.assign(list.at(-1),{s:'running',loaded:60903141,rate:7881100});
  if(options.has('voice'))list.splice(3,3,row(true,'Recebi o arquivo!'),row(true,'Synko-Voz-8s-a0821ef4.webm',69354),row(false,'O vídeo já está a caminho.'));
  if(options.has('idle'))Object.assign(state,{known:false,state:'idle',mode:'',peer:''});
  const posted=window.posted=[];
  const post=raw=>{
    const data=JSON.parse(raw);
    if(data.k!=='password'&&data.k!=='capture')posted.push(data);
    if(data.k==='sync'){
      emit({k:'prefs',color:dark?'night':'light'});
      emit({k:'sync',items:options.has('idle')||options.has('empty')?[]:list});
      emit(state);
      if(options.has('home'))act('back');
      if(options.has('more'))act('more');
      if(options.has('settings'))act('settings');
    }
    if(data.k==='text')emit({k:'item',item:row(mobile,data.text)});
    if(data.k==='password')emit({k:'password',ok:true,customPass:!!data.value});
    if(data.k==='capture'){
      window.lastCapture=[data.type,data.seconds,data.data.length];
      emit({k:'captured',ok:true});
    }
  };
  if(mobile)window.SynkoAndroid={post};
  else{window.chrome=window.chrome||{};Object.defineProperty(window.chrome,'webview',{value:{postMessage:post,addEventListener(){}}});}
})();
</script>`;
const server=http.createServer((req,res)=>{
  if(req.method==='GET'&&req.url.split('?')[0]==='/galeria'){
    res.writeHead(200,{'Content-Type':'text/html; charset=utf-8','Cache-Control':'no-store','Permissions-Policy':'camera=(), microphone=()'});
    res.end(readFileSync(new URL('./gallery.html',import.meta.url)));return;
  }
  if(req.method!=='GET'||req.url.split('?')[0]!=='/'){res.writeHead(404);res.end();return;}
  res.writeHead(200,{'Content-Type':'text/html; charset=utf-8','Cache-Control':'no-store','Permissions-Policy':'camera=(), microphone=()'});
  res.end(readFileSync(page,'utf8').replace('<script>const ASSETS=',shell+'<script>const ASSETS='));
});
server.listen(0,'127.0.0.1',()=>console.log('QA '+server.address().port));
process.stdin.on('data',bytes=>{if(bytes.toString().trim()==='fim')server.close(()=>process.exit(0))});
setTimeout(()=>server.close(()=>process.exit(0)),3600*1000).unref();
