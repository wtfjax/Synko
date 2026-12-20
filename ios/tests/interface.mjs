// Test the real embedded scripts with in-memory native ports. No real files,
// devices, network, camera or microphone are opened by the simulated actions.
import assert from 'node:assert/strict';
import {readFileSync as read} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {createContext,runInContext,Script} from 'node:vm';
process.chdir(fileURLToPath(new URL('../..',import.meta.url)));

for (const ios of [true,false]) {
  const raw=read(ios?'ios/Generated/Synko.html':'build/universal/Synko.html','utf8');
  assert.match(raw,/connect-src 'none'/);
  if(ios)assert.match(raw,/-webkit-backdrop-filter:(blur\([^)]+\)[^;]*);backdrop-filter:\1/);
  assert.doesNotMatch(raw,/previewEvents|fixtures|Serra da Mantiqueira|(?:src|href)=["'](?:https?:|\/\/|file:)|@import\b|@appIcon|url\("@font"\)|\uFFFD|\b(?:fetch|WebSocket|XMLHttpRequest|sendBeacon)\s*\(/);
  const scripts=Array.from(raw.matchAll(/<script>([\s\S]*?)<\/script>/g),m=>m[1]);
  assert.equal(scripts.length,2);
  scripts.forEach(code=>new Script(code));
  const icons=new Set(Array.from(raw.matchAll(/<symbol id="i-([\w-]+)"/g),m=>m[1]));
  const events=[],nodes=new Map();
  const postMessage=text=>events.push(JSON.parse(text));
  function node(key){
    if(!nodes.has(key)){
      const classes=new Set();
      nodes.set(key,{innerHTML:'',textContent:'',value:'',open:false,hidden:key==='.searchChat',dataset:{},scrollTop:0,
        style:{setProperty(k,v){this[k]=v}},classList:{add(v){classes.add(v)},remove(v){classes.delete(v)},
        toggle(v,yes){if(yes)classes.add(v);else classes.delete(v)},contains(v){return classes.has(v)}},
        focus(){},blur(){},select(){},setSelectionRange(start,end){this.selectionStart=start;this.selectionEnd=end},
        querySelectorAll(){return []},querySelector:node,setAttribute(){},removeAttribute(){},
        replaceChildren(){this.innerHTML=''},showModal(){this.open=true},close(){this.open=false}});
    }
    return nodes.get(key);
  }
  const win=ios?{webkit:{messageHandlers:{synko:{postMessage}}}}:{chrome:{webview:{postMessage}}};
  const env=createContext({window:win,document:{documentElement:node('html'),querySelector:node,querySelectorAll:()=>[]},
    matchMedia:q=>({matches:q==='all'}),innerWidth:ios?390:1240,requestAnimationFrame(){},setTimeout(){},clearTimeout(){},
    setInterval(){},clearInterval(){},navigator:{},URL,Blob,atob,performance});
  const test=code=>runInContext(code,env,{timeout:3000});
  const end=scripts[1].indexOf('window.synkoReceive=receive;');
  assert.ok(end>0);
  test(scripts[0]);test(scripts[1].slice(0,end));
  const send=data=>test('receive('+JSON.stringify(data)+')');
  const act=s=>test('act('+JSON.stringify(s)+')');
  const draw=()=>node('#overlay').innerHTML;
  const last=data=>assert.deepEqual(events.pop(),data);
  assert.equal(test('iphone'),ios);
  assert.equal(test('pcProfile'),false);assert.equal(test('universal'),true);
  assert.equal(test('narrow.matches'),ios);
  test('post("sync")');last({k:'sync'});
  const sid='c'.repeat(32),id='d'.repeat(32);
  const state={k:'state',contact:'a'.repeat(32),contacts:[],platform:ios?'iPhone':'Windows',self:ios?'iPhone':'Meu PC',peer:'Aparelho <b>',addr:'192.168.1.2',mode:'Wi-Fi local',state:'idle',known:false};
  send({k:'prefs',color:'light',accent:'silver',motion:'auto'});send({k:'sync',items:[]});send(state);
  const entry=test('homeMain()+welcome()');
  assert.doesNotMatch(entry,/Aparelho <b>|Android e escolha o celular/);
  assert.match(entry,/192\.168\.1\.2/);
  assert.match(entry,/Conectar por IP/);
  assert.match(entry,/Conecte dois aparelhos/);
  assert.equal(entry.includes('data-action="scan"'),!ios);
  act('connect');assert.match(draw(),/Conectar aparelhos/);
  act('direct-help');assert.match(draw(),/Sem roteador/);assert.doesNotMatch(draw(),/data-action="direct"/);
  if(ios){
    act('settings');assert.match(draw(),/Permissões do Synko/);assert.doesNotMatch(draw(),/Senha da rede/);
    act('local-settings');assert.equal(events.pop().k,'local-settings');
  }else{
    act('close');act('scan');last({k:'scan'});
    send({k:'nearby',items:[{name:'Mac 42CC',ip:'192.168.1.9'}]});
    assert.match(test('homeMain()'),/Mac 42CC/);
    act('join:192.168.1.9');last({k:'connect',ip:'192.168.1.9'});
  }
  send({...state,state:'off'});assert.match(test('homeMain()'),/data-action="wake"/);send(state);
  act('manual');
  for (const address of ['1.2.3.4.5','0.0.a.0','192.168.1.256','1.2.3.','::1']){
    node('#addr').value=address;act('ipgo');assert.equal(events.length,0);
  }
  node('#addr').value='192,168,001,011';act('ipgo');last({k:'connect',ip:'192.168.1.11'});
  send({...state,state:'pair',code:'02134456'});
  assert.match(draw(),/0213 4456/);assert.match(draw(),/Aparelho &lt;b&gt;/);
  act('approve');last({k:'approve',code:'02134456'});assert.match(draw(),/Aguardando/);
  send({...state,state:'online',known:true,sid});
  assert.equal(test('opened&&online()&&!dialog.open'),true);
  const message='Oi! <div> 🌍\nçã';
  const command=o=>({...o,sid});
  node('#message').value=' '+message+' ';act('send');last(command({k:'text',text:message}));
  assert.equal(node('#message').value,'');act('more');assert.match(node('.moreShelf').innerHTML,/Câmera/);
  for(const type of ['any','audio','video','document','folder','apk','photos']){
    act('pick:'+type);last(command({k:'pick',type}));
  }
  const voice={kind:'file',id,name:'Synko-Voz-7s-08acdef0.m4a',out:false,at:Date.now(),s:'done',size:190};
  env.voice=voice;assert.equal(test('isVoice(voice)'),true);
  send({k:'sync',items:[voice]});
  act('file:'+id);assert.match(draw(),ios?/No Meu iPhone › Synko/:/Downloads\/Synko/);
  if(ios){
    act('share:'+id);last({k:'share',sid,id});act('view:'+id);last({k:'view',sid,id});
    act('downloads');assert.match(draw(),/Explorar arquivos/);
    act('browse');assert.equal(events.pop().k,'browse');
    act('camera');last({k:'camera',sid});
    send({k:'nativePhoto',sid:'invalid',data:Buffer.alloc(64).toString('base64')});assert.equal(test('videoSession'),null);
  }else act('close');
  // The microphone requests native dictation, even when web audio is available.
  env.MediaRecorder=win.MediaRecorder={isTypeSupported:()=>true};
  env.navigator.mediaDevices={getUserMedia(){throw Error('Web capture requested')}};
  assert.doesNotMatch(raw,/Abrindo microfone|Gravando|rec-start|nativeVoice/i);
  const field=node('#message'), mic=node('.micBtn');
  field.maxLength=5000;
  field.value='Oi, hoje';field.setSelectionRange(3,3);
  const before=events.length;
  const startDictation=()=>{
    act('mic');
    const request=events.pop();
    assert.ok(request?.id);
    assert.deepEqual(request,command({k:'dictate',type:'start',id:request.id}));
    send({k:'dictation',id:request.id,phase:'live'});
    assert.equal(mic.dataset.phase,'live');
    assert.equal(node('.composerTools .sendBtn').disabled,true);
    return request.id;
  };
  const take=startDictation();
  act('send');assert.equal(field.value,'Oi, hoje');
  act('mic');last(command({k:'dictate',type:'stop',id:take}));
  send({k:'dictation',id:take,phase:'working'});
  assert.equal(mic.dataset.phase,'working');
  send({k:'dictation',id:take,phase:'text',text:' tudo bem '});
  assert.equal(mic.dataset.phase,'idle');
  assert.equal(field.value,'Oi, tudo bem hoje');
  assert.equal(field.selectionEnd,'Oi, tudo bem'.length);
  assert.equal(node('.sendBtn').disabled,false);
  for(const reason of ['cancel-mic','suspend']){
    const cancelled=startDictation();
    if(reason==='suspend')send({k:reason});else act(reason);
    last(command({k:'dictate',type:'cancel',id:cancelled}));
    send({k:'dictation',id:cancelled,phase:'text',text:'ignorar'});
    assert.equal(mic.dataset.phase,'idle');
    assert.equal(field.value,'Oi, tudo bem hoje');
  }
  assert.equal(events.length,before,'O ditado não deve enviar texto nem áudio automaticamente');
  field.value+='?';act('send');last(command({k:'text',text:'Oi, tudo bem hoje?'}));
  act('copy:'+id);last(command({k:'copy',id,text:voice.name}));
  for(const k of ['pause','resume','cancel']){act(k+':'+id);last(command({k,id}))}
  act('settings');act('color:night');last(command({k:'pref',key:'color',value:'night'}));
  assert.equal(node('html').dataset.theme,'night');act('motion');last(command({k:'pref',key:'motion',value:'off'}));
  assert.match(draw(),/Notificações/);
  act('notifications');assert.match(draw(),/Testar notificação/);
  assert.equal(test('alerts&&!alertPreviews'),true);
  act('notification-test');last(command({k:'notification-test'}));
  act('previews');last(command({k:'pref',key:'previews',value:'on'}));
  act('alerts');last(command({k:'pref',key:'alerts',value:'off'}));assert.doesNotMatch(draw(),/Testar notificação/);
  act('notification-test');assert.equal(events.length,0);
  act('alerts');last(command({k:'pref',key:'alerts',value:'on'}));
  send({k:'notification-status',blocked:true});assert.match(draw(),/Permita as notificações/);
  if(ios){act('notification-settings');last(command({k:'notification-settings'}));}
  send({k:'notification-status',blocked:false});assert.match(draw(),/Testar notificação/);
  send({k:'notification-open',contact:'b'.repeat(32)});assert.equal(test('sheet'),"notifications");
  send({k:'notification-open',contact:state.contact});assert.equal(test('opened&&!dialog.open'),true);
  assert.equal(events.length,0);
  act('about');assert.match(draw(),/Synko 0\.7\.0/);
  act('licenses');
  assert.ok(test('ASSETS.licenses').includes(read('LICENSE','utf8').trim()),'Licença do Synko ausente');
  assert.match(draw(),/MIT License/);
  for (const name of ['Lucide','Manrope','WebView2','Go','Whisper','whisper.cpp','miniaudio']) assert.ok(draw().includes(name),name);
  for(const n of nodes.values())for(const match of n.innerHTML.matchAll(/href="#i-([^"]+)"/g)){
    assert.ok(icons.has(match[1]),'Ícone ausente '+match[1]);
  }
  send({...state,state:'off',known:true,sid:''});
  node('#message').value='off';const count=events.length;act('send');assert.equal(events.length,count);
  console.log('OK',ios?'iPhone':'Windows Universal','• interface, vínculo, texto, ditado, cópia, anexos, ajustes, arquivos e ações fora da sessão.');
}
