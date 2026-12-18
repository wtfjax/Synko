import assert from 'node:assert/strict';
import {readFileSync as read} from 'node:fs';
import {fileURLToPath} from 'node:url';
import {createContext, runInContext, Script} from 'node:vm';

process.chdir(fileURLToPath(new URL('..',import.meta.url)));
const html=read('dist/Synko.html','utf8');
const scripts=Array.from(html.matchAll(/<script>([\s\S]*?)<\/script>/g),m=>m[1]);
assert.equal(scripts.length,2);
for(const source of scripts)new Script(source);
assert.ok(Buffer.byteLength(html,'utf16le')<2097120);
assert.match(html,/connect-src 'none'/);
assert.doesNotMatch(html,/(?:src|href)=["'](?:https?:|\/\/|file:)|@import\b|url\("@font"\)|@appIcon|\uFFFD|\b(?:fetch|WebSocket|XMLHttpRequest|sendBeacon)\s*\(/);
assert.doesNotMatch(html,/resetDemo|Math\.random\(|Simular envio|SYNKO_PLATFORM/);
assert.match(html,/The Manrope Project Authors/);
const icons=new Set(Array.from(html.matchAll(/<symbol id="i-([\w-]+)"/g),m=>m[1]));
const code=scripts[1];
const end=code.indexOf("window.synkoReceive=receive;");
assert.ok(end>0);

for(const mobile of [true,false]){
  const outgoing=[];
  const postMessage=s=>outgoing.push(JSON.parse(s));
  const elements=new Map();
  function element(key){
    if(!elements.has(key)){
      const e={innerHTML:'',value:'',open:false,hidden:false,style:{setProperty(k,v){this[k]=v}},dataset:{},scrollTop:0,
        classList:{add(){},toggle(){},remove(){}},focus(){},blur(){},select(){},setAttribute(){},removeAttribute(){},querySelectorAll(){return []},querySelector:element,
        showModal(){this.open=true},close(){this.open=false},replaceChildren(){this.innerHTML=''}};
      elements.set(key,e);
    }
    return elements.get(key);
  }
  const environment=createContext({
    window:mobile?{SynkoAndroid:{post:postMessage}}:{chrome:{webview:{postMessage}}},
    document:{querySelector:element,querySelectorAll:()=>[],documentElement:element('html')},
    matchMedia:q=>({matches:mobile&&q.includes('max-width')}),
    requestAnimationFrame:()=>{},innerWidth:mobile?393:1200,
    setTimeout(){},clearTimeout(){}
  });
  const run=src=>runInContext(src,environment,{timeout:2500});
  run(scripts[0]);run(code.slice(0,end));
  run('post("sync")');
  assert.deepEqual(outgoing.pop(),{k:'sync'});
  assert.equal(run('items.length'),0);
  assert.equal(run('online()'),false);
  run('state={state:"idle",addr:"192.168.1.4"}; devices=[{ip:"192.168.1.4",name:"Teste <p>"}]');
  const initial=run('homeMain()+welcome()');
  assert.doesNotMatch(initial, /Teste <p>/);
  assert.match(initial,mobile?/Usar Wi-Fi Direct/:/Conectar a Teste &lt;p&gt;/);
  if(!mobile){
    run('act("join:192.168.1.4")');
    assert.deepEqual(outgoing.pop(),{k:'connect',ip:'192.168.1.4'});
    run('manualConnect();$("#addr").value="192.168.1.999";act("ipgo")');
    assert.equal(outgoing.length,0);
    run('$("#addr").value="192.168.1.4";act("ipgo")');
    assert.deepEqual(outgoing.pop(),{k:'connect',ip:'192.168.1.4'});
  }
  run('state={state:"pair",peer:"Outro",code:"01234567"};pair()');
  assert.match(element('#overlay').innerHTML,/0123 4567/);
  assert.equal(outgoing.length,0);
  run('act("approve")');
  assert.deepEqual(outgoing.pop(),{k:'approve',code:'01234567'});
  assert.match(element('#overlay').innerHTML,/Aguardando o outro aparelho/);
  run('close();state={state:"online",known:true,peer:"Outro",mode:"Wi-Fi local"};renderChat();attachments()');
  const compose=run('composer()');
  run('renderHome()');
  const dock=element('#home').innerHTML;
  for(const [i,tab] of ['home','transfers','files','home'].entries()){
    assert.ok(dock.includes('data-action="tab:'+tab+'"'));
    run('act("tab:'+tab+'")');
    assert.equal(element('.bottomNav').style['--selected'],i%3);
    assert.ok(element('#homeBody').innerHTML.includes('page '+tab));
    assert.equal(element('#home').innerHTML,dock);
  }
  run('close();act("more")');
  assert.equal(element('.moreShelf').hidden,false);
  assert.match(element('.moreShelf').innerHTML,/data-action="camera"/);
  run('act("more")');
  assert.equal(element('.moreShelf').hidden,true);
  run('attachments()');
  assert.match(compose,/placeholder="Digite uma mensagem"/);
  for(const a of ['mic','more','camera','photos','send','chips','emoji'])assert.ok(compose.includes('data-action="'+a+'"'));
  assert.doesNotMatch(compose,/ask anything|>Plus</i);
  assert.equal(run('prefs.color'),'light');
  assert.equal(run('prefs.accent'),'silver');
  run('receive({k:"prefs",color:"night",accent:"iris"})');
  assert.equal(element('html').dataset.theme,'night');
  assert.equal(element('html').dataset.accent,'silver');
  assert.equal(run('durationLabel(119)'),'1:59');
  assert.equal(run('durationLabel(120)'),'2:00');
  for(const length of [0,1,7,8,10,63,64])assert.equal(run('checkPassword("t".repeat('+length+'))'),length>=8&&length<=63);
  for(const input of ['á','\n',' ','\u200d'])assert.equal(run('checkPassword("z".repeat(9)+'+JSON.stringify(input)+')'),false);
  if(mobile){
    run('state.direct="rede";settings();act("password")');
    assert.match(element('#overlay').innerHTML,/próxima rede/);
    assert.match(element('#overlay').innerHTML,/type="password"/);
    run('$("#newKey").value="a";act("save-key")');
    assert.equal(outgoing.length,0);
    run('$("#newKey").value="v".repeat(8);act("save-key")');
    assert.deepEqual(outgoing.pop(),{k:'password',value:'v'.repeat(8)});
    assert.equal(element('#newKey').value,'');
    run('act("auto-key")');
    assert.deepEqual(outgoing.pop(),{k:'password',value:''});
    run('attachments()');
  }
  for(const type of ['photos','video','document','folder','audio','apk','any']){
    assert.ok(element('#overlay').innerHTML.includes('data-action="pick:'+type+'"'));
    run('act("pick:'+type+'")');
    assert.deepEqual(outgoing.pop(),{k:'pick',type});
    run('attachments()');
  }
  assert.match(element('#overlay').innerHTML,/data-action="camera"/);
  run('close();device();act("sample")');
  assert.deepEqual(outgoing.pop(),{k:'sample'});
  run('$("#message").value=" Ação 👋 <b> ";send()');
  assert.deepEqual(outgoing.pop(),{k:'text',text:'Ação 👋 <b>'});
  assert.equal(element('#message').value,'');
  run('const f={kind:"file",id:"a".repeat(32),s:"running",size:4294967296,loaded:2147483648,out:true,name:"pasta.zip",at:Date.now()};items.push(f)');
  assert.match(run('card(f)'),/aria-valuenow="50"/);
  assert.match(run('card(f)'),/Pausar/);
  run('f.s="paused";act("resume:"+f.id)');
  assert.deepEqual(outgoing.pop(),{k:'resume',id:'a'.repeat(32)});
  assert.match(run('card(f)'),/Retomar/);
  run('f.s="done";f.sha="f".repeat(64);fileInfo(f)');
  const clip=run('card({...f,name:"Synko-Voz-109s-abcd1234.webm",size:134229})');
  assert.match(clip,/Reproduzir áudio/);assert.match(clip,/1:49/);
  assert.doesNotMatch(run('card({...f,name:"Synko-Voz-109s-abcd1234.webm"})'),/Reproduzir áudio/);
  assert.match(element('#overlay').innerHTML,/Conteúdo conferido/);
  assert.match(run('filesPage()'),/pasta.zip/);
  const unsafe=run('card({kind:"text",s:"done",name:"<img src=x> & café",out:false,at:0})');
  assert.doesNotMatch(unsafe,/<img/);
  assert.match(unsafe,/&lt;img src=x&gt; &amp; café/);
  run('close();state.state="off";$("#message").value="não enviado";send()');
  assert.equal(outgoing.length,0);
  assert.equal(element('#message').value,'não enviado');
  const rendered=initial+run('filesPage()+welcome()+card(f)+transferPage()+homeMain()')+
    Array.from(elements.values(),e=>e.innerHTML).join('');
  for(const m of rendered.matchAll(/<use href="#i-([\w-]+)"/g))assert.ok(icons.has(m[1]),m[1]);
  assert.doesNotMatch(rendered,/undefined|NaN/);
}
console.log('OK: interface Android e Windows, temas, envio, anexos, voz, senha, comandos, estados e escape de texto.');
