// All five platforms share the same conversation and connection actions.
let scanTimeout=0,looked=false;
const savedPeers=()=>Array.isArray(state.contacts)?state.contacts.filter(p=>/^[a-f0-9]{32}$/.test(p.id)):[];
const peerIcon=name=>/iphone|android|poco|galaxy|pixel|redmi|^sm-|moto/i.test(name)?'smartphone':/windows|mac|linux|pc|desktop|notebook/i.test(name)?'laptop':'monitor-smartphone';
function addressLines(){
  return String(state.groupIp||state.addr||'').split(/\s*·\s*/).filter(ip=>/^\d{1,3}(?:\.\d{1,3}){3}$/.test(ip));
}
function localTile(){
  const a=addressLines(),off=state.state==='off',ready=online(),progress=state.state==='connecting';
  const pending=pendingPair();
  const limited=state.receiveUnavailable===true,canDial=!state.known||state.client;
  const title=pending?'Pareamento':limited?'Rede local':ready?'Conectado':off?'Pausado':progress?'Conectando…':state.known?'Aguardando':a[0]||'Sem rede';
  const hint=pending?peerName():ready?state.mode:off?'Conexão local':progress?state.ip:state.known?peerName():ownName();
  const verb=pending?'Ver código':limited?(canDial?'Conectar por IP':'Como conectar'):ready?'Detalhes':off?'Ativar':progress?'Cancelar':state.direct?'Ver rede e senha':a.length?'Ver meu IP':'Como conectar';
  const op=pending?'pair':limited?(canDial?'manual':'connect'):ready?'device':off?'wake':progress?'disconnect':state.direct?'details':'connect';
  return btn(op,verb,`<span class="orbits"><i></i><i></i><i></i><b></b></span><img alt="" class="connectArt" src="${ASSETS.link}">
    <span class="heroCopy"><span class="stationName">${ico(ready?'link-2':iconMe,16)}<span class="clip">${esc(hint)}</span></span>
    <strong dir="ltr" class="clip">${esc(title)}</strong>
    <span class="heroCta">${ico(pending?'shield-check':ready?'lock-keyhole':off?'power':progress?'x':'wifi',16)}${verb}${a.length>1&&op==='connect'&&!limited?' (+'+(a.length-1)+')':''}</span></span>`,'hero station');
}
function savedList(){
  return savedPeers().map(p=>btn('switch:'+p.id,'Abrir conversa com '+p.name,`${avatar(peerIcon(p.name),false,'','silver')}<span class="deviceWords"><strong class="clip">${esc(p.name)}</strong><small class="clip">${p.ip?'Último IP · '+esc(p.ip):'Vínculo salvo'}</small></span>${ico('chevron-right',17)}`,'deviceRow savedRow')).join('');
}
function foundList(){
  if(scan)return `<div class="nearStatus" role="status">${ico('radar',19,'scanGlow')} Procurando na rede…</div>`;
  if(!devices.length)return looked?'<p class="scanHint">Nenhum aparelho encontrado. Você ainda pode digitar o IP do outro aparelho.</p>':'';
  return devices.map(d=>btn('join:'+d.ip,'Conectar a '+d.name,`${avatar(peerIcon(d.name),false,'tiny')}<span class="deviceWords"><strong class="clip">${esc(d.name)}</strong><small>${esc(d.ip)}</small></span>${ico('arrow-right',18)}`,'nearDevice foundDevice')).join('');
}
function localActions(){
  if(state.state==='off')return action('wake','Ativar conexão','power','primary full');
  if(['pair','connecting'].includes(state.state))return '';
  if(online())return `<div class="quick-links">${row('attach','Enviar arquivo','paperclip')+row('downloads',iphone?'Arquivos recebidos':'Abrir downloads','folder-down')}</div>`;
  if(state.known&&!state.client)return state.receiveUnavailable?'':`<div class="localCard savedInfo"><p>Abra esta conversa em <b>${esc(peerName())}</b> para reconectar. O IP deste aparelho aparece em “Ver meu IP”.</p></div>`;
  return `<div class="quick-links routeList">
    ${row('manual','Conectar por IP','keyboard',state.known&&state.ip?'Último IP · '+state.ip:'Digitar o IP do outro aparelho')}
    ${iphone?'':row('scan','Buscar na rede','radar')+'<div id="foundList">'+foundList()+'</div>'}
    ${row(state.direct?'details':'direct-help',state.direct?'Rede e senha':android?'Usar Wi-Fi Direct':'Sem roteador','radio',state.direct?state.direct:android?'Criar uma rede no Android':'Usar uma rede local ou ponto de acesso')}
   </div>`;
}
function universalHome(){
  const known=hasThread(),other=savedPeers().length>0;
  const title=known?'Conversas':other?'Adicionar aparelho':'Conectar aparelho';
  const controls=known?tool('switch:','Adicionar aparelho','plus','disc',20):tool('connect','Como conectar','circle-help');
  const saved=other?`<h3 class="subhead">Outras conversas</h3><div class="savedGroup">${savedList()}</div>`:'';
  return localTile()+`<div class="sectionHead"><h1>${title}</h1>${controls}</div>`+
    deviceRow()+(state.error?`<div class="errorBox" role="alert">${esc(state.error)}</div>`:'')+
    (known&&other?saved:'')+
    (known?row('switch:','Adicionar aparelho','circle-plus','Guardar a conversa atual','newPeer'):'')+
    localActions()+(!known?saved:'')+
    (!known&&!other?`<p class="localFoot">${ico('lock-keyhole',14)}<span>Use a mesma rede nos dois aparelhos. A internet pode ficar desligada.</span></p>`:'');
}
function universalWelcome(){
  return `<div class="welcome"><div class="startBox anyWelcome"><div class="welcomeArt"><img alt="" src="${ASSETS.link}"></div>
    <h1>Conecte dois aparelhos</h1>
    <p>Troque arquivos e mensagens entre celulares e computadores, mesmo sem internet.</p>
    <div class="steps">${ico('wifi',19)}<span>Abra o Synko nos dois, na mesma rede.</span>
    ${ico('keyboard',19)}<span>Em um deles, digite o IP que aparece no outro.</span>
    ${ico('shield-check',19)}<span>Confira o código nas duas telas e confirme.</span></div>
    ${state.state==='off'?action('wake','Ativar conexão','power','primary'):action('manual','Conectar por IP','arrow-right','primary')}
    ${btn('direct-help','Como usar sem roteador','Como usar sem roteador','textlink')}</div></div>`;
}
function universalOptions(){
  const a=addressLines();
  const address=state.receiveUnavailable?
    `<p>${esc(state.error)}</p>${!state.known||state.client?'<p>Você pode digitar o IP do outro aparelho aqui.</p>':''}`:
    `${a.length?a.map(ip=>`<strong class="localAddr" dir="ltr">${esc(ip)}</strong>`).join(''):'<p>Aguardando uma rede local…</p>'}
    <p>${state.known&&state.client?'Este aparelho inicia a reconexão.':a.length?'No outro aparelho, escolha “Conectar por IP” e digite o endereço acima.':''}</p>`;
  modal('connect','Conectar aparelhos',`<p class="hint">Abra o Synko na mesma rede nos dois aparelhos. Só um deles precisa iniciar a conexão.</p>
    <div class="localCard ipStack"><div class="eyebrow">${ico(iconMe,18)} ${esc(ownName())} · Este aparelho</div>
    ${address}</div>
    <div class="options">${state.state==='off'?row('wake','Ativar conexão','power'):!state.known||state.client?row('manual','Conectar por IP','keyboard','Usar o endereço do outro aparelho'):''}
    ${state.known?row('switch:','Adicionar aparelho','circle-plus','Manter a conversa atual'):''}
    ${iphone?row('local-settings','Permissões do Synko','settings-2','Permitir Rede Local'):android||state.platform==='Windows'?row('wifi','Ajustes de Wi-Fi','wifi'):''}
    ${row('direct-help',android?'Usar Wi-Fi Direct':'Sem roteador','radio')}
    ${state.state!=='off'?row('disconnect','Pausar conexão','power','','last'):''}</div>`);
}
function universalManual(){
  if(online()||state.state==='pair')return;
  if(state.known&&!state.client){universalOptions();return;}
  modal('manual','Conectar por IP',`<p class="hint">Use o endereço que aparece no Synko do <b>outro aparelho</b>.${iphone?' Permita o acesso à Rede Local.':''}</p>
    <label class="ipField">IP do outro aparelho<input id="addr" type="text" inputmode="decimal" enterkeyhint="go" autocomplete="off" autocorrect="off" spellcheck="false" maxlength="15" placeholder="192.168.0.10" value="${esc(manual||(state.client?state.ip:'')||'')}" aria-describedby="ipError"></label>
    <p id="ipError" role="alert"></p>${action('ipgo','Conectar','arrow-right','primary full')}`);
  $('#addr').focus();$('#addr').select();
}
function universalHelp(){
  if(android)return modal('direct','Wi-Fi Direct',`<p class="hint">Crie uma rede temporária neste Android. Conecte o outro aparelho a ela pelo menu Wi-Fi e use o IP indicado aqui.</p><div class="options">${passwordRow()}</div>
    <p class="hint block">O outro aparelho precisa conseguir entrar nessa rede. O Android pode pedir acesso a aparelhos próximos.</p>
    ${state.direct?action('details','Ver rede e senha','wifi','primary full'):online()?action('disconnect','Desconectar primeiro','unlink','secondary full'):action('direct',state.building?'Criando rede…':'Criar rede direta','radio','primary full',state.building?'disabled':'')}
    ${row('wifi','Entrar em uma rede existente','wifi')}`);
  modal('direct','Sem roteador',`<ol class="guide"><li>Conecte os dois aparelhos à mesma rede local ou ative o ponto de acesso de um deles.</li>
    <li>No Android, também é possível escolher <b>Usar Wi-Fi Direct</b> e criar uma rede. Conecte o outro aparelho a ela se aparecer no Wi-Fi.</li>
    <li>Abra o Synko nos dois aparelhos. Digite o IP de um deles no outro e compare os códigos.</li></ol>
    <p class="hint">A rede precisa permitir que os aparelhos se comuniquem entre si.</p>
    ${state.platform==='Windows'?action('wifi','Abrir Wi-Fi','wifi','secondary full'):''}
    ${!online()&&(!state.known||state.client)?action('manual','Conectar por IP','keyboard','primary full'):''}`);
}
function universalAct(a,value){
  if(a==='scan'){
    if(scan)return true;
    scan=true;looked=true;devices=[];renderHome();post('scan');
    clearTimeout(scanTimeout);scanTimeout=setTimeout(()=>{scan=false;renderHome();},3800);return true;
  }
  if(a==='switch'||a==='switch-ok'){
    if(items.some(active)){toast('Termine ou cancele a transferência antes de trocar de aparelho.');return true;}
    if(delivery){toast('Aguarde a foto antes de trocar de aparelho.');return true;}
    const dest=savedPeers().find(p=>p.id===value);
    if(value&&!dest)return true;
    if(a==='switch'&&(online()||draft)){
      modal('change',dest?'Trocar de aparelho':'Adicionar aparelho',`<p class="hint">A conversa com <b>${esc(peerName())}</b> fica salva. ${online()?'A conexão atual será encerrada. ':''}${draft?'O rascunho será descartado. ':''}${dest?'Abrir a conversa com <b>'+esc(dest.name)+'</b>?':'Você poderá se conectar a outro aparelho.'}</p>
        <div class="actions">${action('close','Voltar')+action('switch-ok:'+value,'Continuar','arrow-right','primary')}</div>`);
    }else{
      close();post('switch',{key:state.contact,id:value||''});
    }
    return true;
  }
  return false;
}
function universalState(old){
  iconPC=peerIcon(peerName());
  if(old.contact&&state.contact!==old.contact){
    stopMedia();close();manual='';draft='';tab='home';opened=false;
    fileFilter='all';transferFilter='active';tabScroll={};requested.clear();previews.clear();
    scan=false;looked=false;devices=[];confirming='';clearTimeout(scanTimeout);
    if($('#homeBody'))$('#homeBody').scrollTop=0;
  }
  if(online()){devices=[];scan=false;looked=false;clearTimeout(scanTimeout);}
  if(state.platform)html.dataset.platform=iphone?'ios':state.platform.toLowerCase();
}
