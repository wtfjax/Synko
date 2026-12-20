/* Mídia local. Nenhuma captura inicia ao abrir a tela ou ao receber mensagens. */
const MAX_BYTES=2*1024*1024, MAX_SECONDS=120;
const WEBM='audio/webm;codecs=opus';
const voiceName=iphone||pcProfile||universal?/^Synko-Voz-([1-9]\d{0,2})s-[0-9a-f]{8}\.(?:webm|m4a)$/:/^Synko-Voz-([1-9]\d{0,2})s-[0-9a-f]{8}\.webm$/;
let recording=null,videoSession=null,player=null,delivery=null,lensFront=false;
const isVoice=m=>m.kind==='file'&&voiceName.test(m.name)&&Number(voiceName.exec(m.name)[1])<=MAX_SECONDS&&m.size>=32&&m.size<=MAX_BYTES;
const durationLabel=s=>Math.floor(s/60)+':'+String(Math.floor(s%60)).padStart(2,'0');
const tracksOff=stream=>stream?.getTracks().forEach(track=>track.stop());
const bars=(n,pattern=false)=>`<span class="level" aria-hidden="true">${Array.from({length:n},(_,i)=>`<i style="height:${pattern?5+Math.round(20*Math.abs(Math.sin(i*1.24)*Math.cos(i*.33))):4}px"></i>`).join('')}</span>`;
const voicePlay=(id)=>tool('listen:'+id,'Reproduzir áudio','play','disc play',18);
function voiceCard(m,cls){
  const secs=Number(voiceName.exec(m.name)[1]);
  return `<div class="${cls} voiceBubble">
    <div class="voiceIn">${voicePlay(m.id)}${bars(29,true)}
      <span class="clipTime">${durationLabel(secs)}</span>${tool('file:'+m.id,'Detalhes do áudio','info','infoBtn',18)}</div>
    <div class="beneath"><span>Áudio</span>${stamp(m)}</div></div>`;
}
function stopPlayback(){
  const p=player;
  if(!p)return;
  player=null;
  if(p.audio){p.audio.pause();p.audio.removeAttribute('src');p.audio.load();}
  if(p.url)URL.revokeObjectURL(p.url);
  p.button.innerHTML=ico('play',18);p.button.setAttribute('aria-label','Reproduzir áudio');
  p.button.title='Reproduzir áudio';p.button.disabled=false;
  if(p.clock)p.clock.textContent=durationLabel(p.seconds);
  p.bars.forEach(b=>b.classList.remove('played'));
}
function playVoice(id){
  if(player?.id===id){
    const p=player;
    if(!p.audio){stopPlayback();return;}
    if(!p.audio.paused){p.audio.pause();showPlayback(p,true);}
    else{showPlayback(p,false);p.audio.play().catch(()=>{if(player===p)stopPlayback();});}
    return;
  }
  stopPlayback();
  const button=$('[data-action="listen:'+id+'"]');
  if(!button)return;
  const item=items.find(m=>m.id===id);
  if(!item||!isVoice(item))return;
  const block=button.parentElement;
  player={id,button,bars:$$('.level i',block),clock:$('.clipTime',block),
    seconds:Number(voiceName.exec(item.name)[1])};
  button.innerHTML=ico('circle-dashed',18,'spin');
  post('voice',{id});
}
function audioData(data){
  if(!player||player.id!==data.id)return;
  try{
    if(!data.data||data.data.length>2800000)throw Error();
    const raw=atob(data.data),bytes=new Uint8Array(raw.length);
    for(let i=0;i<raw.length;i++)bytes[i]=raw.charCodeAt(i);
    playBlob(new Blob([bytes],{type:(iphone||pcProfile||universal)&&data.format==='m4a'?'audio/mp4':WEBM}));
  }catch{stopPlayback();toast('Esse áudio não está mais disponível aqui.');}
}
function showPlayback(p,paused){
  p.button.innerHTML=ico(paused?'play':'pause',18);
  p.button.title=paused?'Continuar áudio':'Pausar áudio';
  p.button.setAttribute('aria-label',p.button.title);
}
function playBlob(blob){
  const p=player;
  if(!p)return;
  const audio=p.audio=new Audio();
  audio.src=p.url=URL.createObjectURL(blob);
  const fail=()=>{if(player===p){stopPlayback();toast('Não consegui reproduzir o áudio neste aparelho.');}};
  audio.onended=()=>{if(player===p)stopPlayback();};
  audio.onerror=fail;
  audio.ontimeupdate=()=>{
    if(player!==p)return;
    const ratio=audio.currentTime/(Number.isFinite(audio.duration)&&audio.duration>0?audio.duration:p.seconds);
    p.bars.forEach((b,i)=>b.classList.toggle('played',i/p.bars.length<ratio));
    if(p.clock)p.clock.textContent=durationLabel(audio.currentTime);
  };
  showPlayback(p,false);
  audio.play().catch(fail);
}
function requestProblem(error){
  if(error?.name==='NotAllowedError'||error?.name==='SecurityError')return 'Permita o acesso à câmera nas permissões do Synko ou envie uma foto já salva.';
  if(error?.name==='NotFoundError'||error?.name==='OverconstrainedError')return 'Não encontrei uma câmera neste aparelho.';
  if(error?.name==='NotReadableError')return 'Outro aplicativo pode estar usando a câmera. Feche-o e tente novamente.';
  return 'Não foi possível abrir a câmera. Você pode escolher uma foto salva.';
}
function releaseCamera(){
  const c=videoSession;if(!c)return;
  if(delivery===c)delivery=null;
  videoSession=null;tracksOff(c.stream);
  if(c.url)URL.revokeObjectURL(c.url);
}
async function camera(front=false){
  if(!online()||recording||delivery)return;
  if(iphone){if(dialog.open)close();stopPlayback();releaseCamera();post('camera');return;}
  stopPlayback();releaseCamera();lensFront=front;
  const c=videoSession={};
  modal('camera','Tirar foto',`<div class="cameraStage"><video muted playsinline autoplay ${front?'class="selfie"':''}></video></div>
    <div class="cameraBar"><span class="hint">Abrindo câmera…</span></div>`);
  try{
    const stream=await navigator.mediaDevices.getUserMedia({video:{facingMode:{ideal:front?'user':'environment'},width:{ideal:1920},height:{ideal:1080}},audio:false});
    if(videoSession!==c||!online()||document.hidden){tracksOff(stream);if(videoSession===c)close();return;}
    c.stream=stream;
    const video=$('video',dialog);video.srcObject=stream;await video.play();
    if(videoSession!==c)return;
    video.classList.toggle('selfie',stream.getVideoTracks()[0].getSettings().facingMode==='user');
    $('.cameraBar').innerHTML=btn('snap','Fotografar','','shutter')+(phone?tool('flip','Trocar câmera','switch-camera','disc'):'');
  }catch(err){
    if(videoSession!==c)return;
    releaseCamera();
    modal('camera','Tirar foto',`<div class="cameraError">${ico('camera',30)}<p class="hint">${esc(requestProblem(err))}</p></div>
      ${action('pick:photos','Escolher foto','image-plus','primary full')}`);
  }
}
function snap(){
  const c=videoSession,video=$('video',dialog);
  if(!video?.videoWidth||!c||c.busy)return;
  c.busy=true;
  const surface=document.createElement('canvas'),scale=Math.min(1,1920/Math.max(video.videoWidth,video.videoHeight));
  surface.width=Math.round(video.videoWidth*scale);surface.height=Math.round(video.videoHeight*scale);
  surface.getContext('2d').drawImage(video,0,0,surface.width,surface.height);tracksOff(c.stream);
  function preview(blob){
    if(videoSession!==c)return;
    if(!blob||blob.size>MAX_BYTES){close();toast('A foto ficou grande demais. Tente pela galeria.');return;}
    c.blob=blob;c.url=URL.createObjectURL(blob);
    $('.cameraStage').innerHTML=`<img alt="Foto a enviar" src="${c.url}">`;
    $('.cameraBar').innerHTML=action('retake','Refazer','rotate-ccw')+action('send-clip','Enviar','arrow-up','primary');
  }
  surface.toBlob(blob=>{
    if(blob&&blob.size>MAX_BYTES)surface.toBlob(preview,'image/jpeg',.72);else preview(blob);
  },'image/jpeg',.91);
}
function deliverMedia(){
  const clip=videoSession;
  if(!clip?.blob||delivery||!online())return;
  stopPlayback();delivery=clip;
  const b=$('[data-action="send-clip"]');if(b)b.disabled=true;
  const reader=new FileReader();
  reader.onload=()=>{
    if(delivery!==clip||!online()||clip!==videoSession){if(delivery===clip)delivery=null;return;}
    post('capture',{type:'photo',seconds:0,data:reader.result.split(',')[1],format:'jpg'});
  };
  reader.onerror=()=>finishDelivery({ok:false});reader.readAsDataURL(clip.blob);
}
function finishDelivery(data){
  const clip=delivery;delivery=null;if(!clip)return;
  if(!data.ok){
    const b=$('[data-action="send-clip"]');if(b)b.disabled=false;
    toast('Não consegui preparar o envio. Confira a conexão e o espaço disponível.');return;
  }
  if(clip===videoSession)close();
}
function stopMedia(){
  if(attachOpen)collapseAttachments();discardVoice();stopPlayback();releaseCamera();delivery=null;
}
function suspendMedia(){
  if(recording)discardVoice();
  if(videoSession&&!videoSession.blob)close();
  stopPlayback();
}
