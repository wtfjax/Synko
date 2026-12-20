// Data and bridge messages are confined to these test frames.
const cases=[
  ['Mac',1110,728],['Linux',1000,655],['Windows',1080,720],['iPhone',393,770],
  ['Android',393,820],['Mac',1560,950],['Windows',800,510],['Linux',750,635],['Mac',880,740],['Windows',972,700],['Mac',1044,706],['Linux',360,495],['iPhone',320,568],['Android',360,640]
];
const report=document.querySelector('output'), container=document.getElementById('screen');
const good=[],failed=[];
function simulated(p){
    const events=window.testOut=[],send=json=>events.push(JSON.parse(json));
    const invalid=window.testIssues=[];
    window.addEventListener('error',e=>invalid.push(e.message));
    window.addEventListener('unhandledrejection',e=>invalid.push(String(e.reason)));
    if(p==='Windows'){
        window.chrome=window.chrome||{};
        window.chrome.webview={postMessage:send,addEventListener:(k,fn)=>{window.testNotify=m=>fn({data:JSON.stringify(m)})}};
    }else if(p==='Android'){
        window.SynkoAndroid={post:send};
    }else{
        Object.defineProperty(window,'webkit',{configurable:true,value:{messageHandlers:{synko:{postMessage:send}}}});
    }
}
function loadView([platform,w,h]){
    const iframe=document.createElement('iframe');
    iframe.width=w;iframe.height=h;
    const hook='<script>('+simulated.toString()+')("'+platform+'");<'+'/script>';
    return new Promise(resolve=>{
        iframe.onload=async()=>{await iframe.contentDocument.fonts.ready;resolve(iframe.contentWindow)};
        iframe.srcdoc=screens[platform==='iPhone'?1:0].replace('<head>','<head>'+hook);
        container.replaceChildren(iframe);
    })
}
async function test(index,preview=false){
    const c=cases[index],p=c[0],name=p+' '+c[1],w=await loadView(c);
    const d=w.document,el=selector=>d.querySelector(selector),out=w.testOut;
    const issue=reason=>{throw Error([reason,...w.testIssues].join(' · '))};
    const check=(ok,reason)=>{if(!ok)issue(reason)};
    const recv=w.testNotify||w.synkoReceive;
    const palette={k:'prefs',color:'light',accent:'silver',motion:'off'};
    const state={k:'state',state:'idle',client:false,known:false,contact:'1'.repeat(32),platform:p,
        addr:'192.168.137.254',self:p+' 813E',contacts:[],sid:'',mode:'Wi-Fi local',peer:'',ip:'',code:''};
    const partner=p==='Mac'?'iPhone':'Mac';
    const sid='a'.repeat(32), id2='2'.repeat(32), ip='192.168.50.15';
    const tell=(values={})=>recv({...state,...values});
    const button=(action,where=d)=>where.querySelector('[data-action="'+action+'"]');
    const click=(action,where=d)=>{
        const b=button(action,where);check(b&&b.getBoundingClientRect().width>0,action+' indisponível');b.click();
    };
    function last(k){
        const m=out.at(-1);check(m?.k===k,k+' esperado, recebido '+m?.k);return m;
    }
    const seen=q=>d.body.textContent.includes(q);
    const noOverflow=sel=>{
        const x=el(sel);check(x&&x.clientWidth>0&&x.scrollWidth-x.clientWidth<=2,sel+' com excesso de largura '+(x?x.scrollWidth-x.clientWidth:'ausente'));
    }
    try{
        check(out?.some(v=>v.k==='sync'),'sincronização inicial ausente');
        recv(palette);recv({k:'sync',items:[]});tell();
        const quick=el('#homeBody');
        click('settings');
        check(!!button('tray')===(p==='Windows'),'plataforma da bandeja');
        if(p==='Windows'){
            recv({k:'tray',enabled:false});
            click('tray');check(last('tray').enabled,'ativar bandeja');
            recv({k:'tray',enabled:true});
            check(button('tray').getAttribute('aria-checked')==='true','confirmação da bandeja');
            click('tray');check(!last('tray').enabled,'desativar bandeja');
        }
        click('notifications');
        const checked=key=>button(key)?.getAttribute('aria-checked')==='true';
        check(checked('alerts')&&!checked('previews'),'privacidade inicial');
        noOverflow('#overlay');
        click('notification-test');last('notification-test');
        click('previews');
        check(last('pref').key==='previews'&&last('pref').value==='on'&&checked('previews'),'ativar prévia');
        click('alerts');
        check(last('pref').key==='alerts'&&last('pref').value==='off'&&!button('notification-test')&&!button('previews'),'silenciar');
        click('alerts');check(checked('alerts')&&checked('previews'),'reativar');
        click('previews');check(!checked('previews'),'ocultar prévia');
        recv({k:'notification-status',blocked:true});
        if(p==='Android'||p==='iPhone'){
            click('notification-settings');last('notification-settings');
        }else check(button('notification-test'),'repetir teste no PC');
        noOverflow('#overlay');
        recv({k:'notification-status',blocked:false});
        click('settings');
        check(button('notifications').textContent.includes('Conteúdo oculto'),'resumo das notificações');
        click('close');
        check(seen(state.addr)&&seen(state.self),'IP ou nome ausente');
        noOverflow('#homeBody');noOverflow('.heroCopy strong');
        check(!!button('scan')===(p!=='iPhone'),'busca');
        if(p!=='iPhone'){
            click('scan');last('scan');
            recv({k:'nearby',items:[{name:'Linux 1234',ip}]});
            check(!!button('join:'+ip),'aparelho detectado');
        }
        click('manual',quick);
        el('#addr').value='10.0.999.1';click('ipgo');
        check(el('#ipError')?.textContent,'validação de IP');
        el('#addr').value=ip;click('ipgo');check(last('connect').ip===ip,'endereço incorreto');
        tell({state:'pair',peer:partner,client:true,code:'12345678',ip});
        click('approve');check(last('approve').code==='12345678','confirmação');
        const live={state:'online',client:true,known:true,peer:partner,ip,sid,contacts:[{id:id2,name:'Linux 1234',ip:'192.168.50.20'}]};
        tell(live);
        const entry=el('#message');
        if(c[1]>=740&&c[2]>=550)noOverflow('.quickChips');
        check(entry&&!entry.disabled&&entry.getBoundingClientRect().width>35,'campo de mensagem');
        entry.value='  Temos conexão!  ';entry.dispatchEvent(new w.Event('input',{bubbles:true}));
        click('send');const msg=last('text');check(msg.text==='Temos conexão!'&&msg.sid===sid,'envio');
        const text={kind:'text',name:msg.text,id:'a'.repeat(32),at:Date.now()-36000,s:'done',out:true};
        const file={kind:'file',name:'Documentos.zip',id:'b'.repeat(32),size:361024,at:Date.now(),s:'done',out:false,n:361024};
        recv({k:'item',item:text});recv({k:'item',item:file});
        check(seen(msg.text)&&seen(file.name),'histórico incompleto');
        const linked={...text,out:false,id:'c'.repeat(32),name:'Fotos da viagem em https://exemplo.com.br/album. 📷',at:Date.now()+1};
        recv({k:'item',item:linked});
        if(preview)return;
        for (const row of [text,file,linked]) {
            const copy=button('copy:'+row.id),bubble=copy?.previousElementSibling;
            check(copy&&bubble?.classList.contains('bubble')&&copy.getBoundingClientRect().top>=bubble.getBoundingClientRect().bottom-1,'posição de copiar');
            click('copy:'+row.id);
            const command=last('copy');
            check(command.text===row.name&&command.id===row.id,'cópia do texto original');
            recv({k:'copied',id:row.id});
            check(copy.getAttribute('aria-label')==='Copiado','retorno de cópia');
        }
        const link=el('a.messageLink');
        check(link?.href==='https://exemplo.com.br/album'&&link.textContent.endsWith('/album'),'link');
        link.click();check(!out.some(event=>event.k==='open-link'),'link aberto sem gesto');
        noOverflow('.thread');
        const before=out.length;
        entry.value='Oi, hoje';entry.setSelectionRange(3,3);entry.dispatchEvent(new w.Event('input',{bubbles:true}));
        click('settings');click('notifications');
        recv({k:'notification-open',contact:id2});
        check(el('#overlay').open,'aviso de outro aparelho interrompeu os ajustes');
        recv({k:'notification-open',contact:state.contact});
        check(!el('#overlay').open&&entry.value==='Oi, hoje','abrir aviso sem apagar rascunho');
        click('mic');const start=last('dictate');
        check(start.type==='start'&&start.sid===sid&&start.id,'início do ditado');
        const voice=(phase,data={},id=start.id)=>recv({k:'dictation',id,phase,...data});
        voice('live');
        check(button('mic').dataset.phase==='live'&&button('send').disabled,'microfone ativo');
        check(!/abrindo.*microfone|gravando/i.test(d.body.innerText),'aviso de gravação');
        noOverflow('.entry');
        entry.dispatchEvent(new w.KeyboardEvent('keydown',{bubbles:true,key:'Enter'}));
        check(entry.value==='Oi, hoje','rascunho durante a fala');
        click('mic');check(last('dictate').type==='stop','parar e transcrever');
        voice('working');voice('text',{text:'tudo bem'});
        check(entry.value==='Oi, tudo bem hoje'&&!button('send').disabled,'inserção no cursor');
        click('mic');const second=last('dictate').id;voice('live',{},second);
        click('cancel-mic');check(last('dictate').type==='cancel','cancelar');
        voice('text',{text:'descartar'},second);
        click('mic');const third=last('dictate').id;voice('live',{},third);
        recv({k:'suspend'});voice('text',{text:'descartar'},third);
        check(entry.value==='Oi, tudo bem hoje'&&button('mic').dataset.phase==='idle','cancelamento ou suspensão');
        check(!out.slice(before).some(ev=>['text','capture','rec-start'].includes(ev.k)),'envio automático');
        entry.value='Texto revisado';entry.dispatchEvent(new w.Event('input',{bubbles:true}));
        click('send');check(last('text').text==='Texto revisado','revisão manual');
        click('more');click('pick:folder',el('.moreShelf'));const pick=last('pick');
        check(pick.type==='folder'&&pick.sid===sid,'pasta');
        w.synkoBack();click('tab:files');check(quick.textContent.includes(file.name),'arquivos');
        click('tab:transfers');check(quick.textContent.includes(file.name),'transferências');
        click('tab:home');
        if(c[2]>=655)check(el('.savedRow').getBoundingClientRect().bottom<el('.bottomNav').getBoundingClientRect().top,'contato sob a navegação');
        click('switch:'+id2);click('switch-ok:'+id2);
        const change=last('switch');check(change.id===id2&&change.key===state.contact,'troca de conversa');
        recv({k:'sync',items:[]});tell({contact:id2,known:true,client:false,peer:'Linux 1234',
                                     contacts:[{id:state.contact,name:partner,ip}]});
        check(!seen(file.name)&&!seen(text.name)&&!!button('switch:'+state.contact),'históricos separados');
        click('switch:');check(last('switch').id==='','adicionar aparelho');
        tell({contact:'3'.repeat(32)});
        recv({...palette,color:'night'});
        check(d.documentElement.dataset.theme==='night','tema escuro');
        check(!w.testIssues.length,'erro de script');
        good.push(name);
    }catch(e){failed.push(name+' · '+e.message)}
}
for(const [i,[name]] of cases.slice(0,5).entries()){
    const b=document.createElement('button');b.textContent=name;
    b.onclick=()=>{for(const t of document.querySelectorAll('button'))t.classList.toggle('active',t===b);test(i,true)};
    document.querySelector('nav').append(b);
}
(async()=>{
    for(let i=0;i<cases.length;i++)await test(i);
    report.textContent=good.length+' de '+cases.length+' testes passaram. '+failed.join(' / ');
    report.dataset.done='true';
    document.querySelector('button').click();
})()
