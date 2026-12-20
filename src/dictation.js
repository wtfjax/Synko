// Only explicit clicks start capture. The native engine returns text, never
// audio bytes. The existing Send action is the only route to another device.
let utterance=0;
const dictationErrors={
  denied:'Permita o uso do microfone pelo Synko nos ajustes do aparelho.',
  microphone:'Microfone indisponível. Confira a permissão e se outro aplicativo está usando o microfone.',
  empty:'Não entendi a fala. Tente ditar de novo.',
  limit:'Faltou espaço na mensagem. Divida o texto em duas partes.',
  model:'Não consegui iniciar o ditado offline. Verifique a instalação do Synko.',
  timeout:'O ditado demorou demais. Tente uma frase mais curta.',
  busy:'Aguarde um instante antes de ditar de novo.'
};
function paintMic(){
  const b=$('.micBtn'),c=$('.cancelMic'),r=recording;
  if(!b||!c)return;
  const live=r?.phase==='live',busy=r?.phase==='working';
  const label=live?'Parar e transcrever':busy?'Cancelar transcrição':r?'Cancelar ditado':'Ditar mensagem';
  b.dataset.phase=r?.phase||'idle';
  b.title=label;
  b.setAttribute('aria-label',label);
  b.setAttribute('aria-pressed',String(live));
  b.innerHTML=live?ico('square',17):r?ico('circle-dashed',21,'spin'):ico('mic',23);
  c.hidden=!live;
  const send=$('.composerTools .sendBtn');
  if(send)send.disabled=!!r||!$('#message')?.value.trim();
  $('.composer')?.classList.toggle('dictating',!!r);
}
function armDictation(r,delay){
  clearTimeout(r.timeout);
  r.timeout=setTimeout(()=>{
    if(recording!==r)return;
    if(r.phase==='live'){finishVoice();return;}
    discardVoice();toast(dictationErrors.timeout);
  },delay);
}
function discardVoice(cancel=true){
  const r=recording;
  if(!r)return;
  recording=null;clearTimeout(r.timeout);
  if(cancel)post('dictate',{type:'cancel',id:r.id});
  paintMic();
}
function beginVoice(){
  if(recording){
    if(recording.phase==='live')finishVoice();
    else discardVoice();
    return;
  }
  const field=$('#message');
  if(!field||!online()||delivery||videoSession||document.hidden||dialog.open)return;
  stopPlayback();
  const r=recording={id:Date.now().toString(36)+'-'+(++utterance).toString(36),
    phase:'waiting',sid:state.sid,contact:state.contact,field};
  paintMic();armDictation(r,60000);
  post('dictate',{type:'start',id:r.id});
}
function finishVoice(){
  const r=recording;
  if(!r||r.phase!=='live')return;
  r.phase='working';paintMic();armDictation(r,180000);
  post('dictate',{type:'stop',id:r.id});
}
function insertDictation(field,words){
  const text=words.trim();
  if(!text){toast(dictationErrors.empty);return;}
  // Keep the user's typing, including any selection. Use the current caret
  // so typing while the device processes speech never loses a character.
  const at=field.selectionEnd??field.value.length;
  const left=field.value.slice(0,at),right=field.value.slice(at);
  const joinLeft=left&&!/[\s([{\/-]$/u.test(left)&&!/^[.,;:!?…)\]}]/u.test(text)?' ':'';
  const joinRight=right&&!/^[\s.,;:!?…)\]}]/u.test(right)?' ':'';
  const phrase=joinLeft+text+joinRight;
  if(field.value.length+phrase.length>field.maxLength){
    toast(dictationErrors.limit);return;
  }
  draft=field.value=left+phrase+right;
  const caret=at+joinLeft.length+text.length;
  field.setSelectionRange(caret,caret);
  resize();
  if(!phone&&!dialog.open)field.focus({preventScroll:true});
  if(caret===draft.length)field.scrollTop=field.scrollHeight;
  playMotion($('.micBtn'),[{transform:'scale(.76)'},{transform:'scale(1.07)'},{transform:'none'}],280);
}
function dictationEvent(data){
  const r=recording;
  if(!r||r.id!==data.id)return;
  if(!online()||document.hidden||r.sid!==state.sid||r.contact!==state.contact||r.field!==$('#message')){
    discardVoice();return;
  }
  if(data.phase==='live'){
    if(r.phase!=='waiting')return;
    r.phase='live';paintMic();armDictation(r,60000);
  }else if(data.phase==='working'){
    if(r.phase!=='working'){r.phase='working';paintMic();armDictation(r,180000);}
  }else if(data.phase==='text'){
    discardVoice(false);
    if(typeof data.text==='string')insertDictation(r.field,data.text);
  }else if(data.phase==='failed'||data.phase==='cancelled'){
    discardVoice(false);
    if(data.phase==='failed')toast(dictationErrors[data.error]||dictationErrors.model);
  }
}
