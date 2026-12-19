// Host iOS. This block is bundled only by the --iphone build.
// Never use the device address, a file URL or a stored credential as an action.
function iphoneAddress(){
  return `<div class="localCard ipCard">
    <div class="eyebrow">${ico('wifi',17)} Endereço deste iPhone</div>
    <strong class="localAddr">${esc(state.addr||'Aguardando Wi-Fi')}</strong></div>`;
}
function iphoneRoutes(){
  if(state.state==='connecting')return `<div class="nearStatus" role="status">${ico('circle-dashed',20,'spin')} Conectando a ${esc(state.ip)}…</div>`+action('disconnect','Cancelar tentativa','x','secondary full');
  if(state.state==='off')return action('wake','Ativar conexão','power','primary full');
  const known=state.known;
  return `<div class="quick-links iosRoutes">
    ${!known||!state.client?row('help-pc',known?'Receber conexão':'Computador Windows','laptop',state.addr?'Usar o endereço deste iPhone':'Conectar os dois ao mesmo Wi-Fi'):''}
    ${!known||state.client?row('manual',known?'Conectar por IP':'Android ou iPhone','smartphone',known?state.ip:'Digitar o IP do outro celular'):''}
    ${row('direct-help','Sem roteador','radio','Usar a rede criada pelo Android')}
  </div>`;
}
function iphoneHome(){
  const active=online(),off=state.state==='off';
  const head=hasThread()?'Conversas':'Como conectar';
  const addr=state.addr||'Aguardando Wi-Fi';
  const card=active||off||state.known||state.state==='connecting'?hero():
    btn('help-pc','Ver endereço do iPhone',`<span class="orbits"><i></i><i></i><i></i><b></b></span>
      <img alt="" class="connectArt" src="${ASSETS.link}"><span class="heroCopy">
      <span class="ipTitle">${ico('wifi',15)} Este iPhone</span><strong dir="ltr">${esc(addr)}</strong>
      <span class="heroCta">${ico('laptop',16)} Usar no PC</span></span>`,'hero iosHero');
  return card+`<div class="sectionHead"><h1>${head}</h1>${active?tool('search','Buscar mensagens','search'):tool('connect','Opções de conexão','circle-help')}</div>`+
    deviceRow()+(active?`<div class="quick-links">${row('attach','Enviar arquivo','paperclip')+row('downloads','Arquivos recebidos','folder-down')}</div>`:
    iphoneRoutes()+(state.error?`<div class="errorBox" role="alert">${esc(state.error)}</div>`:
    `<p class="localNote">${ico('lock-keyhole',14)}${off?'O Synko está desconectado.':'A conversa fica nos aparelhos.'}</p>`));
}
function iphoneWelcome(){
  return `<div class="welcome"><div class="startBox"><div class="welcomeArt"><img alt="" src="${ASSETS.link}"></div>
    <h1>Conecte seus aparelhos</h1><p>Use o mesmo Wi-Fi e deixe o Synko aberto nas duas telas.</p>
    ${action('connect','Ver opções','wifi','primary')}</div></div>`;
}
function iphoneOptions(){
  modal('connect','Conectar aparelhos',`<p class="hint">Abra o Synko nos dois aparelhos na mesma rede Wi-Fi. Confira o código antes de confirmar.</p>
    ${iphoneRoutes()}${state.known?`<p class="hint block">O vínculo atual é com <b>${esc(peerName())}</b>. Só é possível manter um vínculo por vez.</p>`:''}
    ${state.state!=='off'&&state.state!=='connecting'?row('disconnect','Desativar conexão','power','','last'):''}`);
}
function iphonePC(){
  modal('help-pc','Conectar ao Windows',iphoneAddress()+`<ol class="guide">
    <li>Conecte os dois aparelhos ao mesmo Wi-Fi e mantenha o Synko aberto.</li>
    <li>No Windows, escolha <b>Conectar por IP</b> e digite o endereço acima.</li>
    <li>Na primeira vez, compare o código nas duas telas e confirme se for igual.</li>
  </ol><p class="hint block">Se o PC já estiver vinculado a outro celular, abra a janela <b>Synko · iPhone</b> no Windows. Ela usa um perfil separado. Esquecer o vínculo antigo apaga a conversa daquele perfil.</p>
  ${action('close','Entendi','check','primary full')}`);
}
function iphoneManual(){
  modal('manual','Conectar por IP',`<p class="hint">Digite o endereço que aparece no Synko do outro celular. Se o iOS pedir acesso à Rede Local, toque em <b>Permitir</b>.</p>
    <label class="ipField">IP do outro celular<input id="addr" type="text" inputmode="decimal" enterkeyhint="go" autocomplete="off" autocorrect="off" maxlength="15"
      value="${esc(manual||(state.client?state.ip:'')||'')}" placeholder="192.168.0.10" aria-describedby="ipError"></label>
    <p id="ipError" role="status"></p>${action('ipgo','Conectar','arrow-right','primary full')}`);
  $('#addr').focus();$('#addr').select();
}
function iphoneHelp(){
  modal('direct','Sem roteador',`<ol class="guide">
    <li>No Synko do Android, toque em <b>Usar Wi-Fi Direct</b> e crie a rede.</li>
    <li>Em <b>Ajustes › Wi-Fi</b> do iPhone, selecione a rede e digite a senha exibida no Android.</li>
    <li>Volte aqui e use <b>Conectar por IP</b> com o endereço mostrado no Android.</li>
    </ol><p class="hint block">O iPhone entra como cliente de Wi-Fi. A rede precisa aceitar aparelhos comuns. Se não aparecer, use o mesmo Wi-Fi nos dois.</p>
    ${state.known&&!state.client?action('device','Ver vínculo atual','monitor-smartphone','secondary full'):action('manual','Conectar por IP','keyboard','primary full')}`);
}
function iphoneSettings(){
  return `<h3 class="settingTitle">Conexão</h3><div class="options">${online()?row('device','Dados da conexão','wifi',state.mode):row('connect','Conectar aparelhos','monitor-smartphone')}
  ${row('local-settings','Permissões do Synko','settings-2','Rede Local, câmera e microfone')}</div>`;
}
function iphoneDownloads(){
  modal('downloads','Arquivos recebidos',`<p class="hint">No app Arquivos, procure <b>Explorar › No Meu iPhone › Synko</b>. Os arquivos continuam lá mesmo se você limpar a conversa.</p>
    ${action('browse','Explorar arquivos','folder-open','primary full')}`);
}
function iphoneFileActions(m){
  if(m.expired)return '<p class="hint">A cópia temporária foi liberada. Abra o original onde você o escolheu.</p>';
  return action('view:'+m.id,'Abrir arquivo','square-arrow-up-right','primary full')+
    action('share:'+m.id,'Compartilhar','share-2','secondary full');
}

