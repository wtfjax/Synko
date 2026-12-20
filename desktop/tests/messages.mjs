import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {createContext,runInContext} from 'node:vm';
const read=s=>readFileSync(new URL('../../src/'+s,import.meta.url),'utf8');
const posts=[];
const env=createContext({URL,post:(k,v)=>posts.push([k,JSON.stringify(v)]),items:[]});
const app=read('app.js');
runInContext(app.slice(app.indexOf('const esc='),app.indexOf('const empty='))+read('messages.js'),env);
const {messageText,webAddress,openMessageLink,copyMessage}=env;
const links=s=>[...messageText(s).matchAll(/<a [^>]+href="([^"]+)"[^>]*>(.*?)<\/a>/g)].map(m=>m.slice(1));
assert.deepEqual(links('Veja (https://pt.wikipedia.org/wiki/Java_(linguagem)).\nwww.synko.com.br/a?b=1&c=2, github.com/wtfjax/Synko!'),[
  ['https://pt.wikipedia.org/wiki/Java_(linguagem)','https://pt.wikipedia.org/wiki/Java_(linguagem)'],
  ['https://www.synko.com.br/a?b=1&amp;c=2','www.synko.com.br/a?b=1&amp;c=2'],
  ['https://github.com/wtfjax/Synko','github.com/wtfjax/Synko']
]);
assert.deepEqual(links('http://192.168.1.100:3456/teste e [http://[::1]:8080/]'),[
  ['http://192.168.1.100:3456/teste','http://192.168.1.100:3456/teste'],
  ['http://[::1]:8080/','http://[::1]:8080/']
]);
assert.match(messageText('olá 👋 <img src=x onerror="1">'),/^olá 👋 &lt;img src=x onerror=&quot;1&quot;&gt;$/);
for(const raw of ['javascript:alert(1)','file:///a.html','ftp://foo.com','mailto:x@example.com','data:text/html,ok','https://u:p@exemplo.com','https://a.com\\x','x@exemplo.com','https://a.com:99999','https://a.com/\u202efoo','https://','uma_foto.jpg','www','1.0.3','C:\\Windows\\teste.txt']){
  assert.equal(links(raw).length,0,raw);
  assert.equal(webAddress(raw),'',raw);
}
const id='c'.repeat(32),text='  Um & dois\n👋 https://exemplo.com.br  ';
env.items.push({id,kind:'text',name:text});
copyMessage(id);assert.deepEqual(posts.pop(),['copy',JSON.stringify({id,text})]);
env.items[0]={id,kind:'file',name:'Arquivo.pdf',saved:'Arquivo (1).pdf'};
copyMessage(id);assert.equal(JSON.parse(posts.pop()[1]).text,'Arquivo (1).pdf');
copyMessage('outro');assert.equal(posts.length,0);
const event={button:0,target:{closest:()=>({getAttribute:()=>'https://synko.local/'})},preventDefault(){this.blocked=true}};
openMessageLink(event);assert.ok(event.blocked);assert.equal(posts.length,0);
event.isTrusted=true;openMessageLink(event);assert.deepEqual(posts.pop(),['open-link','{"url":"https://synko.local/"}']);
console.log('OK • textos originais, anexos, URLs, pontuação, IPv6 e gestos de abertura.');
