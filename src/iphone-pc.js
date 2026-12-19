// This profile has no discovery service. Windows always initiates by IPv4.
function iphonePcHome(){
  const thread=hasThread(),waiting=['connecting','pair'].includes(state.state);
  const intro=!waiting&&(thread||narrow.matches)?hero():`<div class="localCard">
    <div class="eyebrow">${ico('monitor-smartphone',18)} Perfil separado</div>
    <p>Esta janela guarda as conversas e os arquivos do iPhone sem alterar o vínculo com o Android.</p></div>`;
  const recent=thread?`<div class="sectionHead"><h1>Conversas</h1></div>`+deviceRow():'';
  const progress=waiting?discovered()+action('disconnect','Cancelar tentativa','x','secondary full'):'';
  const error=state.error?`<div class="errorBox" role="alert">${esc(state.error)}</div>`:'';
  const help=`<div class="sectionHead"><h1>${thread?'Conexão':'Primeiro acesso'}</h1></div>
    <div class="quick-links">
      ${row('iphone-help:address','Onde vejo o IP?','smartphone','Encontrar o endereço no iPhone')}
      ${row('iphone-help:wifi','Não consigo conectar','wifi','Verificar a rede e as permissões')}
      ${row('downloads','Arquivos recebidos','folder-down','Downloads › Synko-iPhone')}
    </div>`;
  return intro+recent+progress+error+(waiting?'':help);
}
function iphonePcWelcome(){
  const stateName=state.state,waiting=stateName==='connecting'||stateName==='pair',off=stateName==='off';
  const title=stateName==='pair'?'Confira o código':waiting?'Conectando ao iPhone…':off?'Conexão desativada':'Conecte seu iPhone';
  const note=stateName==='pair'?'Confirme só se os oito dígitos forem iguais nas duas telas.':
    waiting?'Aguardando a resposta do iPhone. Mantenha o Synko aberto nas duas telas.':
    'Deixe o Synko aberto no iPhone e no PC, na mesma rede Wi-Fi.';
  return `<div class="welcome"><div class="startBox"><div class="welcomeArt"><img alt="" src="${ASSETS.link}"></div>
    <h1>${title}</h1><p role="status">${note}</p>
    ${waiting?'':`<div class="steps">${ico('smartphone',19)}<span>Digite o IP que aparece no iPhone.</span>${ico('shield-check',19)}<span>Compare o código nas duas telas.</span></div>`+
      (off?action('wake','Ativar conexão','power','primary'):action('manual','Conectar por IP','keyboard','primary'))}
  </div></div>`;
}
function iphonePcHelp(kind){
  const address=kind==='address';
  const steps=address?
    `<li>No iPhone, abra o Synko e toque em <b>Conversas</b>.</li>
     <li>Procure o cartão <b>Este iPhone</b>. O endereço tem quatro números separados por pontos, como <b>192.168.1.24</b>. Use o número da sua tela.</li>
     <li>Se já tiver um vínculo com este PC, toque em <b>Receber conexão</b> para consultar o endereço atual.</li>`:
    `<li>Confira se os dois aparelhos estão na mesma rede. Redes de visitantes podem bloquear a conexão entre eles.</li>
     <li>No Synko do iPhone, abra <b>Ajustes › Permissões do Synko</b>. Se aparecer <b>Rede Local</b>, deixe o acesso ativado.</li>
     <li>Volte ao Synko e confira o IP. Ele pode mudar ao trocar de rede. Cada perfil aceita um vínculo por vez.</li>`;
  modal('iphone-help',address?'Endereço do iPhone':'Verificar a conexão',`<ol class="guide">${steps}</ol>`+
    (state.state==='off'?action('close','Entendi','check','primary full'):action('manual','Conectar por IP','keyboard','primary full')));
}
