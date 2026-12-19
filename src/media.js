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
  const preview=id==='local',item=items.find(m=>m.id===id);
  if(preview?!recording?.blob:!item||!isVoice(item))return;
  const block=button.parentElement;
  player={id,button,bars:$$('.level i',block),clock:$('.clipTime',block),
    seconds:preview?recording.seconds:Number(voiceName.exec(item.name)[1])};
  button.innerHTML=ico('circle-dashed',18,'spin');
  if(preview)playBlob(recording.blob);else post('voice',{id});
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
function requestProblem(error,kind){
  if(error?.name==='NotAllowedError'||error?.name==='SecurityError')return 'Permita o acesso '+(kind==='camera'?'à câmera':'ao microfone')+' nas permissões do Synko ou envie um arquivo já salvo.';
  if(error?.name==='NotFoundError'||error?.name==='OverconstrainedError')return 'Não encontrei '+(kind==='camera'?'uma câmera':'um microfone')+' neste aparelho.';
  if(error?.name==='NotReadableError')return 'Outro aplicativo pode estar usando '+(kind==='camera'?'a câmera':'o microfone')+'. Feche-o e tente novamente.';
  return 'Não foi possível abrir '+(kind==='camera'?'a câmera':'o microfone')+'. Você pode escolher um arquivo salvo.';
}
function voiceUI(r,phase){
  if(recording!==r)return;
  const zone=$('.recordBar');if(!zone)return;
  $('.writeArea').classList.add('recording');zone.hidden=false;
  const ready=phase==='ready',waiting=phase==='waiting',closing=phase==='stopping';
  const label=waiting?'Abrindo microfone…':closing?'Preparando áudio…':ready?'Mensagem de voz':'Gravando';
  zone.innerHTML=`<div class="recordStatus">${ready?ico('audio-lines',20):waiting||closing?ico('circle-dashed',19,'spin'):'<i class="beat"></i>'}
    <span role="status">${label}</span><time>${durationLabel(r.seconds)}${ready||waiting?'':' / 2:00'}</time></div>
    <div class="recordRow">${tool('discard','Descartar gravação','trash-2','disc',19)}
    ${ready?voicePlay('local'):''}${bars(34,ready)}
    ${ready?tool('send-clip','Enviar áudio','arrow-up','sendBtn clipSend',23):waiting||closing?'':tool('stop-voice','Parar gravação','square','disc stopRec',16)}</div>`;
  scrollEnd();
}
function halt(r){
  clearTimeout(r.timeout);clearInterval(r.meter);
  if(iphone&&r.native){post('rec-cancel',{id:r.native});r.native='';}
  if(r.rec?.state==='recording')try{r.rec.stop();}catch{}
  tracksOff(r.stream);r.stream=null;
  if(r.ctx){r.ctx.close().catch(()=>{});r.ctx=null;}
}
function discardVoice(){
  const r=recording;if(!r)return;
  if(delivery===r)delivery=null;
  recording=null;halt(r);stopPlayback();
  const zone=$('.recordBar');
  if(zone){zone.hidden=true;zone.replaceChildren();$('.writeArea').classList.remove('recording');resize();}
}
function mediaError(r,error){
  if(recording!==r)return;
  discardVoice();
  modal('mic-error','Gravar áudio',`<div class="cameraError">${ico('mic',29)}<p class="hint">${esc(requestProblem(error,'mic'))}</p></div>
    ${action('pick:audio','Escolher áudio','file-audio','primary full')}`);
}
async function beginVoice(){
  if(recording||!online()||delivery)return;
  stopPlayback();
  const r=recording={parts:[],bytes:0,seconds:0};
  $('#message')?.blur();voiceUI(r,'waiting');
  try{
    // A local WKWebView can expose MediaRecorder but deny file-origin capture.
    // Request microphone permission only once through the native app.
    if(iphone)return useNativeVoice(r);
    const mime=window.MediaRecorder?.isTypeSupported(WEBM)?WEBM:universal&&window.MediaRecorder?.isTypeSupported('audio/mp4')?'audio/mp4':'';
    if(!navigator.mediaDevices?.getUserMedia||!mime){
      throw Error();
    }
    const stream=await navigator.mediaDevices.getUserMedia({audio:{channelCount:1,echoCancellation:true,noiseSuppression:true},video:false});
    if(r!==recording||!online()||document.hidden||dialog.open){tracksOff(stream);if(r===recording)discardVoice();return;}
    r.stream=stream;
    const rec=r.rec=new MediaRecorder(stream,{mimeType:mime,audioBitsPerSecond:64000});
    rec.ondataavailable=e=>{
      if(recording!==r||!e.data?.size)return;
      r.bytes+=e.data.size;
      if(r.bytes>MAX_BYTES){discardVoice();toast('Áudio muito grande. Tente uma mensagem mais curta.');return;}
      r.parts.push(e.data);
    };
    rec.onerror=()=>mediaError(r);
    rec.onstop=()=>{
      if(recording!==r)return;
      const elapsed=performance.now()-r.started;
      halt(r);
      if(elapsed<320||!r.bytes){discardVoice();toast('A gravação ficou muito curta.');return;}
      r.seconds=Math.min(MAX_SECONDS,Math.max(1,Math.round(elapsed/1000)));
      r.blob=new Blob(r.parts,{type:mime});r.parts=[];voiceUI(r,'ready');
    };
    stream.getAudioTracks()[0].onended=()=>{if(recording===r&&!r.finishing)finishVoice();};
    r.started=performance.now();rec.start(300);voiceUI(r,'live');
    r.timeout=setTimeout(()=>{if(recording===r)finishVoice();},MAX_SECONDS*1000);
    let analyser,data;
    try{
      r.ctx=new AudioContext();analyser=r.ctx.createAnalyser();analyser.fftSize=512;
      data=new Uint8Array(analyser.fftSize);
      r.source=r.ctx.createMediaStreamSource(stream);r.source.connect(analyser);
      r.ctx.resume().catch(()=>{});
    }catch{analyser=null;}
    const graph=$$('.recordBar .level i'),clock=$('.recordStatus time'),levels=graph.map(()=>4);
    r.meter=setInterval(()=>{
      if(recording!==r)return;
      const seconds=Math.floor((performance.now()-r.started)/1000);
      if(seconds!==r.seconds){r.seconds=seconds;clock.textContent=durationLabel(seconds)+' / 2:00';}
      if(!analyser)return;
      analyser.getByteTimeDomainData(data);
      let peak=0;
      for(const b of data)peak=Math.max(peak,Math.abs(b-128));
      levels.shift();levels.push(Math.min(34,4+peak*.8));
      graph.forEach((bar,i)=>bar.style.height=levels[i]+'px');
    },85);
  }catch(error){
    mediaError(r,error);
  }
}
function finishVoice(){
  const r=recording;
  if(iphone&&r?.native&&!r.finishing){
    r.finishing=true;clearInterval(r.meter);voiceUI(r,'stopping');post('rec-stop',{id:r.native});return;
  }
  if(!r||r.finishing||r.blob||!r.rec||r.rec.state!=='recording')return;
  r.finishing=true;voiceUI(r,'stopping');halt(r);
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
    modal('camera','Tirar foto',`<div class="cameraError">${ico('camera',30)}<p class="hint">${esc(requestProblem(err,'camera'))}</p></div>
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
  const clip=recording||videoSession;
  if(!clip?.blob||delivery||!online())return;
  stopPlayback();delivery=clip;
  const b=$('[data-action="send-clip"]');if(b)b.disabled=true;
  const reader=new FileReader();
  reader.onload=()=>{
    if(delivery!==clip||!online()||(clip!==recording&&clip!==videoSession)){if(delivery===clip)delivery=null;return;}
    post('capture',{type:clip===recording?'voice':'photo',seconds:clip.seconds||0,data:reader.result.split(',')[1],
      ...((iphone||universal)?{format:clip===recording?(clip.blob.type==='audio/mp4'?'m4a':'webm'):'jpg'}:{})});
  };
  reader.onerror=()=>finishDelivery({ok:false});reader.readAsDataURL(clip.blob);
}
function finishDelivery(data){
  const clip=delivery;delivery=null;if(!clip)return;
  if(!data.ok){
    const b=$('[data-action="send-clip"]');if(b)b.disabled=false;
    toast('Não consegui preparar o envio. Confira a conexão e o espaço disponível.');return;
  }
  if(clip===recording){discardVoice();echoSend();}
  if(clip===videoSession)close();
}
function stopMedia(){
  if(attachOpen)collapseAttachments();discardVoice();stopPlayback();releaseCamera();delivery=null;
}
function suspendMedia(){
  if(recording&&!recording.blob)discardVoice();
  if(videoSession&&!videoSession.blob)close();
  stopPlayback();
}
