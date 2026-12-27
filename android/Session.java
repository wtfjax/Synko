package br.com.synko.previa;

import android.net.Uri;
import android.os.SystemClock;
import org.json.JSONObject;
import javax.net.ssl.SSLSocket;
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.util.*;
import java.util.concurrent.*;
import static br.com.synko.previa.Wire.*;

final class Session implements Runnable {
    final LinkService app;
    final SSLSocket socket;
    final long begun=System.currentTimeMillis();
    final String host,localIp;
    final String sid=random(16);
    final boolean client;
    volatile boolean remoteDirect;
    final CountDownLatch consent=new CountDownLatch(1);
    final ExecutorService output=Executors.newSingleThreadExecutor();
    final ExecutorService controls=Executors.newSingleThreadExecutor();
    final ConcurrentMap<String,Job> jobs=new ConcurrentHashMap<>();
    final Set<String> texts=Collections.newSetFromMap(new ConcurrentHashMap<String,Boolean>());
    volatile String code="",peer="";
    volatile boolean waiting,accepted,connected,closing,everConnected;
    volatile long lastRead=SystemClock.elapsedRealtime(),lastPing=lastRead;
    volatile Job incoming;
    Wire wire;
    Session(LinkService app,SSLSocket socket){
        this(app,socket,false);
    }
    Session(LinkService app,SSLSocket socket,boolean client){
        this.client=client;
        this.app=app;this.socket=socket;
        host=socket.getInetAddress().getHostAddress();
        localIp=socket.getLocalAddress().getHostAddress();
    }
    void decide(boolean ok){accepted=ok;consent.countDown();if(!ok)shutdown();}
    // At these two points the peer cannot send another frame until we
    // confirm. Watch for a closed connection while the person compares
    // the digits, instead of showing a stale code for the full timeout.
    private boolean awaitConsent(long milliseconds)throws Exception{
        long end=System.nanoTime()+TimeUnit.MILLISECONDS.toNanos(milliseconds);
        int timeout=socket.getSoTimeout();
        try{
            socket.setSoTimeout(250);
            while(!closing&&consent.getCount()!=0){
                long left=end-System.nanoTime();
                if(left<=0)return false;
                if(consent.await(Math.min(left,TimeUnit.MILLISECONDS.toNanos(150)),TimeUnit.NANOSECONDS))break;
                try{wire.in.read();return false;}
                catch(java.net.SocketTimeoutException waitingForUser){/* Still connected. */}
            }
            return accepted&&!closing;
        }finally{
            if(!socket.isClosed())socket.setSoTimeout(timeout);
        }
    }
    void handshake()throws Exception{
        wire=new Wire(socket,client);
        if(client){clientHandshake();}else{serverHandshake();}
        require(!closing&&app.active==this&&app.accepting);
        connected=true;everConnected=true;
        socket.setSoTimeout(40000);
        lastRead=lastPing=SystemClock.elapsedRealtime();
        app.state();
    }
    void clientHandshake()throws Exception{
        String pin=hex(digest().digest(socket.getSession().getPeerCertificates()[0].getEncoded()));
        String old=app.token();
        boolean fresh=old.isEmpty();
        if(!fresh)require(matches(pin,app.prefs.getString("remotePin","")));
        JSONObject hello=wire.expect("hello");
        require(hello.optInt("v")==1);
        peer=LinkService.friendly(get(hello,"name",48),"Dispositivo");
        remoteDirect=hello.optBoolean("direct");
        String nonce=random(32);
        wire.send(obj("k","begin","v",1,"name",app.name,"commit",sha(nonce)));
        String challenge=get(wire.expect("challenge"),"challenge",64);
        require(challenge.matches("[0-9a-f]{64}"));
        String transcript=PREFIX+pin+"|"+nonce+"|"+challenge;
        wire.send(obj("k","proof","nonce",nonce,"proof",fresh?"":proof(old,transcript)));
        JSONObject auth=wire.expect("auth");
        require(auth.opt("pair") instanceof Boolean&&auth.getBoolean("pair")==fresh);
        socket.setSoTimeout(90000);
        if(fresh){
            // connect() already required a visible app when the user dialled.
            // An app switch before "auth" must not drop that outgoing request.
            // LinkService.canConfirm gates both display and consent until
            // the user returns. The original deadline still applies.
            require(app.accepting&&!closing&&app.active==this);
            code=digits(transcript);waiting=true;app.state();
            require(awaitConsent(87000));
        }
        wire.send(obj("k","confirm"));
        JSONObject ready=wire.expect("ready");
        waiting=false;
        String shared=fresh?get(ready,"token",64):old;
        require(shared.matches("[0-9a-f]{64}")&&!closing&&app.active==this&&app.accepting);
        socket.setSoTimeout(10000);
        if(!fresh)peer=app.prefs.getString("peer",peer);
        app.remember(this,peer,shared,pin);
        wire.send(obj("k","paired"));
        wire.expect("online");
    }
    void serverHandshake()throws Exception{
        wire.send(obj("k","hello","v",1,"name",app.name,"direct",localIp.equals(app.groupIp)));
        JSONObject begin=wire.expect("begin");
        require(begin.optInt("v")==1);
        peer=LinkService.friendly(get(begin,"name",48),"Dispositivo");
        String commit=get(begin,"commit",64);
        require(commit.matches("[0-9a-f]{64}"));
        String challenge=random(32);
        wire.send(obj("k","challenge","challenge",challenge));
        JSONObject response=wire.expect("proof");
        String nonce=get(response,"nonce",64);
        require(nonce.matches("[0-9a-f]{64}")&&matches(sha(nonce),commit));
        String transcript=PREFIX+app.identity.pin+"|"+nonce+"|"+challenge;
        String oldToken=app.token();
        boolean known=!oldToken.isEmpty()&&matches(proof(oldToken,transcript),get(response,"proof",64));
        if(!known&&(app.trusted()||!app.visible||!get(response,"proof",64).isEmpty())){
            wire.send(obj("k","blocked","reason",app.trusted()?"paired":"visible"));
            throw new IOException();
        }
        boolean fresh=!known;
        if(fresh){
            code=digits(transcript);
            waiting=true;app.state();
        }
        wire.send(obj("k","auth","pair",fresh));
        socket.setSoTimeout(90000);
        wire.expect("confirm");
        if(fresh){
            require(awaitConsent(Math.max(1,90000-(System.currentTimeMillis()-begun))));
            waiting=false;
        }
        String token=known?oldToken:random(32);
        wire.send(obj("k","ready","token",fresh?token:""));
        socket.setSoTimeout(10000);
        wire.expect("paired");
        require(!closing&&app.active==this&&app.accepting);
        if(!fresh)peer=app.prefs.getString("peer",peer);
        app.remember(this,peer,token,"");
        wire.send(obj("k","online"));
    }
    @Override public void run(){
        try{
            handshake();
            byte[] block=new byte[BLOCK],ib=new byte[32];
            while(!closing){
                int count=wire.in.readInt();
                if(count<0){
                    require(count>=-BLOCK);
                    wire.in.readFully(ib);wire.in.readFully(block,0,-count);
                    String id=new String(ib,StandardCharsets.US_ASCII);
                    Job job=incoming;
                    if(job!=null&&job.id.equals(id)){
                        try{job.acceptBlock(block,-count);}
                        catch(Exception ex){job.fail("failed");send(obj("k","cancel","id",id));}
                    }
                }else handle(wire.json(count));
                lastRead=SystemClock.elapsedRealtime();
            }
        }catch(Exception e){
            if(!closing&&!everConnected){
                StringBuilder diagnostic=new StringBuilder("Sessão inicial");
                int level=0;
                for(Throwable item=e;item!=null&&level++<5;item=item.getCause()){
                    diagnostic.append(' ').append(item.getClass().getSimpleName());
                    for(StackTraceElement frame:item.getStackTrace()){
                        if(frame.getClassName().startsWith("br.com.synko.previa.")){
                            diagnostic.append(" em ").append(frame.getFileName()).append(' ').append(frame.getLineNumber());break;
                        }
                    }
                }
                android.util.Log.i("SynkoLink",diagnostic.toString());
            }
            if(!closing&&everConnected)app.toast("Conexão interrompida. Mantenha os dois aparelhos na mesma rede.");
        }finally{
            shutdown();waiting=false;
            for(Job j:jobs.values())j.fail("failed");
            output.shutdownNow();controls.shutdownNow();app.quitSession(this);
        }
    }
    void shutdown(){
        closing=true;connected=false;consent.countDown();
        try{socket.close();}catch(Exception ignored){}
    }
    boolean inTransfer(){return !jobs.isEmpty();}
    void heartbeat(){
        long now=SystemClock.elapsedRealtime();
        if(now-lastRead>45000){shutdown();return;}
        if(now-lastPing>9500){lastPing=now;send(obj("k","ping"));}
    }
    void send(JSONObject packet){
        if(!connected||closing)return;
        try{controls.execute(()->{
            try{if(connected&&!closing)wire.send(packet);}catch(Exception e){shutdown();}
        });}catch(RejectedExecutionException ignored){}
    }
    void text(String value){
        String t=value.trim();if(t.isEmpty()||t.length()>5000||!connected)return;
        String id=random(16);
        texts.add(id);
        app.record(obj("id",id,"kind","text","name",t,"out",true,"at",System.currentTimeMillis(),"s","waiting"),null,true);
        send(obj("k","text","id",id,"text",t));
    }
    boolean enqueue(LocalFiles.Source source){
        if(!connected||closing||jobs.size()>=48){
            source.clear();app.toast("A conexão ou a fila está indisponível.");return false;
        }
        Job j=new Job(random(16),source.name,source.size,source);
        jobs.put(j.id,j);j.create();
        try{output.execute(j::sendFile);return true;}catch(RejectedExecutionException e){j.fail("failed");return false;}
    }
    void handle(JSONObject p)throws Exception{
        String k=get(p,"k",16);
        if("ping".equals(k)){send(obj("k","pong"));return;}
        if("pong".equals(k))return;
        String id=id(p);Job job=jobs.get(id);
        switch(k){
            case "text":{
                String text=get(p,"text",5000);
                require(!text.trim().isEmpty()&&!app.exists(id));
                app.record(obj("id",id,"kind","text","name",text,"out",false,"at",System.currentTimeMillis(),"s","done"),null,true);
                send(obj("k","ack","id",id));break;
            }
            case "ack":if(texts.remove(id))app.update(id,"done",-1,0,null,null,null);break;
            case "offer":{
                long size=p.getLong("size");
                require(size>=0&&size<=MAX&&!app.exists(id)&&job==null);
                if(incoming!=null){send(obj("k","cancel","id",id));break;}
                String name=clean(get(p,"name",256));
                Job j=new Job(id,name,size,null);
                try{
                    j.sink=new LocalFiles.Sink(app,name,size);j.create();
                    jobs.put(id,j);incoming=j;send(obj("k","go","id",id));
                }catch(Exception e){j.fail("failed");app.toast("Não foi possível gravar em Downloads/Synko. Confira o espaço livre.");send(obj("k","cancel","id",id));}
                break;
            }
            case "go":if(job!=null&&job.out)job.go.countDown();break;
            case "end":
                if(job!=null&&!job.out)job.complete(get(p,"sha",64));break;
            case "done":
                if(job!=null&&job.out)job.acknowledge(get(p,"sha",64));break;
            case "cancel":case "pause":case "resume":control(id,k,false);break;
            default:throw new IOException();
        }
    }
    void control(String id,String command,boolean local){
        Job job=jobs.get(id);if(job==null)return;
        if("cancel".equals(command)){
            job.fail("cancelled");
        }else job.pause("pause".equals(command));
        if(local)send(obj("k",command,"id",id));
    }
    final class Job {
        final String id,name;
        final long size;
        final LocalFiles.Source source;
        final boolean out;
        final MessageDigest hash=digest();
        final CountDownLatch go=new CountDownLatch(1),finished=new CountDownLatch(1);
        volatile LocalFiles.Sink sink;
        volatile boolean closed,paused;
        volatile String expected="";
        volatile long count;
        long before=SystemClock.elapsedRealtime(),beforeCount;
        Job(String id,String name,long size,LocalFiles.Source source){this.id=id;this.name=name;this.size=size;this.source=source;out=source!=null;}
        void create(){
            app.record(obj("id",id,"kind","file","name",name,"size",size,"out",out,"loaded",0,
                "at",System.currentTimeMillis(),"s",out?"queued":"running"),out?source.uri:null,true);
        }
        synchronized void pause(boolean pause){
            if(closed)return;
            paused=pause;before=SystemClock.elapsedRealtime();beforeCount=count;notifyAll();
            app.update(id,pause?"paused":"running",count,0,null,null,null);
        }
        synchronized void canSend()throws Exception{
            while(paused&&!closed&&connected)wait(1000);
            require(!closed&&connected&&!closing);
        }
        void progress(){
            long now=SystemClock.elapsedRealtime(),delta=now-before;
            if(delta>=225||count==size){
                app.update(id,paused?"paused":"running",count,1000L*(count-beforeCount)/Math.max(1,delta),null,null,null);
                beforeCount=count;before=now;
            }
        }
        void sendFile(){
            try{
                canSend();
                wire.send(obj("k","offer","id",id,"name",name,"size",size));
                require(go.await(28,TimeUnit.SECONDS));canSend();
                app.update(id,"running",0,0,null,null,null);
                before=SystemClock.elapsedRealtime();
                try(InputStream input=new BufferedInputStream(source.open(app.getContentResolver()),BLOCK)){
                    byte[] buffer=new byte[BLOCK];int n;
                    while((n=input.read(buffer))!=-1){
                        if(n==0)continue;
                        canSend();require(count+n<=size);
                        wire.block(id,buffer,n);hash.update(buffer,0,n);count+=n;progress();
                    }
                }
                require(count==size);canSend();
                expected=hex(hash.digest());
                wire.send(obj("k","end","id",id,"sha",expected));
                require(finished.await(55,TimeUnit.SECONDS));
            }catch(Exception e){
                if(!closed){fail("failed");send(obj("k","cancel","id",id));}
            }finally{source.clear();}
        }
        synchronized void acceptBlock(byte[] b,int length)throws Exception{
            if(closed)return;
            require(count+length<=size);
            sink.write(b,length);hash.update(b,0,length);count+=length;progress();
        }
        synchronized void complete(String remote){
            if(closed)return;
            try{
                String sum=hex(hash.digest());
                require(count==size&&matches(sum,remote));
                sink.publish();
                closeJob();
                app.update(id,"done",size,0,sum,sink.uri,sink.display);
                send(obj("k","done","id",id,"sha",sum));
            }catch(Exception e){fail("failed");send(obj("k","cancel","id",id));}
        }
        synchronized void acknowledge(String remote){
            if(closed)return;
            if(expected.isEmpty()||!matches(expected,remote)){fail("failed");return;}
            closeJob();app.update(id,"done",size,0,expected,null,null);
        }
        void closeJob(){
            closed=true;notifyAll();go.countDown();finished.countDown();jobs.remove(id,this);
            if(incoming==this)incoming=null;
        }
        synchronized void fail(String state){
            if(closed)return;
            closeJob();
            if(sink!=null)sink.close();
            if(source!=null)source.clear();
            app.update(id,state,count,0,null,null,null);
        }
    }
}
