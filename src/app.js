'use strict';
const $=(sel,root=document)=>root.querySelector(sel);
const $$=(sel,root=document)=>Array.from(root.querySelectorAll(sel));
const app=$('#app'),home=$('#home'),chat=$('#conversation'),dialog=$('#overlay'),html=document.documentElement;
const iphone=/*IPHONE*/false,android=!!window.SynkoAndroid;
const universal=/*UNIVERSAL*/false;
const pcProfile=/*IPHONE_PC*/false;
const narrow=matchMedia(iphone?'all':'(max-width: 739px)'),motionPref=matchMedia('(prefers-reduced-motion: reduce)');
const phone=iphone||android,nativeKit=universal&&!phone&&!!window.webkit?.messageHandlers?.synko,desktop=!phone&&(nativeKit||!!window.chrome?.webview);
let iconPC=phone?'laptop':'smartphone';
const iconMe=phone?'smartphone':'laptop';
const esc=x=>String(x??'').replace(/[&<>'"]/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;',"'":'&#39;','"':'&quot;'}[c]));
const norm=s=>s.normalize('NFD').replace(/[\u0300-\u036f]/g,'').toLowerCase();
const ico=(name,size=21,cls='')=>`<svg width="${size}" height="${size}" aria-hidden="true" class="icon ${cls}"><use href="#i-${name}"></use></svg>`;
const btn=(a,label,body,cls='',attrs='')=>`<button type="button" class="${cls}" data-action="${esc(a)}" aria-label="${esc(label)}" title="${esc(label)}" ${attrs}>${body}</button>`;
const tool=(a,label,i,cls='',size=21)=>btn(a,label,ico(i,size),'tool '+cls);
const action=(a,label,i,cls='secondary',attrs='')=>btn(a,label,(i?ico(i,18):'')+esc(label),cls,attrs);
const row=(a,label,i,sub='',cls='')=>btn(a,label,ico(i,20)+`<span>${esc(label)}${sub?`<small>${esc(sub)}</small>`:''}</span>`+ico('chevron-right',17),'actionRow '+cls);
const empty=(i,title,desc)=>`<div class="empty"><span>${ico(i,27)}</span><strong>${esc(title)}</strong><p>${esc(desc)}</p></div>`;
const avatar=(i=iconPC,live=false,cls='',tone='purple')=>`<span class="avatar ${tone} ${cls}">${ico(i,cls==='huge'?38:25)}${live?'<i class="online"></i>':''}</span>`;
const formatTime=n=>new Date(n).toLocaleTimeString('pt-BR',{hour:'2-digit',minute:'2-digit'});
function day(n){
  const stamp=new Date(n),now=new Date();
  if(stamp.toDateString()===now.toDateString())return 'Hoje';
  now.setDate(now.getDate()-1);
  return now.toDateString()===stamp.toDateString()?'Ontem':stamp.toLocaleDateString('pt-BR');
}
function size(n) {
  n=Math.max(0,Number(n)||0);
  const i=Math.min(3,Math.max(0,Math.floor(Math.log(n||1)/Math.log(1024))));
  return (n/1024**i).toLocaleString('pt-BR',{maximumFractionDigits:i?1:0})+' '+['B','KB','MB','GB'][i];
}
const online=()=>state.state==='online';
const pendingPair=()=>state.state==='pair'&&typeof state.code==='string'&&/^\d{8}$/.test(state.code);
const active=m=>['queued','waiting','running','paused'].includes(m.s);
const files=()=>items.filter(m=>m.kind==='file');
const hasThread=()=>state.known||online()||items.length;
const peerName=()=>state.peer||(universal?'Outro aparelho':iphone?'Outro aparelho':phone?'Meu PC':'Celular');
const ownName=()=>state.self||(iphone?'iPhone':phone?'Android':'Meu PC');
let state={state:'starting'}, devices=[], items=[],scan=false,opened=false,tab='home',fileFilter='all',transferFilter='active';
let sheet='',selectedId='',confirming='',draft='',manual='',timer,first=true,reading=false,searchIndex=0,searchHits=[];
let prefs={color:'light',accent:'silver',motion:'auto'};
let navTab='',tabScroll={},trayEnabled=false;
let alerts=true,alertPreviews=false,alertsBlocked=false;
/*CONTROLS*/
const previews=new Map(),requested=new Set();
html.dataset.platform=iphone?'ios':phone?'android':'windows';
function post(k,data={}) {
  const payload=JSON.stringify({k,...data,...((iphone||universal)&&state.sid?{sid:state.sid}:{})});
  if(iphone||nativeKit)window.webkit.messageHandlers.synko.postMessage(payload);
  else if(phone)window.SynkoAndroid.post(payload);
  else if(desktop&&!nativeKit)window.chrome.webview.postMessage(payload);
  else toast('Abra o Synko instalado para usar a conexão.');
}
function toast(text) {
  clearTimeout(timer);
  let t=$('#toast');
  if(dialog.open){
    if(!$('.dialogToast',dialog))dialog.insertAdjacentHTML('afterbegin','<div class="dialogToast" role="status"></div>');
    t=$('.dialogToast',dialog);
  }
  t.innerHTML=ico('info',19)+'<span>'+esc(text)+'</span>';
  t.classList.add('visible');timer=setTimeout(()=>t.classList.remove('visible'),4200);
}
function theme(){
  html.dataset.theme=prefs.color==='night'?'night':'light';
  html.dataset.accent=prefs.accent;
  html.classList.toggle('reduce',prefs.motion==='off'||motionPref.matches);
  $('meta[name=theme-color]').content=prefs.color==='night'?'#000000':'#f8f9fb';
}
function modal(name,title,content='',cls=''){
  if(recording)discardVoice();
  if(sheet==='camera'&&name!=='camera')releaseCamera();
  sheet=name;
  dialog.innerHTML=`<div class="modalHead"><h2 id="modal-title" tabindex="-1">${esc(title)}</h2>${name==='pair'?'':tool('close','Fechar','x')}</div>${content}`;
  dialog.className='modal modal-'+name+' '+cls;
  if(!dialog.open){
    try{dialog.showModal();delete dialog.dataset.fallback;app.inert=false;}
    catch(err){
      // A WebView that is being resumed can temporarily reject showModal.
      // Keep the comparison and both explicit choices available in the page.
      if(name!=='pair')throw err;
      dialog.setAttribute('open','');
      dialog.dataset.fallback='pair';
      app.inert=true;
    }
  }
  dialog.scrollTop=0;$('#modal-title').focus({preventScroll:true});
}
function close(){
  if(sheet==='camera')releaseCamera();
  if(dialog.open){
    if(typeof dialog.close==='function')dialog.close();else dialog.removeAttribute('open');
  }
  if(dialog.dataset.fallback){delete dialog.dataset.fallback;app.inert=false;}
  sheet='';selectedId='';dialog.replaceChildren();
}
function page() {
  app.classList.toggle('opened',opened);
  chat.inert=narrow.matches&&!opened;home.inert=narrow.matches&&opened;
}
function scrollEnd(){
  const box=$('.thread');if(box)box.scrollTop=box.scrollHeight;
}
function resize(){
  const t=$('#message');if(!t)return;
  t.style.height='auto';t.style.height=Math.min(104,t.scrollHeight)+'px';
  t.placeholder='Digite uma mensagem';
  $('.composer').classList.toggle('writing',!!t.value.trim());
  $('.sendBtn').disabled=!!recording||!t.value.trim();
  $('.sendBtn').tabIndex=t.value.trim()?0:-1;
}
function hero(){
  const ready=online(),off=state.state==='off';
  const title=ready?'Conectado':off?'Desconectado':pcProfile?'Conectar iPhone':iphone?(state.state==='connecting'?'Conectando…':'Conectar'):state.building?'Criando rede…':state.direct?'Wi-Fi Direct':phone?'Conectar ao PC':'Conectar celular';
  const sub=ready?state.mode:pcProfile?'Perfil separado no PC':iphone?(state.known?peerName():'Sem internet ou cabo'):state.direct?'Rede ativa':phone?'Wi-Fi local ou direto':'Na mesma rede Wi-Fi';
  const cta=ready?'Detalhes':off?'Ativar':pcProfile?'Conectar por IP':phone?'Ver opções':'Procurar';
  return btn(ready?'device':off?'wake':pcProfile?'manual':phone?'connect':'scan',cta,
    `<span class="orbits"><i></i><i></i><i></i><b></b></span><img alt="" class="connectArt" src="${ASSETS.link}">
      <span class="heroCopy"><strong>${title}</strong><span>${esc(sub)}</span><span class="heroCta">${ico(ready?'link-2':off?'power':phone?'wifi':'radar',17)}${cta}</span></span>`,'hero');
}
function deviceRow() {
  if(!hasThread())return '';
  const m=items.at(-1);
  return btn('chat',peerName(),`${avatar(iconPC,online())}<span class="deviceWords"><span class="deviceTitle"><strong class="clip">${esc(peerName())}</strong>
    <time>${m?formatTime(m.at):''}</time></span><span class="deviceLast">${m?.out&&m.s==='done'?ico('check-check',15,'ticks'):''}
    <span class="clip">${m&&isVoice(m)?ico('mic',14)+'Áudio · '+durationLabel(Number(voiceName.exec(m.name)[1])):(m?.kind==='file'?ico('paperclip',14):'')+esc(m?m.name:online()?'Iniciar conversa':'Conversar')}</span></span></span>`,'deviceRow selected');
}
function discovered(){
  if(phone||online())return '';
  let html='';
  if(state.state==='off')return action('wake','Ativar busca','radar','secondary full');
  if(state.state==='connecting'||state.state==='pair')return `<div class="nearStatus">${ico('link-2',18)} Conectando a ${esc(state.ip)}…</div>`;
  if(devices.length)html=devices.map(d=>btn('join:'+d.ip,'Conectar a '+d.name,`${avatar('smartphone',false,'tiny','blue')}<span class="deviceWords"><strong class="clip">${esc(d.name)}</strong><small>${esc(d.ip)}</small></span>${ico('arrow-right',20)}`,'nearDevice foundDevice')).join('');
  else html=`<div class="nearStatus">${ico(scan?'radar':'wifi',19,scan?'scanGlow':'')}<span>${scan?'Buscando celulares…':'Abra o Synko no celular.'}</span></div>`;
  return html;
}
function nearby(){
  const root=$('#nearList');if(root)root.innerHTML=discovered();
}
function homeMain(){
  if(universal)return universalHome();
  if(iphone)return iphoneHome();
  const off=state.state==='off',error=state.error;
  if(pcProfile&&!online())return iphonePcHome();
  const heading=hasThread()?'Conversas':phone?'Receber conexão':'Na rede';
  const addr=state.direct?state.groupIp:state.addr;
  return hero()+`<div class="sectionHead"><h1>${heading}</h1>${online()?tool('search','Buscar mensagens','search'):!phone?tool('scan','Atualizar','refresh-cw'):''}</div>`+deviceRow()+
    (online()?`<div class="quick-links">${row('attach','Enviar arquivo','paperclip')+row('downloads','Abrir downloads','folder-down')}</div>`:
    phone?`<div class="localCard">
    <div class="eyebrow">${ico(off?'wifi-off':'wifi',17)}${off?'Conexão desativada':state.state==='starting'?'Iniciando…':state.direct?'Rede direta ativa':'Endereço do celular'}</div>
    ${!off?`<strong class="localAddr">${esc(addr||'Aguardando Wi-Fi')}</strong>`:''}
    <p>${off?'Ative a conexão para que o PC encontre este aparelho.':state.direct?'Conecte o PC à rede criada aqui.':'Abra o Synko no computador e selecione este celular. Se ele não aparecer, use o endereço acima.'}</p>
    ${off?action('wake','Ativar conexão','power','primary full'):state.direct?action('details','Ver rede e senha','wifi','secondary full'):''}
    </div>${!off&&!state.direct?row('direct-help','Usar Wi-Fi Direct','radio','Sem roteador'):''}`:
    `${hasThread()?'<h3 class="subhead">Na rede</h3>':''}<div id="nearList">${discovered()}</div>
     ${state.state==='connecting'?action('disconnect','Cancelar tentativa','x','secondary full'):action('manual','Conectar por IP','keyboard','secondary full')}
     ${row('direct-help','Sem roteador','radio','Usar a rede Wi-Fi Direct do celular')}`)+
    (error?`<div class="errorBox" role="alert">${esc(error)}</div>`:'');
}
function tabs(filter,opts,val) {
  return `<div class="tabs">${opts.map(([key,name])=>btn(filter+':'+key,name,esc(name),key===val?'on':'',`aria-pressed="${key===val}"`)).join('')}</div>`;
}
function filesPage(){
  const list=files().filter(m=>m.s==='done'&&(fileFilter==='all'||m.out===(fileFilter==='sent'))).reverse();
  return `<div class="sectionHead"><h1>Arquivos</h1>${tool('downloads',iphone?'Arquivos recebidos':'Abrir downloads','folder-down')}</div>
    ${tabs('ff',[['all','Todos'],['received','Recebidos'],['sent','Enviados']],fileFilter)}
    <div class="flatFiles">${list.map(fileRow).join('')||empty('folder','Sem arquivos aqui','Os arquivos concluídos aparecem nesta lista.')}</div>`;
}
function transferPage(){
  const all=files().reverse(),arr=all.filter(m=>transferFilter==='active'?active(m):transferFilter==='done'?m.s==='done':!active(m)&&m.s!=='done');
  return `<div class="sectionHead"><h1>Transferências</h1></div>
    ${tabs('tf',[['active','Ativas'],['done','Concluídas'],['other','Outras']],transferFilter)}
    <div class="xList">${arr.map(m=>`<div class="xItem"><div class="xTitle">${ico(m.out?'arrow-up-right':'arrow-down-left',16)} <span class="clip">${esc(status(m))}</span><time>${formatTime(m.at)}</time></div>${active(m)?progress(m):fileRow(m)}</div>`).join('')||empty('check-check','Nada por aqui','Acompanhe os envios e recebimentos desta conversa.')}</div>`;
}
const navLinks=[['home','message-circle','Conversas'],['transfers','arrow-up-down','Transferências'],['files','folder','Arquivos']];
function renderHome() {
  if(!navTab){
    home.innerHTML=`<header class="homeTop"><div class="brand"><img alt="" width="36" height="36" src="${ASSETS.logo}">Synko</div>
      ${tool('settings','Ajustes','settings','disc settingsBtn',21)}</header>
      <div id="homeBody"></div>
      <div class="dock"><nav class="bottomNav glass" aria-label="Seções">
        <i class="navLens glass"></i>${navLinks.map(([key,i,title])=>btn('tab:'+key,title,`<span>${ico(i,22)}${key==='transfers'?'<b id="fileCount" hidden></b>':''}</span><span>${title}</span>`)).join('')}
      </nav></div>`;
  }
  const body=$('#homeBody'),changed=navTab!==tab;
  if(navTab)tabScroll[navTab]=body.scrollTop;
  const content=tab==='home'?homeMain():tab==='transfers'?transferPage():filesPage();
  body.innerHTML=`<section class="page ${tab}">${content}</section>`;
  body.scrollTop=tabScroll[tab]||0;
  const count=files().filter(active).length, badge=$('#fileCount');
  badge.hidden=!count;badge.textContent=String(count);
  if(changed){
    const to=navLinks.findIndex(t=>t[0]===tab),from=navLinks.findIndex(t=>t[0]===navTab);
    const nav=$('.bottomNav');
    nav.style.setProperty('--selected',to);
    $$('button',nav).forEach((button,index)=>{
      button.classList.toggle('chosen',index===to);
      if(index===to)button.setAttribute('aria-current','page');else button.removeAttribute('aria-current');
    });
    if(navTab){
      const dir=to>from?1:-1;
      playMotion($('.page',body),[{opacity:.15,transform:`translateX(${dir*22}px)`},{opacity:1,transform:'none'}],310);
      playMotion($('.navLens'),[{scale:'1'},{scale:'1.15 .91',offset:.34},{scale:'.96 1.045',offset:.72},{scale:'1'}],470,'ease-in-out');
    }
    navTab=tab;
  }
}
function status(m){
  return ({waiting:'Enviando',queued:'Na fila',paused:'Em pausa',running:m.out?'Enviando':'Recebendo',cancelled:'Cancelado',failed:'Interrompido',done:m.out?'Enviado':'Recebido'})[m.s]||'';
}
function fileType(m) {
  if(isVoice(m))return ['audio-lines','song'];
  const ext=m.name.split('.').pop().toLowerCase();
  if(/^(jpg|jpeg|png|webp|gif|heic|bmp|avif)$/.test(ext))return ['file-image','photos'];
  if(/^(mp4|avi|mov|mkv|m4v|webm|3gp)$/.test(ext))return ['file-video','video'];
  if(/^(mp3|m4a|opus|wav|aac|flac|ogg|wma)$/.test(ext))return ['music','song'];
  if(/^(zip|rar|gz|7z|tar)$/.test(ext))return ['file-archive','folder'];
  if(/^(apk|apks|xapk)$/.test(ext))return ['package','apk'];
  if(ext==='pdf')return ['file-text','pdf'];
  return ['file-text','file'];
}
function thumb(m) {
  const [i,type]=fileType(m),data=previews.get(m.id);
  return `<span class="fileIcon ${type}">${data?`<img src="${data}" alt="">`:type==='pdf'?'<span>PDF</span>':ico(i,24)}</span>`;
}
function fileRow(m){
  return btn('file:'+m.id,m.name,`${thumb(m)}<span class="fileWords"><strong class="clip">${esc(m.saved||m.name)}</strong><small>${size(m.size)} · ${status(m)}</small></span>${ico('chevron-right',17)}`,'flatFile');
}
function progress(m) {
  const ratio=m.size?Math.min(1,Math.max(0,m.loaded||0)/m.size):0,paused=m.s==='paused';
  const pct=Math.floor(ratio*100);
  return `<div class="transfer"><div class="transferLine">${thumb(m)}
    <div class="fileWords"><strong class="clip" title="${esc(m.name)}">${esc(m.name)}</strong><small>${size(m.loaded)} de ${size(m.size)}</small></div>
    ${m.s==='queued'?'':tool((paused?'resume:':'pause:')+m.id,paused?'Retomar':'Pausar',paused?'play':'pause','jobAction',17)}
    ${tool('cancel:'+m.id,'Cancelar transferência','x','jobCancel',17)}</div>
    <div class="trackRow"><div class="track" role="progressbar" aria-label="${esc(m.name)}" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${pct}"><i style="transform:scaleX(${ratio})"></i></div><b>${pct}%</b></div></div>`;
}
function stamp(m){
  return `<span class="stamp"><time>${formatTime(m.at)}</time>${m.s==='failed'||m.s==='cancelled'?ico('circle-alert',15):m.out?ico(m.s==='done'?'check-check':'clock-3',16):''}</span>`;
}
function bubble(m){
  const cls='bubble '+(m.out?'mine':'theirs');
  if(m.kind==='text')return `<div class="${cls} kind-text" dir="auto"><span>${messageText(m.name)}</span> ${stamp(m)}</div>`;
  if(active(m))return `<div class="${cls} transferWrap">${progress(m)}<div class="beneath"><span>${ico(m.out?'arrow-up-right':'arrow-down-left',15)}${status(m)}${m.s==='running'&&m.rate>0?' · '+size(m.rate)+'/s':''}</span>${stamp(m)}</div></div>`;
  if(isVoice(m)&&m.s==='done')return voiceCard(m,cls);
  const file=btn('file:'+m.id,'Ver '+(m.saved||m.name),`${thumb(m)}<span class="fileWords"><strong class="clip">${esc(m.saved||m.name)}</strong><small>${status(m)} · ${size(m.size)}</small></span>${ico(m.s==='done'?'eye':'info',20,'fileAddress')}`,'fileInside');
  const photo=previews.get(m.id);
  return `<div class="${cls} fileBubble">${photo?btn('file:'+m.id,'Ampliar foto',`<img src="${photo}" alt="">`,'photoTile'):''}${file}${stamp(m)}</div>`;
}
function message(m,prev){
  const same=prev&&m.out===prev.out&&m.at-prev.at<60000,sameDay=prev&&day(prev.at)===day(m.at);
  return `${sameDay?'':`<div class="datePill">${day(m.at)}</div>`}<div class="message ${m.out?'sent':'received'}${same&&sameDay?' near':''}" data-id="${m.id}">${card(m)}</div>`;
}
function joined(){
  return `<div class="joined">${avatar(iconPC,false,'huge')}<span>${ico('link-2',20)}</span>${avatar(iconMe,false,'huge','teal')}</div>`;
}
function emptyThread(){
  return `<div class="noChat">${joined()}<h2>${online()?'Dispositivos conectados':'Conversa com '+esc(peerName())}</h2>
    <p>${online()?'Escreva uma mensagem ou use o botão + para enviar arquivos.':'Abra o Synko nos dois aparelhos para voltar a conversar.'}</p>
    ${online()?action('attach','Enviar arquivo','paperclip','primary'):''}</div>`;
}
function welcome(){
  if(universal)return universalWelcome();
  if(iphone)return iphoneWelcome();
  if(pcProfile)return iphonePcWelcome();
  return `<div class="welcome"><div class="startBox"><div class="welcomeArt"><img alt="" src="${ASSETS.link}"></div>
    <h1>${phone?'Conecte seu computador':'Conecte seu celular'}</h1>
    <p>${phone?'Abra o Synko no Windows e escolha este aparelho.':'Deixe o Synko aberto no Android e escolha o celular na lista ao lado.'}</p>
    <div class="steps">${ico('wifi',19)}<span>Use o mesmo Wi-Fi nos dois aparelhos.</span>${ico('shield-check',19)}<span>Compare e confirme o código em ambas as telas.</span></div>
    ${action(phone?'connect':'manual',phone?'Ver conexão':'Conectar por IP',phone?'wifi':'keyboard','primary')}
    ${btn('direct-help','Como usar sem roteador','Como usar sem roteador','textlink')}</div></div>`;
}
function renderChat(){
  stopMedia();
  if(!hasThread()){
    chat.innerHTML=welcome();opened=false;page();return;
  }
  const connected=online();
  chat.innerHTML=`<header class="chatTop">${tool('back','Voltar às conversas','arrow-left','backBtn',23)}
    ${btn('device','Detalhes de '+peerName(),`${avatar(iconPC,connected)}<span class="identity"><strong class="clip">${esc(peerName())}</strong>
      <span class="status ${connected?'':'offline'}"><i></i>${connected?'Conectado<b>·</b>'+esc(state.mode):'Desconectado'}</span></span>`,'deviceHeader')}
    <div class="chatActions">${tool('search','Buscar na conversa','search')+tool('device','Mais opções','ellipsis-vertical','moreButton')}</div></header>
    <div class="searchChat" hidden><div class="searchBox">${ico('search',17)}<input type="search" id="query" maxlength="100" aria-label="Buscar mensagem" placeholder="Buscar mensagem">${tool('search-off','Fechar busca','x')}</div>
    <small id="found"></small>${tool('prev','Anterior','chevron-up')+tool('next','Próxima','chevron-down')}</div>
    <div class="thread" tabindex="0" aria-label="Mensagens"><div class="threadIn">${items.length?items.map((m,i)=>message(m,items[i-1])).join(''):emptyThread()}</div></div>
    ${connected?composer():
    `<footer class="composer disconnected"><span>${ico('wifi-off',20)} Desconectado</span>${action('wake',phone?'Ver conexão':'Reconectar',null,'primary')}</footer>`}`;
  page();resize();scrollEnd();requestAnimationFrame(scrollEnd);
}
function refreshThread(){
  const root=$('.threadIn');if(!root)return;
  const el=$('.thread'),follow=el.scrollHeight-el.scrollTop-el.clientHeight<100;
  root.innerHTML=items.length?items.map((m,i)=>message(m,items[i-1])).join(''):emptyThread();
  if(follow)scrollEnd();
}
function patchMessage(m,isNew){
  const root=$('.threadIn');if(!root)return;
  const el=$('.thread'),follow=el.scrollHeight-el.scrollTop-el.clientHeight<100;
  const node=$(`[data-id="${m.id}"]`,root);
  if(node)node.innerHTML=card(m);
  else if(isNew){
    $('.noChat',root)?.remove();
    root.insertAdjacentHTML('beforeend',message(m,items[items.length-2]));
    arrival(root.lastElementChild,m.out);
  }
  if(follow||isNew&&m.out)scrollEnd();
}
function requestPhotos(){
  for(const m of items.slice(-50)){
    if(m.kind==='file'&&m.s==='done'&&!m.expired&&fileType(m)[1]==='photos'&&!requested.has(m.id)){
      requested.add(m.id);post('image',{id:m.id,large:false});
    }
  }
}

