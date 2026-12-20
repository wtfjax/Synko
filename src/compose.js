/* A área de escrita continua montada durante o envio, inclusive com o teclado aberto. */
let chipsHidden=false,attachOpen=false;
const shortcuts=[
  ['any','Arquivo','file-up'],['folder','Pasta','folder'],['audio','Áudio','audio-lines'],
  ['video','Vídeo','video'],['document','Documento','file-text'],['apk','APK','package']
];
function playMotion(element,keyframes,duration=320,easing='cubic-bezier(.2,.72,.27,1)'){
  if(!element?.animate||prefs.motion==='off'||motionPref.matches)return;
  return element.animate(keyframes,{duration,easing});
}
function composer(){
  return `<footer class="composeWrap">
    <div class="writeArea${chipsHidden?' compact':''}">
      <div class="moreShelf" hidden></div>
      ${btn('chips','Mostrar ou ocultar atalhos','<span></span>','handle','aria-expanded="'+!chipsHidden+'"')}
      <div class="quickScroll">
        <div class="quickChips" aria-label="Envios rápidos">
        ${btn('emoji','Escolher emoji',ico('smile',21),'shortEmoji glass')+shortcuts.map(([key,label,i])=>action('pick:'+key,label,i,'chip glass')).join('')}
        </div>
      </div>
      <div class="composer glass">
        <div class="entry">
          <textarea id="message" rows="1" maxlength="5000" enterkeyhint="send" aria-label="Digite uma mensagem" placeholder="Digite uma mensagem">${esc(draft)}</textarea>
          ${btn('cancel-mic','Cancelar ditado',ico('x',18),'tool cancelMic','hidden')}
          ${btn('mic','Ditar mensagem',ico('mic',23),'tool micBtn','aria-pressed="false"')}
        </div>
        <div class="composerTools">
          ${btn('more','Anexar',ico('plus',23),'disc addBtn','aria-expanded="false"')}
          ${tool('camera','Tirar foto','camera','disc',22)+tool('photos','Enviar fotos','image-plus','disc',22)}
          ${tool('send','Enviar mensagem','arrow-up','sendBtn',24)}
        </div>
      </div>
    </div></footer>`;
}
function attachmentBody(){
  const opts=[['photos','Fotos','images'],['video','Vídeo','video'],['document','Documento','file-text'],['folder','Pasta','folder'],
    ['audio','Áudio','music-2'],['apk','APK','package'],['any','Arquivo','paperclip'],['camera','Câmera','camera']];
  return `<div class="attachGrid">${opts.map(([key,label,i],n)=>btn(key==='camera'?key:'pick:'+key,label,
    `<span class="avatar">${ico(i,24)}</span>${label}`,'',`style="--n:${n}"`)).join('')}</div>
    <p class="explain">${ico('info',15)}<span>O que você escolher vai para <b>${esc(peerName())}</b>. Pastas são enviadas em ZIP.</span></p>`;
}
function floating(){
  const thread=$('.thread');
  return thread&&thread.scrollHeight-thread.scrollTop-thread.clientHeight<85;
}
function toggleChips(){
  if(attachOpen){collapseAttachments();return;}
  const follow=floating();chipsHidden=!chipsHidden;
  $('.writeArea').classList.toggle('compact',chipsHidden);
  $('.handle').setAttribute('aria-expanded',String(!chipsHidden));
  if(follow)scrollEnd();
}
function openAttachments(){
  if(recording)return;
  if(attachOpen){collapseAttachments();return;}
  const shelf=$('.moreShelf');
  if(!shelf||!online())return;
  const follow=floating();
  $('#message')?.blur();attachOpen=true;
  shelf.innerHTML=attachmentBody();shelf.hidden=false;
  $('.writeArea').classList.add('expanded');
  $('.addBtn').setAttribute('aria-expanded','true');
  $('.addBtn').title='Fechar anexos';
  $('.addBtn').setAttribute('aria-label','Fechar anexos');
  if(follow)scrollEnd();
}
function collapseAttachments(){
  const follow=floating();attachOpen=false;
  const shelf=$('.moreShelf');
  if(!shelf)return;
  shelf.hidden=true;shelf.replaceChildren();
  $('.writeArea').classList.remove('expanded');
  $('.addBtn').setAttribute('aria-expanded','false');
  $('.addBtn').title='Anexar';
  $('.addBtn').setAttribute('aria-label','Anexar');
  if(follow)scrollEnd();
}
function echoSend(){
  playMotion($('.composer'),[{transform:'scale(1)'},{transform:'scale(.984,.975)',offset:.3},{transform:'scale(1.007,1.01)',offset:.7},{transform:'none'}],340);
  playMotion($('.sendBtn svg'),[{transform:'translateY(0)'},{transform:'translateY(-24px)',opacity:0}],180);
}
function arrival(node,sent){
  if(!node)return;
  playMotion(node,sent?[
    {opacity:.28,transform:'translate3d(9px,18px,0) scale(.86)'},
    {opacity:1,transform:'translate3d(-1px,-2px,0) scale(1.018)',offset:.7},
    {opacity:1,transform:'none'}
  ]:[{opacity:0,transform:'translate(-5px,9px) scale(.97)'},{opacity:1,transform:'none'}],sent?355:265);
}