function appleBlob(base64,type){
  if(!base64||base64.length>2800000)throw Error();
  const decoded=atob(base64);
  const bytes=Uint8Array.from(decoded,x=>x.charCodeAt(0));
  if(bytes.length<32||bytes.length>MAX_BYTES)throw Error();
  return new Blob([bytes],{type});
}
function iphonePhoto(data){
  if(!online()||data.sid!==state.sid||!data.data||recording||delivery||dialog.open)return;
  try{
    const blob=appleBlob(data.data,'image/jpeg');
    const url=URL.createObjectURL(blob);
    videoSession={blob,url};
    modal('camera','Enviar foto',`<div class="cameraStage"><img alt="Foto a enviar" src="${url}"></div>
      <div class="cameraBar">${action('retake','Refazer','rotate-ccw')+action('send-clip','Enviar','arrow-up','primary')}</div>`);
  }catch{releaseCamera();toast('Não consegui preparar a foto. Tente pela galeria.');}
}
let nativeCounter=0;
function useNativeVoice(r){
  r.native=String(++nativeCounter);
  post('rec-start',{id:r.native});
}
function iphoneVoice(data){
  const r=recording;
  if(!r?.native||data.id!==r.native||!online())return;
  if(data.phase==='live'){
    r.started=performance.now();voiceUI(r,'live');
    const clock=$('.recordStatus time');
    const levels=$$('.recordBar .level i');
    r.meter=setInterval(()=>{
      if(recording!==r)return;
      r.seconds=Math.min(MAX_SECONDS,Math.floor((performance.now()-r.started)/1000));
      clock.textContent=durationLabel(r.seconds)+' / 2:00';
    },250);
    levels.forEach((bar,index)=>{bar.style.setProperty('--n',index);bar.classList.add('nativeMeter');});
  }else if(data.phase==='ready'){
    clearInterval(r.meter);r.native='';
    try{
      r.seconds=Math.min(MAX_SECONDS,Math.max(1,data.seconds));
      r.blob=appleBlob(data.data,'audio/mp4');
      voiceUI(r,'ready');
    }catch{mediaError(r);}
  }else{
    r.native='';mediaError(r,{name:data.denied?'NotAllowedError':'NotReadableError'});
  }
}
function prepareIPhone(){
  // The native container follows the keyboard layout guide. Use the visual
  // viewport as a fallback during undocking or interactive dismissal.
  const view=window.visualViewport;
  if(!view)return;
  let frame;
  const resizeForKeys=()=>{
    cancelAnimationFrame(frame);
    frame=requestAnimationFrame(()=>{
      const typing=/^(INPUT|TEXTAREA)$/.test(document.activeElement?.tagName);
      const shift=typing&&view.scale===1?Math.max(0,window.innerHeight-view.height):0;
      const pinned=floating();
      html.style.setProperty('--key-height',shift+'px');
      html.classList.toggle('typing',typing&&window.innerHeight-shift<600);
      if(pinned)scrollEnd();
    });
  };
  view.addEventListener('resize',resizeForKeys);
  window.addEventListener('resize',resizeForKeys);
  document.addEventListener('focusin',resizeForKeys);
  document.addEventListener('focusout',resizeForKeys);
}