function pair(){
  if(!pendingPair())return;
  const code=state.code,approved=confirming===code||state.approved===true;
  modal('pair','Confirmar conexão',`<div class="centerCopy">
    ${joined()}<h3>${esc(peerName())}</h3>
    ${approved?`<p class="waitingFor" role="status">${ico('clock-3',17)} Aguardando o outro aparelho…</p>`:'<p>Compare os oito dígitos nas duas telas.</p>'}</div>
    <div class="verifyCode" dir="ltr" aria-label="Código de comparação">${code.slice(0,4)} ${code.slice(4)}</div>
    <p class="hint">Após a confirmação, os aparelhos poderão trocar arquivos automaticamente com o Synko aberto.</p>
    <div class="actions">${action('reject',approved?'Cancelar':'Recusar',null)}
    ${approved?'':action('approve','Código igual','check','primary')}</div>`);
}
// Acknowledge only a complete, visible code with a way to refuse it. The
// Android activity will provide a native prompt if the page cannot do so.
function pairDisplayed(){
  if(!pendingPair()||sheet!=='pair'||!dialog.open)return false;
  const label=$('.verifyCode',dialog);
  if(!label||label.textContent!==state.code.slice(0,4)+' '+state.code.slice(4)||
    !$('[data-action="reject"]',dialog)||(!state.approved&&!$('[data-action="approve"]',dialog)))return false;
  const r=label.getBoundingClientRect(),m=dialog.getBoundingClientRect();
  return r.width>0&&r.height>0&&r.top>=Math.max(0,m.top)&&r.bottom<=Math.min(window.innerHeight,m.bottom)&&
    r.left>=0&&r.right<=window.innerWidth&&label.scrollWidth<=label.clientWidth+1;
}
function connectionOptions(){
  if(universal)return universalOptions();
  if(iphone)return iphoneOptions();
  modal('connect','Conectar ao PC',`<p class="hint">No computador, abra o Synko e selecione <b>${esc(ownName())}</b>. Confira o código nos dois aparelhos.</p>
    <div class="localCard"><div class="eyebrow">${ico('wifi',17)} Endereço do celular</div>
    <strong class="localAddr">${esc(state.groupIp||state.addr||'Aguardando Wi-Fi')}</strong></div>
    <div class="options">${row('wifi','Abrir Wi-Fi','wifi','Use a mesma rede do computador')}
    ${state.direct?row('details','Dados da rede direta','radio'):row('direct-help','Usar Wi-Fi Direct','radio','Criar uma rede sem roteador')}
    ${state.state==='off'?row('wake','Ativar conexão','power'):row('disconnect','Desativar conexão','power','','last')}</div>`);
}
function directHelp(){
  if(universal)return universalHelp();
  if(iphone)return iphoneHelp();
  if(phone)modal('direct','Wi-Fi Direct',`<p class="hint">Crie uma rede temporária no celular. No menu Wi-Fi do Windows, escolha a rede e digite a senha que aparecerá aqui.</p>
    <div class="options">${passwordRow()}</div>
    <p class="hint block">O Android pode pedir acesso a dispositivos próximos. Trocar de rede pode interromper o acesso à internet.</p>
    ${state.direct?action('details','Ver rede e senha','wifi','primary full'):online()?action('disconnect','Desconectar primeiro','unlink','secondary full'):action('direct',state.building?'Criando rede…':'Criar rede direta','radio','primary full',state.building?'disabled':'')}`);
  else modal('direct','Usar sem roteador',`<ol class="guide"><li>No Android, abra o Synko e escolha <b>Usar Wi-Fi Direct</b>.</li>
    <li>Em <b>Senha da rede</b>, você pode escolher sua senha. Toque em <b>Criar rede direta</b>.</li><li>Conecte o Windows à rede que aparece no celular.</li>
    <li>Volte ao Synko e escolha o celular ou use o endereço exibido nele.</li></ol>${action('wifi','Abrir Wi-Fi do Windows','wifi','primary full')}`);
}
function passwordRow(){
  return row('password','Senha da rede','key-round',state.customPass?'Personalizada':'Automática · 10 caracteres');
}
let passReturn='';
function passwordSheet(){
  if(sheet!=='password')passReturn=sheet;
  modal('password','Senha do Wi-Fi Direct',`<p class="hint">${state.direct||state.building?'A mudança só vale para a próxima rede. A conexão atual continua funcionando.':'A senha será usada nas próximas redes que você criar neste celular.'}</p>
    <label class="ipField" for="newKey">Nova senha</label>
    <div class="keyField"><input type="password" id="newKey" autocomplete="new-password" autocapitalize="none" spellcheck="false" placeholder="Pelo menos 8 caracteres" aria-describedby="passHint keyError">
      ${tool('reveal','Mostrar senha','eye','reveal',19)}</div>
    <p class="hint" id="passHint">Use de 8 a 63 caracteres. Valem letras sem acento, números e símbolos.</p>
    <p class="fieldError" id="keyError" role="alert"></p>
    ${action('save-key','Salvar senha','check','primary full')+action('auto-key','Usar senha automática','shuffle','secondary full')}
    <p class="hint center">No modo automático, cada rede recebe uma senha de 10 caracteres.</p>`);
}
function checkPassword(key){
  return /^[\x20-\x7e]{8,63}$/.test(key)&&key.trim()===key;
}
function saveKey(auto){
  const input=$('#newKey'),value=auto?'':input.value;
  if(!phone||sheet!=='password')return;
  if(!auto&&!checkPassword(value)){
    $('#keyError').textContent='Use de 8 a 63 caracteres sem acentos ou espaços nas pontas.';input.focus();return;
  }
  $$('[data-action$="-key"]',dialog).forEach(b=>b.disabled=true);
  input.value='';post('password',{value});
}
function afterPassword(data){
  if(sheet!=='password')return;
  if(!data.ok){
    $('#keyError').textContent='O Android não conseguiu salvar a senha. Tente novamente.';
    $$('[data-action$="-key"]',dialog).forEach(b=>b.disabled=false);return;
  }
  state.customPass=data.customPass;
  if(passReturn==='direct'||passReturn==='network')directHelp();else settings();
  toast((data.customPass?'Senha salva.':'Senha automática ativada.')+(state.direct||state.building?' A mudança vale para a próxima rede.':''));
}
function showNetwork(data){
  if(!data.ssid){close();toast('A rede Wi-Fi Direct ainda não está ativa.');return;}
  modal('network','Rede Wi-Fi Direct',`<p class="hint">Escolha esta rede no Wi-Fi do outro aparelho. Mantenha o Synko aberto.</p>
    <div class="localCard credentials"><small>Nome da rede</small><strong>${esc(data.ssid)}</strong><small>Senha desta rede</small><strong dir="ltr">${esc(data.pass)}</strong>
    <small>Endereço do celular</small><strong>${esc(data.addr)}</strong></div>
    ${row('password','Alterar senha','key-round','Para a próxima rede')+action('close','Entendi','check','primary full')}
    ${action('direct-off','Encerrar rede','power','secondary full')}`);
}
function manualConnect(){
  if(universal)return universalManual();
  if(iphone)return iphoneManual();
  if(pcProfile&&state.state==='connecting'){toast('A conexão já está em andamento.');return;}
  modal('manual','Conectar por IP',`<p class="hint">Use o endereço exibido no Synko do celular.</p>
    <label class="ipField">Endereço do celular<input id="addr" type="text" inputmode="decimal" autocomplete="off" maxlength="15" value="${esc(manual||state.ip||'')}" placeholder="192.168.0.10"></label>
    <p id="ipError" role="status"></p>
    ${action('ipgo','Conectar','arrow-right','primary full')}`);
  $('#addr').focus();$('#addr').select();
}
function attachments(){
  modal('attach','Enviar anexo',attachmentBody(),'bottomSheet');
}
function fileInfo(m) {
  if(!m)return;
  selectedId=m.id;
  const picture=!m.expired&&fileType(m)[1]==='photos'&&m.s==='done',generated=m.out&&/^Synko-(Windows|Android|iPhone|Mac|Linux)-[a-f0-9]{6}\.txt$/.test(m.name);
  modal('file','Detalhes do arquivo',`<div class="fileInfo">${picture?`<img class="largePhoto" alt="" ${previews.has(m.id)?'src="'+previews.get(m.id)+'"':'hidden'}>`:thumb(m)}
    <h3>${esc(m.saved||m.name)}</h3><p>${size(m.size)} · ${day(m.at)} às ${formatTime(m.at)}</p>
    <p>${status(m)}${m.s==='done'&&!m.out?(iphone?' em No Meu iPhone › Synko':pcProfile?' em Downloads/Synko-iPhone':' em Downloads/Synko'):''}</p></div>
    ${m.sha?`<div class="verified">${ico('shield-check',17)} Conteúdo conferido</div><details class="hash"><summary>SHA-256</summary><code>${esc(m.sha)}</code></details>`:''}
    ${m.s!=='done'?'<p class="hint">Para reenviar, escolha o arquivo novamente.</p>':generated?'<p class="hint">Arquivo gerado para testar o envio.</p>':
    iphone?iphoneFileActions(m):action('view:'+m.id,phone?'Abrir arquivo':'Mostrar na pasta',phone?'square-arrow-up-right':'folder-open','primary full')}`);
  if(picture)post('image',{id:m.id,large:true});
}
function traySetting(){
  if(!desktop||nativeKit)return '';
  return '<h3 class="settingTitle">Windows</h3>'+btn('tray','Manter em segundo plano',
    `<span>Manter em segundo plano<small>Ao fechar a janela, o Synko continua na área de notificação, ao lado do relógio. Clique com o botão direito no ícone para sair.</small></span><i class="toggle ${trayEnabled?'on':''}"></i>`,
    'settingRow traySetting','role="switch" aria-checked="'+trayEnabled+'"');
}
function alertSummary(){
  if(!alerts)return 'Desativadas neste aparelho';
  if(alertsBlocked)return state.platform==='Linux'?'Serviço indisponível':'Permissão necessária';
  return alertPreviews?'Com prévia de mensagens e arquivos':'Conteúdo oculto';
}
function notificationSettings(){
  const toggle=(key,label,help,on)=>btn(key,label,
    `<span>${label}<small>${help}</small></span><i class="toggle ${on?'on':''}"></i>`,
    'settingRow notificationSetting','role="switch" aria-checked="'+on+'"');
  const blocked=alertsBlocked&&alerts;
  const system=iphone?'iPhone':android?'Android':state.platform==='Mac'?'Mac':'sistema';
  let hint=iphone?'Mantenha o Synko em primeiro plano. A conexão local pausa quando você sai do app.':
    android?'Mantenha a conexão ativa. Remover o Synko dos apps recentes encerra a conexão.':
    desktop&&!nativeKit?'Para receber com a janela fechada, ative “Manter em segundo plano” nos ajustes do Synko.':
    'Mantenha o Synko aberto ou minimizado para receber.';
  if(blocked)hint=state.platform==='Linux'?
    'O serviço de notificações do Linux não respondeu. Confira os ajustes do sistema e teste de novo.':
    `Permita as notificações do Synko nos ajustes do ${system}. As transferências continuam funcionando.`;
  modal('notifications','Notificações',
    toggle('alerts','Avisar ao receber','Quando chegar uma mensagem ou um arquivo terminar de ser salvo.',alerts)+
    (alerts?toggle('previews','Mostrar prévias','Exibe o texto ou o nome do arquivo na notificação deste aparelho.',alertPreviews):'')+
    `<p class="hint block">${alerts?hint:'Os avisos de novas mensagens e arquivos estão desativados neste aparelho.'}</p>`+
    (alerts?(blocked&&phone?action('notification-settings','Abrir ajustes do '+system,'bell','primary full'):
      action('notification-test','Testar notificação','bell','primary full')):'')+
    action('settings','Voltar aos ajustes',null,'secondary full'));
}
function updateAlerts(enabled,preview,blocked){
  if(alerts===enabled&&alertPreviews===preview&&alertsBlocked===blocked)return;
  alerts=enabled;alertPreviews=preview;alertsBlocked=blocked;
  if(sheet==='notifications')notificationSettings();
  else if(sheet==='settings'){
    const sub=$('[data-action="notifications"] small',dialog);
    if(sub)sub.textContent=alertSummary();
  }
}
function settings(){
  modal('settings','Ajustes',`<div class="self">${avatar(iconMe,false,'','blue')}<div><strong>${esc(ownName())}</strong><p>Este dispositivo</p></div></div>
    <h3 class="settingTitle">Aparência</h3>
    <div class="themes">${[['light','Claro','sun'],['night','Preto','moon']].map(([k,t,i])=>btn('color:'+k,t,ico(i)+t+(prefs.color===k?ico('circle-check',18):''),prefs.color===k?'active':'',`aria-pressed="${prefs.color===k}"`)).join('')}</div>
    <div class="settingRow"><span>Cor de destaque</span><div class="dots">${[['silver','Prata'],['graphite','Grafite'],['pearl','Pérola']].map(([k,t])=>btn('accent:'+k,t,prefs.accent===k?ico('check',16):'',k,`aria-pressed="${prefs.accent===k}"`)).join('')}</div></div>
    ${btn('motion','Reduzir animações',`<span>Reduzir animações</span><i class="toggle ${prefs.motion==='off'||motionPref.matches?'on':''}"></i>`,'settingRow','role="switch" aria-checked="'+(prefs.motion==='off'||motionPref.matches)+'"'+(motionPref.matches?' disabled':''))}
    ${iphone?iphoneSettings():android?`<h3 class="settingTitle">Wi-Fi Direct</h3><div class="options">${passwordRow()}${state.direct?row('details','Ver rede ativa','wifi'):row('direct-help','Usar Wi-Fi Direct','radio')}</div>`:traySetting()}
    <div class="options">${universal?row('notifications','Notificações','bell',alertSummary()):''}
    ${state.known&&(!iphone||!online())?row('device','Dispositivo vinculado','monitor-smartphone',peerName()):''}
    ${row('downloads',iphone?'Arquivos recebidos':'Abrir downloads','folder-down')+row('about','Sobre o Synko','info')}</div>`);
}
function device(){
  modal('device','Dispositivo',`<div class="deviceProfile">${avatar(iconPC,online(),'huge')}<h3>${esc(peerName())}</h3>
    <p>${online()?esc(state.mode)+' · '+esc(state.ip):'Desconectado'}</p></div>
    ${online()?`<p class="verified">${ico('lock-keyhole',16)} Conexão local protegida</p>`:''}
    <div class="options">
      ${online()?row('sample','Enviar arquivo de teste','file-text','Cria e envia um pequeno texto'):row('wake','Reconectar','link-2')}
      ${row('downloads',iphone?'Arquivos recebidos':'Abrir downloads','folder-down')}
      ${state.direct?row('details','Ver rede direta','radio'):''}
      ${items.length?row('erase?','Limpar conversa','trash-2','Mantém os arquivos recebidos'):''}
      ${online()?row('disconnect','Desconectar','unlink','','last'):''}
      ${state.known?row('forget?','Esquecer dispositivo','log-out','','last'):''}
    </div>`);
}
function confirmAction(kind) {
  const data={
    'erase':['Limpar conversa','As mensagens serão removidas apenas deste aparelho. Os arquivos e os envios ativos serão mantidos.','Limpar'],
    'forget':['Esquecer dispositivo','A conversa e o vínculo serão removidos deste aparelho. Para conectar novamente, esqueça o vínculo no outro aparelho também. Os arquivos recebidos serão mantidos.','Esquecer'],
    'disconnect':['Desconectar','As transferências em andamento serão interrompidas. Você poderá reconectar depois.','Desconectar'],
    'direct-off':['Encerrar rede','O outro aparelho perderá a conexão com a rede direta.','Encerrar']
  }[kind];
  modal('confirm',data[0],`<p class="hint">${esc(data[1])}</p><div class="actions">${action('close','Voltar')+action('confirm:'+kind,data[2],null,'danger')}</div>`);
}
function filterSearch(step=0){
  const query=norm($('#query')?.value.trim()||'');
  $$('.message.hit').forEach(n=>n.classList.remove('hit'));
  searchHits=query?items.filter(m=>norm(m.name).includes(query)):[];
  const n=searchHits.length;
  if(!step)searchIndex=n-1;
  else if(n)searchIndex=(searchIndex+step+n)%n;
  $('#found').textContent=query?(n?(searchIndex+1)+'/'+n:'0'):'';
  if(n){
    const node=$('[data-id="'+searchHits[searchIndex].id+'"]');
    node?.classList.add('hit');node?.scrollIntoView({block:'center'});
  }
}
function send(){
  const field=$('#message');if(recording||!online()||!field||!field.value.trim())return;
  echoSend();post('text',{text:field.value.trim()});field.value=draft='';resize();field.focus();
}
function back(){
  if(dialog.open){if(sheet==='pair')post('reject',{code:state.code});close();return true;}
  if(attachOpen){collapseAttachments();return true;}
  if(recording){discardVoice();return true;}
  if($('.searchChat')&&!$('.searchChat').hidden){act('search-off');return true;}
  if(opened&&narrow.matches){opened=false;page();return true;}
  if(tab!=='home'){tab='home';renderHome();return true;}
  return false;
}
window.synkoBack=back;
function act(command) {
  const [a,value]=command.split(':');
  if(pendingPair()&&!['pair','approve','reject','back','close'].includes(a)){pair();return;}
  if(attachOpen&&a!=='more'&&a!=='chips')collapseAttachments();
  if(recording&&['pick','photos','more','emoji','attach','listen','camera','send'].includes(a))return;
  if(recording&&['back','tab','switch','search'].includes(a))discardVoice();
  if(universal&&universalAct(a,value))return;
  switch(a){
    case 'copy':copyMessage(value);break;
    case 'tab':if(tab===value){$('#homeBody').scrollTop=0;break;}tab=value;opened=false;if(tab==='transfers')transferFilter=files().some(active)?'active':'done';renderHome();page();break;
    case 'ff':fileFilter=value;renderHome();break;
    case 'tf':transferFilter=value;renderHome();break;
    case 'chat':opened=true;page();resize();scrollEnd();break;
    case 'connect':connectionOptions();break;
    case 'back':case 'close':back();break;
    case 'device':device();break;
    case 'manual':manualConnect();break;
    case 'ipgo':{
      const addr=$('#addr').value.trim().replace(/,/g,'.');
      if(!/^(\d{1,3}\.){3}\d{1,3}$/.test(addr)||addr.split('.').some(n=>+n>255)){$('#ipError').textContent='Digite o endereço com quatro números separados por pontos.';break;}
      manual=addr.split('.').map(n=>String(Number(n))).join('.');close();post('connect',{ip:manual});break;
    }
    case 'join':post('connect',{ip:value});break;
    case 'scan':post('scan');break;
    case 'wake':close();post('wake');if(!universal&&phone&&!online()&&(!iphone||!state.client))connectionOptions();break;
    case 'pair':pair();break;
    case 'approve':
      if(!pendingPair()||sheet!=='pair'||!dialog.open||state.approved||confirming===state.code)break;
      confirming=state.code;post('approve',{code:confirming});pair();break;
    case 'reject':if(pendingPair()){confirming='';post('reject',{code:state.code});close();}break;
    case 'direct-help':directHelp();break;
    case 'password':passwordSheet();break;
    case 'save-key':case 'auto-key':saveKey(a==='auto-key');break;
    case 'reveal':{
      const f=$('#newKey'),show=f.type==='password';f.type=show?'text':'password';
      const b=$('.reveal');b.innerHTML=ico(show?'eye-off':'eye',19);
      b.title=show?'Ocultar senha':'Mostrar senha';b.setAttribute('aria-label',b.title);break;
    }
    case 'details':post('details');break;
    case 'disconnect':if(files().some(active)||state.direct)confirmAction('disconnect');else{close();post('disconnect');opened=false;page();}break;
    case 'direct-off':confirmAction(a);break;
    case 'erase?':case 'forget?':confirmAction(a.slice(0,-1));break;
    case 'confirm':close();if(value==='forget'){opened=false;draft='';manual='';}post(value);break;
    case 'wifi':case 'downloads':case 'direct':case 'sample':
      close();if(iphone&&a==='downloads')iphoneDownloads();else post(a);break;
    case 'local-settings':case 'browse':case 'share':if(iphone){close();post(a,{id:value});}break;
    case 'help-pc':if(iphone)iphonePC();break;
    case 'iphone-help':if(pcProfile)iphonePcHelp(value);break;
    case 'send':send();break;
    case 'attach':attachments();break;
    case 'more':openAttachments();break;
    case 'chips':toggleChips();break;
    case 'mic':beginVoice();break;
    case 'cancel-mic':discardVoice();break;
    case 'listen':playVoice(value);break;
    case 'send-clip':deliverMedia();break;
    case 'camera':if(recording)break;if(dialog.open)close();camera();break;
    case 'flip':camera(!lensFront);break;
    case 'snap':snap();break;
    case 'retake':camera(lensFront);break;
    case 'photos':post('pick',{type:'photos'});break;
    case 'pick':close();post('pick',{type:value});break;
    case 'pause':case 'resume':case 'cancel':post(a,{id:value});break;
    case 'file':fileInfo(items.find(m=>m.id===value));break;
    case 'view':close();post('view',{id:value});break;
    case 'settings':settings();break;
    case 'notifications':notificationSettings();break;
    case 'alerts':case 'previews':{
      const on=a==='alerts'?!alerts:!alertPreviews;
      if(a==='previews'&&!alerts)break;
      updateAlerts(a==='alerts'?on:alerts,a==='previews'?on:alertPreviews,alertsBlocked);
      post('pref',{key:a,value:on?'on':'off'});
      const toggle=$('button[data-action="'+a+'"]',dialog);
      if(toggle)toggle.focus({preventScroll:true});
      break;
    }
    case 'notification-test':if(alerts)post(a);break;
    case 'notification-settings':if(alerts&&phone&&alertsBlocked)post(a);break;
    case 'tray':if(desktop&&!nativeKit)post('tray',{enabled:!trayEnabled});break;
    case 'color':case 'motion':case 'accent':{
      const setting=a==='motion'?(prefs.motion==='off'?'auto':'off'):value;
      prefs[a]=setting;theme();post('pref',{key:a,value:setting});settings();break;
    }
    case 'about':modal('about','Sobre o Synko',`<p class="hint">${universal?'Synko 0.7.0 · '+esc(state.platform||ownName()):iphone?'Synko 0.4 · iPhone':pcProfile?'Synko 0.4 · Windows para iPhone':'Synko 0.3 · Android e Windows'}</p><p class="hint block">Mensagens e arquivos passam pela rede local. Cada aparelho guarda os últimos 150 itens da conversa. Uma conexão ativa por vez.</p>
      <p class="hint block">Toque no microfone para ditar em português e no quadrado para parar. O Synko transcreve até um minuto por vez neste aparelho. Revise o texto e toque em Enviar.</p>
      <p class="hint block">O limite é de 32 GB por envio e 40 itens por seleção. As pastas são convertidas em ZIP antes de enviar.</p>${row('licenses','Licenças','file-text')}`);break;
    case 'licenses':modal('licenses','Licenças','<p class="legal">'+esc(ASSETS.licenses)+'</p>');break;
    case 'emoji':modal('emojis','Escolher emoji','<div class="emojiGrid">'+Array.from('😀😄😂😊🥰😍😎🥳😅🤔🤩😉🙌👍👋🤝👏👌❤️💜💙🔥🚀📸💻📂📎✅🎵⭐'.replaceAll('\uFE0F','')).map(x=>btn('insert:'+x,x,x)).join('')+'</div>','bottomSheet');break;
    case 'insert':{
      const field=$('#message');close();if(field&&field.value.length+value.length<=5000){field.setRangeText(value,field.selectionStart,field.selectionEnd,'end');draft=field.value;resize();field.focus();}break;
    }
    case 'search':opened=true;page();$('.searchChat').hidden=false;$('#query').focus();break;
    case 'search-off':$('#query').value='';filterSearch();$('.searchChat').hidden=true;break;
    case 'next':case 'prev':filterSearch(a==='next'?1:-1);break;
  }
}
function valid(m){return m&&/^[a-f0-9]{32}$/.test(m.id)&&['file','text'].includes(m.kind)&&typeof m.name==='string';}
function receive(data){
  switch(data.k){
    case 'copied':copied(data.id);break;
    case 'tray':{
      trayEnabled=!!data.enabled;
      const b=$('.traySetting',dialog);
      if(b){b.setAttribute('aria-checked',String(trayEnabled));$('.toggle',b).classList.toggle('on',trayEnabled);}
      break;
    }
    case 'prefs':
      prefs={color:data.color==='night'?'night':'light',accent:['pearl','graphite'].includes(data.accent)?data.accent:'silver',motion:data.motion||'auto'};
      updateAlerts(data.alerts!==false,data.previews===true,alertsBlocked);
      theme();break;
    case 'notification-status':updateAlerts(alerts,alertPreviews,data.blocked===true);break;
    case 'notification-open':
      if(!data.contact||!hasThread()||data.contact!==state.contact||recording)break;
      if(dialog.open&&!['settings','notifications','about','device'].includes(sheet))break;
      if(dialog.open)close();
      tab='home';opened=true;renderHome();page();resize();scrollEnd();break;
    case 'password':afterPassword(data);break;
    case 'voice':audioData(data);break;
    case 'captured':finishDelivery(data);break;
    case 'suspend':suspendMedia();break;
    case 'state':{
      const old=state,was=online();state=data;
      if(universal)universalState(old);
      else if(iphone)iconPC=state.client||state.peer==='iPhone'?'smartphone':'laptop';
      const changed=first||old.state!==data.state||old.known!==data.known||old.peer!==data.peer||old.contact!==data.contact||old.sid!==data.sid;
      if(pendingPair()){
        const retry=data.approved===false&&confirming===data.code;
        if(old.code!==data.code||retry)confirming='';
        if(sheet!=='pair'||!dialog.open||old.code!==data.code||old.approved!==data.approved||old.peer!==data.peer||retry)pair();
      }else{
        if(sheet==='pair')close();
        confirming='';
      }
      if(online()&&!was){
        opened=true;tab='home';if(dialog.open)close();
      }
      if(was&&!online()&&['device','attach','emojis','camera'].includes(sheet))close();
      if(!hasThread())opened=false;
      if(sheet==='connect'&&(phone||universal)&&!online())connectionOptions();
      if(iphone&&sheet==='help-pc'&&!online())iphonePC();
      if(sheet==='direct'&&phone&&old.building!==data.building)directHelp();
      if(sheet==='network'&&!state.direct)close();
      renderHome();if(changed)renderChat();else page();first=false;
      if(android&&pendingPair())return pairDisplayed();
      break;
    }
    case 'sync':{
      items=data.items.filter(valid);
      if(!items.length){previews.clear();requested.clear();}
      renderHome();if(!$('.threadIn'))renderChat();else refreshThread();
      requestPhotos();break;
    }
    case 'nearby':
      if(universal){clearTimeout(scanTimeout);scan=false;devices=Array.isArray(data.items)?data.items.filter(p=>typeof p.name==='string'&&/^[0-9.]{7,15}$/.test(p.ip)):[];renderHome();}break;
    case 'devices':devices=data.devices;scan=data.scanning;nearby();break;
    case 'item':{
      const m=data.item;if(!valid(m))break;
      const n=items.findIndex(old=>old.id===m.id),old=items[n];
      if(n<0)items.push(m);else items[n]=m;
      if(items.length>150){
        const remove=items.findIndex(x=>!active(x));
        if(remove!==-1){
          const [deleted]=items.splice(remove,1);previews.delete(deleted.id);requested.delete(deleted.id);
          if(player?.id===deleted.id)stopPlayback();
          refreshThread();
          if(n<0){if(m.out)scrollEnd();arrival($('[data-id="'+m.id+'"]',chat),m.out);}
        }
      }else patchMessage(m,n<0);
      if(n<0||old.s!==m.s||tab==='transfers')renderHome();
      if(m.kind==='file'&&m.s==='done')requestPhotos();
      break;
    }
    case 'toast':toast(data.text);break;
    case 'dictation':dictationEvent(data);break;
    case 'nativePhoto':if(iphone)iphonePhoto(data);break;
    // A late response to "Ver rede e senha" must not replace a live code.
    case 'group':if(!pendingPair())showNetwork(data);break;
    case 'image':{
      if(!items.some(m=>m.id===data.id)||!/^[a-z0-9+/=]+$/i.test(data.data))break;
      const uri='data:image/jpeg;base64,'+data.data;
      if(!data.large){previews.set(data.id,uri);patchMessage(items.find(m=>m.id===data.id),false);if(tab==='files')renderHome();}
      if(sheet==='file'&&selectedId===data.id&&$('.largePhoto')){$('.largePhoto').src=uri;$('.largePhoto').hidden=false;}
      break;
    }
  }
}
window.synkoReceive=receive;
if(desktop&&!nativeKit)window.chrome.webview.addEventListener('message',e=>receive(JSON.parse(e.data)));
document.addEventListener('auxclick',openMessageLink);
document.addEventListener('click',event=>{
  if(openMessageLink(event))return;
  const b=event.target.closest('button[data-action]');if(b&&!b.disabled)act(b.dataset.action);
});
document.addEventListener('pointerdown',event=>{
  if(attachOpen&&!event.target.closest('.composeWrap'))collapseAttachments();
});
document.addEventListener('input',e=>{
  if(e.target.id==='message'){if(attachOpen)collapseAttachments();draft=e.target.value;resize();}
  if(e.target.id==='query')filterSearch();
  if(e.target.id==='newKey')$('#keyError').textContent='';
});
document.addEventListener('keydown',e=>{
  if(e.isComposing)return;
  if(e.key==='Escape'&&!dialog.open){e.preventDefault();back();}
  if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==='f'&&!dialog.open&&hasThread()){e.preventDefault();opened=true;page();act('search');}
  if(e.key!=='Enter'||e.shiftKey)return;
  if(e.target.id==='message'){e.preventDefault();send();}
  else if(e.target.id==='query'){e.preventDefault();filterSearch(1);}
  else if(e.target.id==='newKey'){e.preventDefault();act('save-key');}
  else if(e.target.id==='addr'){e.preventDefault();act('ipgo');}
});
dialog.addEventListener('cancel',e=>{e.preventDefault();back();});
dialog.addEventListener('click',e=>{
  if(e.target!==dialog||sheet==='pair')return;
  const r=dialog.getBoundingClientRect();if(e.clientX<r.left||e.clientX>r.right||e.clientY<r.top||e.clientY>r.bottom)close();
});
window.addEventListener('resize',()=>{page();resize();if($('#message')===document.activeElement)scrollEnd();});
motionPref.addEventListener('change',theme);
document.addEventListener('visibilitychange',()=>{if(document.hidden)suspendMedia();});
window.addEventListener('pagehide',stopMedia);
$('.wisps').innerHTML=Array.from({length:24},(_,i)=>{
  const p=i/24;
  return `<path opacity="${.61*(1-p)+.05}" d="M-90 ${830+135*p} C262 ${316+164*p} 484 ${975-95*p} 811 ${514+149*p} C990 ${262+140*p} 1106 ${375+83*p} 1200 ${95+325*p}"/>`;
}).join('');
if(iphone)prepareIPhone();
if(pcProfile||universal)narrow.addEventListener('change',renderHome);
theme();renderHome();renderChat();post('sync');
if(!phone&&!desktop)$('#app').innerHTML='<div class="welcome"><div class="startBox"><h1>Synko</h1><p>Abra o aplicativo Synko para conectar seus aparelhos.</p></div></div>';
document.fonts?.ready.then(()=>{resize();scrollEnd();});
requestAnimationFrame(()=>requestAnimationFrame(()=>{$('#opening').classList.add('ready');setTimeout(()=>$('#opening')?.remove(),200);}));
