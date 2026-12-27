// Exercise the actual bundled interface with a simulated native bridge.
// Local examples only. No real peer, phone, saved identity or network traffic.
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {createContext,runInContext} from 'node:vm';

function launch(platform) {
  const ios=platform==='iPhone', android=platform==='Android';
  const html=readFileSync(new URL(ios?'../ios/Generated/Synko.html':'../build/universal/Synko.html',import.meta.url),'utf8');
  const [assets,app]=Array.from(html.matchAll(/<script>([\s\S]*?)<\/script>/g),m=>m[1]);
  const nodes=new Map(), events=[];
  const postMessage=raw=>events.push(JSON.parse(raw));
  const window=ios?{webkit:{messageHandlers:{synko:{postMessage}}}}:android?{SynkoAndroid:{post:postMessage}}:{chrome:{webview:{postMessage}}};
  function node(key) {
    if(!nodes.has(key))nodes.set(key,{
      innerHTML:'',textContent:'',value:'',open:false,dataset:{},scrollTop:0,style:{setProperty(){}},
      classList:{add(){},remove(){},toggle(){},contains(){return false}},
      focus(){},blur(){},select(){},querySelector:node,querySelectorAll(){return []},
      setAttribute(k){if(k==='open')this.open=true},removeAttribute(k){if(k==='open')this.open=false},
      replaceChildren(){this.innerHTML=''},showModal(){this.open=true},close(){this.open=false}
    });
    return nodes.get(key);
  }
  const env=createContext({window,document:{documentElement:node('html'),querySelector:node,querySelectorAll:()=>[]},
    matchMedia:()=>({matches:ios||android}),setTimeout(){},clearTimeout(){},requestAnimationFrame(){},
    navigator:{},Blob,URL,performance});
  const run=source=>runInContext(source,env,{timeout:2500});
  const end=app.indexOf('window.synkoReceive=receive;');
  assert.ok(end>0);run(assets);run(app.slice(0,end));
  const receive=data=>run('receive('+JSON.stringify(data)+')');
  const base={k:'state',contact:'a'.repeat(32),contacts:[],platform,self:platform,peer:'Notebook',addr:'192.168.4.11',
    mode:'Wi-Fi local',state:'idle',known:false,client:false};
  const state=(status,extra={})=>receive({...base,state:status,...extra});
  const act=name=>run('act('+JSON.stringify(name)+')');
  const dialog=node('#overlay');
  const check=(pattern=/0012 3456/)=>{
    assert.equal(dialog.open,true,'O código está oculto');
    assert.match(dialog.innerHTML,pattern,'Esperava o código no diálogo ativo');
  };
  receive({k:'sync',items:[]});state('idle');
  return {receive,state,act,check,run,node,dialog,events};
}
const pairing={code:'00123456'};
for(const platform of ['Android','iPhone','Windows']){
  const {receive,state,act,check,run,node,dialog,events}=launch(platform);
  if(platform==='Android'){
    state('error',{receiveUnavailable:true,error:'Falha ao receber.'});
    assert.match(run('localTile()'),/data-action="manual"/);
    assert.doesNotMatch(run('localTile()'),/Ver meu IP/);
    act('connect');assert.match(dialog.innerHTML,/Falha ao receber/);
    assert.doesNotMatch(dialog.innerHTML,/192\.168\.4\.11|endereço acima/);
    state('idle');assert.match(dialog.innerHTML,/192\.168\.4\.11/);act('close');
  }
  act('manual');node('#addr').value='192,168,004,010';act('ipgo');
  assert.deepEqual(events.pop(),{k:'connect',ip:'192.168.4.10'});
  state('connecting');state('pair',pairing);check();
  if(platform==='Android'){
    // An earlier request for Wi-Fi Direct details finishes during pairing.
    receive({k:'group',ssid:'DIRECT-QA',pass:'exemplo',addr:'192.168.49.1'});check();
    receive({k:'group',ssid:''});check();
  }
  dialog.close(); // Simulate loss of the WebView dialog while the app is paused.
  state('pair',pairing);check();
  dialog.close();
  assert.match(run('homeMain()'),/data-action="pair"/);
  act('pair');check();
  assert.deepEqual(events,[]);
  act('approve');assert.deepEqual(events.pop(),{k:'approve',...pairing});
  state('pair',{...pairing,approved:true});check();assert.match(dialog.innerHTML,/Aguardando/);
  state('online',{known:true,sid:'c'.repeat(32)});assert.equal(dialog.open,false);
  state('idle');
  act('connect');state('pair',{code:'80000001'});check(/8000 0001/);
  assert.doesNotMatch(dialog.innerHTML,/Aguardando/);
  act('reject');assert.deepEqual(events.pop(),{k:'reject',code:'80000001'});
  state('idle');assert.equal(dialog.open,false);
  assert.doesNotMatch(run('homeMain()'),/8000 0001|data-action="pair"/);
  state('pair',pairing);check();
  state('off');assert.equal(dialog.open,false);
  assert.equal(events.length,0);
  for(const code of ['',null,12345678,'1234567','123456789','12ab3456','12345678\n']){
    state('pair',{code});act('pair');act('approve');
    assert.equal(dialog.open,false);assert.equal(events.length,0);
  }
  state('pair',pairing);check();act('back');
  assert.deepEqual(events.pop(),{k:'reject',...pairing});
  state('idle');
  dialog.showModal=()=>{throw new Error('WebView ainda retomando')};
  state('pair',pairing);check();
  assert.equal(node('#app').inert,true);
  act('approve');assert.deepEqual(events.pop(),{k:'approve',...pairing});
  act('approve');assert.equal(events.length,0);
  state('idle');assert.equal(dialog.open,false);assert.equal(node('#app').inert,false);
  state('pair',{...pairing,approved:true});check();
  assert.match(dialog.innerHTML,/Aguardando/);
  assert.doesNotMatch(dialog.innerHTML,/data-action="approve"/);
  state('idle');assert.equal(dialog.open,false);
  act('approve');assert.equal(events.length,0);
  console.log('OK',platform,'• IP manual, retomada, confirmação explícita, recusa e limpeza.');
}
