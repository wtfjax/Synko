// Only user gestures on a rendered anchor may leave the local chat.
// The native shell also checks the scheme and opens the system browser.
function webAddress(value){
  if(!value||value.length>5000||/[\s\\\x00-\x1f\x7f\u202a-\u202e\u2066-\u2069]/u.test(value))return '';
  const explicit=/^https?:\/\//i.test(value);
  const source=explicit?value:'https://'+value;
  const authority=source.slice(source.indexOf('//')+2).split(/[/?#]/,1)[0];
  if(!authority||authority.includes('@')||authority.includes('%'))return '';
  try{
    const u=new URL(source);
    if(!/^https?:$/.test(u.protocol)||!u.hostname||u.username||u.password||u.href.length>8192)return '';
    if(!explicit&&!/^(?:www\..+|.+\.(?:[a-z]{2}|com|net|org|edu|gov|info|pro|tech|app|site|online|cloud|dev|blog|shop|xyz|art|digital|social|link|store|live|news|media|wiki|travel|email|local|xn--[a-z0-9-]+))$/i.test(u.hostname))return '';
    if(!u.hostname.startsWith('[')&&u.hostname.split('.').some(s=>!s||s.startsWith('-')||s.endsWith('-')))return '';
    return u.href;
  }catch{return '';}
}
function messageText(text){
  // Start at a word boundary and consume a complete candidate once. This
  // avoids linking parts of e-mails, custom URL schemes and HTML fragments.
  const candidates=/(^|[\s([{<"'“‘])((?:https?:\/\/|(?:[\p{L}\d][\p{L}\d-]{0,62}\.))[^<>"'“”‘’\s]+)/giu;
  let result='',end=0;
  for(const match of text.matchAll(candidates)){
    const start=match.index+match[1].length;
    let label=match[2].replace(/[.,;:!?…]+$/u,'');
    for(const [left,right] of [['(',')'],['[',']'],['{','}']]){
      let extra=label.split(right).length-label.split(left).length;
      while(extra-->0&&label.endsWith(right))label=label.slice(0,-1);
    }
    label=label.replace(/[.,;:!?…]+$/u,'');
    const url=webAddress(label);
    if(!url)continue;
    result+=esc(text.slice(end,start))+`<a class="messageLink" dir="ltr" href="${esc(url)}" rel="noopener noreferrer" draggable="false" title="${esc(url)}">${esc(label)}</a>`;
    end=start+label.length;
  }
  return result+esc(text.slice(end));
}
function openMessageLink(event){
  const link=event.target.closest('a.messageLink');
  if(!link)return false;
  event.preventDefault();
  if(event.button>1||!event.isTrusted)return true;
  const url=webAddress(link.getAttribute('href'));
  if(url)post('open-link',{url});
  return true;
}
function card(m){
  return bubble(m)+tool('copy:'+m.id,m.kind==='text'?'Copiar mensagem':'Copiar nome do arquivo','copy','copyMessage',15);
}
function copyMessage(id){
  const m=items.find(x=>x.id===id);
  if(m)post('copy',{id,text:m.kind==='text'?m.name:(m.saved||m.name)});
}
function copied(id){
  if(!/^[\da-f]{32}$/.test(id))return;
  const b=$(`[data-action="copy:${id}"]`,chat);
  if(!b)return;
  clearTimeout(b.copyTimer);
  const label=b.title;
  b.classList.add('copied');
  b.innerHTML=ico('check',16);
  b.setAttribute('aria-label','Copiado');
  b.copyTimer=setTimeout(()=>{
    b.innerHTML=ico('copy',15);
    b.classList.remove('copied');
    b.setAttribute('aria-label',label);
  },1550);
}
