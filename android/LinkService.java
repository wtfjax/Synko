package br.com.synko.previa;

import android.app.*;
import android.content.*;
import android.content.pm.ServiceInfo;
import android.net.Uri;
import android.net.wifi.WifiManager;
import android.os.*;
import android.util.Base64;
import org.json.*;
import java.io.*;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.concurrent.*;
import javax.net.ssl.*;
import static br.com.synko.previa.Wire.*;

public final class LinkService extends Service {
    interface Screen {
        void event(String json);
        default void onState(JSONObject data){event(data.toString());}
    }
    final class Connection extends Binder { LinkService get(){ return LinkService.this; } }
    private final Connection binder=new Connection();
    final Handler main=new Handler(Looper.getMainLooper());
    final ExecutorService background=Executors.newFixedThreadPool(4);
    final ExecutorService prepare=Executors.newSingleThreadExecutor();
    final ScheduledExecutorService pulse=Executors.newSingleThreadScheduledExecutor();
    final Map<String,JSONObject> messages=new LinkedHashMap<>();
    final Map<String,Uri> locations=new HashMap<>();
    final String name="22111317PG".equals(Build.MODEL)?"POCO X5 5G":friendly(Build.MODEL,"Android");
    final Object book=new Object();
    volatile boolean stopped,visible,accepting=true;
    volatile Session active;
    volatile Socket dialing;
    volatile boolean searching;
    volatile String linkError="",pendingSlot;
    volatile long retryAt;
    AddressBook peers;
    volatile Screen screen;
    volatile Identity identity;
    volatile SSLServerSocket listener;
    private boolean listening,discovering;
    private long listenAfter;
    volatile DatagramSocket udp;
    volatile String addresses="",groupIp="",groupName="",groupPass="",error="";
    volatile boolean buildingGroup;
    volatile long lastVisible=System.currentTimeMillis(),inviteAfter=0;
    WifiManager.MulticastLock wifiLock;
    PowerManager.WakeLock wake;
    SharedPreferences prefs;
    LocalAlerts alerts;
    DirectGroup direct;
    DirectPassword password;
    static final String CHANNEL="synko_conexoes";
    static String friendly(String name,String fallback){
        if(name==null||name.trim().isEmpty())return fallback;
        name=name.replaceAll("[^\\p{L}\\p{Nd} _.-]","").trim();
        return name.isEmpty()?fallback:name.substring(0,Math.min(44,name.length()));
    }
    static boolean busy(String s){return "queued".equals(s)||"running".equals(s)||"paused".equals(s)||"waiting".equals(s);}
    @Override public IBinder onBind(Intent intent){return binder;}
    @Override public void onCreate(){
        super.onCreate();
        prefs=getSharedPreferences("synko-live-v1",MODE_PRIVATE);
        peers=new AddressBook(prefs);
        NotificationManager nm=getSystemService(NotificationManager.class);
        nm.createNotificationChannel(new NotificationChannel(CHANNEL,"Conexão local",NotificationManager.IMPORTANCE_LOW));
        startForeground(802,notification(),ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE);
        alerts=new LocalAlerts(this);
        password=new DirectPassword(prefs);direct=new DirectGroup(this);
        wake=getSystemService(PowerManager.class).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,"Synko:Transfers");
        wake.setReferenceCounted(false);
        restore();
        background.execute(()->{
            try{
                LocalFiles.cleanPending(this);
                Identity localIdentity=new Identity();
                if(!localIdentity.pin.equals(prefs.getString("identity",""))){
                    prefs.edit().remove("token").remove("peer").remove("remotePin").remove("lastIP").putString("identity",localIdentity.pin).commit();
                }
                if(stopped)return;
                identity=localIdentity;
                startListener();
            }catch(Exception e){
                if(!stopped){error="Não foi possível iniciar a conexão local. Feche e abra o Synko.";state();}
            }
        });
        pulse.scheduleAtFixedRate(this::maintain,0,3,TimeUnit.SECONDS);
    }
    // Receiving on the fixed port and starting an outgoing connection are
    // independent. A temporary bind error must not hide an outgoing session.
    private synchronized void startListener(){
        if(stopped||identity==null||listening||SystemClock.elapsedRealtime()<listenAfter)return;
        listening=true;
        background.execute(this::listen);
    }
    private void listen(){
        try(SSLServerSocket l=(SSLServerSocket)identity.context.getServerSocketFactory().createServerSocket()){
            l.setReuseAddress(true);l.bind(new InetSocketAddress("0.0.0.0",PORT),6);
            listener=l;
            if(stopped)return;
            error="";
            startDiscovery();
            state();
            while(!stopped){
                SSLSocket s=(SSLSocket)l.accept();
                if(stopped||!accepting||active!=null||(!trusted()&&!visible)||System.currentTimeMillis()<inviteAfter||!local(s.getInetAddress(),s.getLocalAddress())){
                    s.close();continue;
                }
                Session next=new Session(this,s);
                synchronized(this){
                    if(stopped||active!=null||dialing!=null||peers.client()||!accepting||(!trusted()&&!visible)){s.close();continue;}
                    linkError="";active=next;
                }
                state();
                background.execute(next);
            }
        }catch(Exception e){
            if(!stopped)error="Este aparelho não está recebendo conexões. Feche outra cópia do Synko se estiver aberta. Tentaremos de novo em instantes.";
        }finally{
            synchronized(this){
                listener=null;
                listening=false;
                listenAfter=SystemClock.elapsedRealtime()+6000;
            }
            if(!stopped)state();
        }
    }
    private Notification notification(){
        PendingIntent open=PendingIntent.getActivity(this,0,new Intent(this,MainActivity.class).addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP),PendingIntent.FLAG_IMMUTABLE|PendingIntent.FLAG_UPDATE_CURRENT);
        PendingIntent end=PendingIntent.getService(this,3,new Intent(this,LinkService.class).setAction("synko.STOP"),PendingIntent.FLAG_IMMUTABLE|PendingIntent.FLAG_UPDATE_CURRENT);
        Session current=active;
        String info=!accepting?"Conexão pausada":current!=null&&current.connected?"Conectado a "+current.peer:current!=null&&current.waiting?"Confirme a conexão no Synko":"Aguardando outro aparelho na rede local";
        return new Notification.Builder(this,CHANNEL).setSmallIcon(R.drawable.status).setContentTitle("Synko")
            .setContentText(info).setOnlyAlertOnce(true).setVisibility(Notification.VISIBILITY_PRIVATE)
            .setContentIntent(open).setOngoing(true).addAction(R.drawable.status,"Desconectar",end).build();
    }
    @Override public int onStartCommand(Intent i,int flags,int id){
        if(i!=null&&"synko.STOP".equals(i.getAction())){
            disconnect();
            if(!visible)stopSelf();
        }
        return START_NOT_STICKY;
    }
    @Override public void onTaskRemoved(Intent i){stopSelf();}
    void setVisible(boolean seen){
        visible=seen;lastVisible=System.currentTimeMillis();
        if(seen)state();
    }
    private void maintain(){
        if(stopped)return;
        try{
            Session c=active;
            if(visible&&accepting&&c==null){
                if(listener==null)startListener();
                else if(udp==null)startDiscovery();
            }
            // Replay a lost WebView event without repeating notifications.
            if(visible&&c!=null&&c.waiting)refreshScreen();
            if(c!=null&&c.connected)c.heartbeat();
            if(c!=null&&!c.connected&&System.currentTimeMillis()-c.begun>105000)c.shutdown();
            if(!visible&&c==null&&System.currentTimeMillis()-lastVisible>120000&&!buildingGroup&&groupName.isEmpty())main.post(this::stopSelf);
            if(c!=null&&c.inTransfer()){
                if(!wake.isHeld())wake.acquire(15*60*1000L);
            }else if(wake.isHeld())wake.release();
            StringBuilder sb=new StringBuilder();
            for(InterfaceAddress a:addresses()){
                String addr=a.getAddress().getHostAddress();
                if(sb.length()!=0)sb.append(" · ");
                sb.append(addr);
            }
            if(!addresses.equals(sb.toString())){addresses=sb.toString();state();}
            if(c==null&&accepting&&visible&&peers.client()&&dialing==null&&!addresses.isEmpty()&&System.currentTimeMillis()>retryAt)
                connect(peers.ip(),true);
            if(!groupIp.isEmpty()&&!addresses.contains(groupIp))main.post(()->direct.checkGroup());
            synchronized(this){
                boolean need=visible&&accepting&&(c==null);
                if(need&&wifiLock==null){
                    WifiManager m=(WifiManager)getApplicationContext().getSystemService(WIFI_SERVICE);
                    wifiLock=m.createMulticastLock("SynkoDiscovery");wifiLock.setReferenceCounted(false);
                }
                if(need&&!wifiLock.isHeld())wifiLock.acquire();
                if(!need&&wifiLock!=null&&wifiLock.isHeld())wifiLock.release();
            }
        }catch(Exception ignored){}
    }
    private synchronized void startDiscovery(){
        if(stopped||listener==null||discovering)return;
        discovering=true;
        background.execute(this::discover);
    }
    void discover(){
        byte[] buf=new byte[160];long bucket=0;int amount=0;
        try(DatagramSocket ds=new DatagramSocket(null)){
            ds.setReuseAddress(false);ds.setBroadcast(true);ds.bind(new InetSocketAddress("0.0.0.0",DISCOVERY));udp=ds;
            while(!stopped){
                DatagramPacket p=new DatagramPacket(buf,buf.length);ds.receive(p);
                if(listener==null||!accepting||active!=null||dialing!=null||peers.client()||(!visible&&!trusted()))continue;
                String req=new String(p.getData(),0,p.getLength(),StandardCharsets.US_ASCII);
                if(!req.matches("SYNKO\\?1:[0-9a-f]{32}"))continue;
                long now=System.currentTimeMillis()/1000;
                if(now!=bucket){bucket=now;amount=0;}
                if(++amount>10||!local(p.getAddress(),null))continue;
                String label=Base64.encodeToString(utf(name),Base64.NO_WRAP);
                byte[] resp=utf("SYNKO!1:"+req.substring(8)+":"+identity.pin+":"+label);
                ds.send(new DatagramPacket(resp,resp.length,p.getAddress(),p.getPort()));
            }
        }catch(Exception ignored){/* A entrada de IP continua disponível. */}
        finally{synchronized(this){udp=null;discovering=false;}}
    }
    boolean trusted(){return prefs.contains("token")&&prefs.contains("peer");}
    String token(){return prefs.getString("token","");}
    synchronized void remember(Session owner,String peer,String token,String pin)throws Exception{
        require(owner==active&&!owner.closing&&accepting&&!stopped);
        require(prefs.edit().putString("peer",peer).putString("token",token)
            .putString("remotePin",pin).putString("lastIP",owner.host).commit());
    }
    synchronized void connect(String ip,boolean retry){
        if(stopped||!visible||active!=null||dialing!=null||pendingSlot!=null)return;
        if(identity==null){
            if(!retry)toast(error.isEmpty()?"O Synko ainda está iniciando. Tente novamente em instantes.":error);
            return;
        }
        if(retry&&(!accepting||!peers.client()||!peers.ip().equals(ip)))return;
        if(trusted()&&!peers.client()){toast("Esse vínculo aguarda a conexão do outro aparelho.");return;}
        retryAt=System.currentTimeMillis()+10000;
        Socket raw=new Socket();
        String expected=prefs.getString("remotePin","");
        accepting=true;linkError="";dialing=raw;state();
        background.execute(()->{
            String problem="Confira o IP. Os dois aparelhos precisam estar na mesma rede.";
            try{
                InetAddress remote=ipv4(ip),src=route(remote,null);require(src!=null);
                problem="Sem resposta. Confira o IP e deixe o Synko aberto no outro aparelho.";
                raw.bind(new InetSocketAddress(src,0));
                raw.connect(new InetSocketAddress(remote,PORT),6000);
                require(local(remote,raw.getLocalAddress()));
                SSLSocket socket=(SSLSocket)clientFactory(expected).createSocket(raw,"synko.local",PORT,true);
                Session next=new Session(this,socket,true);
                synchronized(this){
                    require(dialing==raw&&active==null&&visible&&accepting&&!stopped);
                    dialing=null;active=next;state();
                }
                next.run();
            }catch(Exception ex){
                try{raw.close();}catch(Exception ignored){}
                synchronized(this){
                    if(dialing!=raw)return;
                    dialing=null;linkError=problem;state();
                }
            }
        });
    }
    private void endDial(){
        Socket raw=dialing;dialing=null;
        if(raw!=null)try{raw.close();}catch(Exception ignored){}
    }
    synchronized void switchPeer(String slot,String wanted){
        if(!visible||!peers.slot.equals(slot)||pendingSlot!=null||(!wanted.isEmpty()&&!validId(wanted)))return;
        synchronized(book){
            for(JSONObject row:messages.values())if(busy(row.optString("s"))){
                toast("Termine ou cancele os envios antes de trocar de aparelho.");return;
            }
        }
        endDial();
        if(active!=null){pendingSlot=wanted;accepting=false;active.shutdown();return;}
        loadPeer(wanted);
    }
    private void loadPeer(String wanted){
        synchronized(book){
            save();
            try{peers.select(wanted);}catch(Exception err){toast("Confira o espaço livre e a lista de aparelhos.");}
            locations.clear();messages.clear();restore();
        }
        linkError="";pendingSlot=null;accepting=true;inviteAfter=retryAt=0;
        sync();
        if(peers.client())connect(peers.ip(),true);
    }
    void event(JSONObject e){Screen s=screen;if(s!=null&&!stopped)s.event(e.toString());}
    void toast(String text){event(obj("k","toast","text",text));}
    boolean canConfirm(Session c){
        return c!=null&&c==active&&visible&&accepting&&!stopped&&!c.closing&&!c.connected&&c.waiting&&c.code.matches("[0-9]{8}");
    }
    JSONObject snapshot(){
        Session c=active;
        boolean online=accepting&&!stopped&&c!=null&&c.connected&&!c.closing;
        boolean pair=canConfirm(c);
        boolean busy=c!=null||dialing!=null;
        String status=stopped||!accepting?"off":online?"online":pair?"pair":busy?"connecting":
            !error.isEmpty()?"error":listener==null?"starting":"idle";
        String problem=busy||!accepting||stopped?"":!linkError.isEmpty()?linkError:error;
        return obj("k","state","state",status,"known",trusted(),"self",name,"platform","Android",
            "peer",online||pair?c.peer:prefs.getString("peer",""),
            "client",c!=null?c.client:dialing!=null||peers.client(),"sid",online?c.sid:"",
            "contact",peers.slot,"contacts",peers.others(),
            "ip",c!=null?c.host:peers.ip(),"addr",addresses,"code",pair?c.code:"","approved",pair&&c.accepted,
            "receiveUnavailable","error".equals(status)&&identity!=null&&listener==null,
            "mode",online&&(c.localIp.equals(groupIp)||c.remoteDirect)?"Wi-Fi Direct":"Wi-Fi local","error",problem,
            "direct",groupName,"groupIp",groupIp,"building",buildingGroup,"customPass",password.custom());
    }
    void refreshScreen(){
        // Read the live state on the UI thread. Never enqueue an old
        // 'connecting' snapshot behind a newer 'pair' or 'online' snapshot.
        if(stopped||screen==null)return;
        if(Looper.myLooper()!=main.getLooper()){main.post(this::refreshScreen);return;}
        Screen current=screen;
        if(current!=null&&!stopped)current.onState(snapshot());
    }
    void state(){
        refreshScreen();
        if(!stopped)try{getSystemService(NotificationManager.class).notify(802,notification());}catch(Exception ignored){}
    }
    void sync(){
        synchronized(book){event(obj("k","sync","items",new JSONArray(messages.values())));}
        refreshScreen();
    }
    void groupStatus(){event(obj("k","group","ssid",groupName,"pass",groupPass,"addr",groupIp));}
    void quitSession(Session session){
        synchronized(this){
            if(active!=session)return;
            failPending();
            active=null;
            if(pendingSlot!=null){loadPeer(pendingSlot);return;}
            if(!session.everConnected)inviteAfter=System.currentTimeMillis()+1400;
            if(session.client){
                retryAt=System.currentTimeMillis()+8000;
                if(accepting&&!session.everConnected)linkError="Não conectou. Confira o vínculo e o código nos dois aparelhos.";
            }
        }
        lastVisible=System.currentTimeMillis();
        state();
    }
    synchronized void disconnect(){
        accepting=false;linkError="";pendingSlot=null;endDial();
        Session s=active;if(s!=null)s.shutdown();
        main.post(()->direct.stop());
        state();
    }
    synchronized void forget(){
        disconnect();
        synchronized(book){peers.clearCurrent();locations.clear();messages.clear();}
        sync();
    }
    void clearHistory(){
        synchronized(book){
            Iterator<Map.Entry<String,JSONObject>> it=messages.entrySet().iterator();
            while(it.hasNext()){
                Map.Entry<String,JSONObject> e=it.next();
                if(!busy(e.getValue().optString("s"))){locations.remove(e.getKey());it.remove();}
            }
            save();sync();
        }
    }
    void restore(){
        synchronized(book){
            try{
                JSONArray array=new JSONArray(prefs.getString("log","[]"));
                for(int i=0;i<array.length();i++){
                    JSONObject row=array.getJSONObject(i),m=row.getJSONObject("item");
                    String id=id(m);
                    if(busy(m.optString("s")))m.put("s","failed");
                    messages.put(id,m);
                    if(row.has("uri")){
                        Uri uri=Uri.parse(row.getString("uri"));
                        if(LocalFiles.localUri(uri))locations.put(id,uri);
                    }
                }
            }catch(Exception ignored){}
        }
    }
    void save(){
        synchronized(book){
            JSONArray list=new JSONArray();
            for(JSONObject m:messages.values()){
                Uri uri=locations.get(m.optString("id"));
                list.put(obj("item",m,"uri",uri!=null?uri.toString():null));
            }
            prefs.edit().putString("log",list.toString()).apply();
        }
    }
    boolean exists(String id){synchronized(book){return messages.containsKey(id);}}
    Uri location(String id){synchronized(book){return locations.get(id);}}
    void record(JSONObject m,Uri uri,boolean persist){
        synchronized(book){
            String id=m.optString("id");
            if(!validId(id))return;
            boolean fresh=!messages.containsKey(id);
            messages.put(id,m);
            if(uri!=null)locations.put(id,uri);
            while(messages.size()>150){
                String first=null;
                for(Map.Entry<String,JSONObject> e:messages.entrySet())if(!busy(e.getValue().optString("s"))){first=e.getKey();break;}
                if(first==null)break;
                locations.remove(first);messages.remove(first);
            }
            event(obj("k","item","item",m));
            if(persist)save();
            // Text arrives once. Files arrive through update(), which only
            // accepts a busy item, after the verified file has been published.
            if(persist&&alerts.enabled()&&(fresh||uri!=null)){
                final boolean preview=alerts.previews();
                final Arrival a=Arrival.received(peers.slot,prefs.getString("peer","Synko"),
                    m.optString("kind"),m.optString("name"),m.optString("saved"),
                    m.optString("s"),m.optBoolean("out",true),preview);
                if(a!=null)main.post(()->{
                    if(!preview||alerts.previews())alerts.show(a);
                });
            }
        }
    }
    void update(String id,String status,long loaded,long rate,String hash,Uri location,String actualName){
        synchronized(book){
            try{
                JSONObject m=messages.get(id);
                if(m==null||!busy(m.optString("s")))return;
                m.put("s",status);
                if(loaded>=0)m.put("loaded",loaded);
                m.put("rate",rate);
                if(hash!=null)m.put("sha",hash);
                if(actualName!=null)m.put("saved",actualName);
                record(m,location,!busy(status));
            }catch(Exception ignored){}
        }
    }
    void failPending(){
        synchronized(book){
            for(String id:new ArrayList<>(messages.keySet()))update(id,"failed",-1,0,null,null,null);
        }
    }
    void offerUris(List<Uri> uris,boolean isFolder){
        Session session=active;if(session==null||!session.connected)return;
        prepare.execute(()->{
            for(Uri uri:uris){
                if(stopped||active!=session||!session.connected)break;
                try{
                    if(isFolder)toast("Preparando a pasta em ZIP…");
                    LocalFiles.Source source=isFolder?LocalFiles.folder(this,uri):LocalFiles.document(this,uri);
                    session.enqueue(source);
                }catch(Exception e){toast("Não consegui preparar o item. Confira o acesso, o espaço e o limite de 32 GB.");}
            }
        });
    }
    private static final int MEDIA_LIMIT=2*1024*1024;
    private boolean mediaHeader(byte[] bytes,boolean voice,boolean m4a){
        if(bytes.length<32||bytes.length>MEDIA_LIMIT)return false;
        if(voice&&m4a)return bytes[4]=='f'&&bytes[5]=='t'&&bytes[6]=='y'&&bytes[7]=='p';
        if(voice)return bytes[0]==0x1a&&(bytes[1]&255)==0x45&&(bytes[2]&255)==0xdf&&(bytes[3]&255)==0xa3;
        return (bytes[0]&255)==0xff&&(bytes[1]&255)==0xd8&&(bytes[2]&255)==0xff;
    }
    // Apenas a mídia confirmada sai da memória. O par ainda precisa ser o mesmo.
    private void capture(Session peer,JSONObject cmd){
        if(peer==null||!peer.connected||!visible){event(obj("k","captured","ok",false));return;}
        prepare.execute(()->{
            boolean submitted=false;
            try{
                String type=cmd.getString("type");
                boolean voice="voice".equals(type);
                require(voice||"photo".equals(type));
                int duration=cmd.getInt("seconds");
                require(!voice||duration>=1&&duration<=120);
                byte[] data=Base64.decode(cmd.getString("data"),Base64.NO_WRAP);
                boolean m4a=voice&&"m4a".equals(cmd.optString("format"));
                require(mediaHeader(data,voice,m4a));
                String name=voice?"Synko-Voz-"+duration+"s-"+random(4)+(m4a?".m4a":".webm"):"Synko-Foto-"+random(4)+".jpg";
                require(!stopped&&peer==active&&peer.connected);
                try(LocalFiles.Sink file=new LocalFiles.Sink(this,name,data.length)){
                    file.write(data,data.length);require(peer==active&&peer.connected);file.publish();
                    LocalFiles.Source source=new LocalFiles.Source();
                    source.uri=file.uri;source.name=name;source.size=data.length;
                    require(peer==active&&peer.connected);submitted=peer.enqueue(source);
                }
            }catch(Exception ignored){}
            event(obj("k","captured","ok",submitted));
        });
    }
    private void voice(String id){
        prepare.execute(()->{
            String data="";boolean m4a=false;
            try{
                Uri uri;int size;
                synchronized(book){
                    JSONObject m=messages.get(id);uri=locations.get(id);
                    require(m!=null&&LocalFiles.localUri(uri)&&"file".equals(m.optString("kind"))&&"done".equals(m.optString("s")));
                    require(m.getString("name").matches("Synko-Voz-[1-9][0-9]{0,2}s-[a-f0-9]{8}\\.(webm|m4a)"));
                    m4a=m.getString("name").endsWith(".m4a");
                    long length=m.getLong("size");require(length>=32&&length<=MEDIA_LIMIT);size=(int)length;
                }
                try(DataInputStream input=new DataInputStream(getContentResolver().openInputStream(uri))){
                    byte[] bytes=new byte[size];input.readFully(bytes);require(input.read()==-1&&mediaHeader(bytes,true,m4a));
                    data=Base64.encodeToString(bytes,Base64.NO_WRAP);
                }
            }catch(Exception ignored){}
            event(obj("k","voice","id",id,"data",data,"format",m4a?"m4a":"webm"));
        });
    }
    void image(String id,boolean large){
        Uri uri=location(id);
        if(uri==null)return;
        prepare.execute(()->{
            try{
                String data=LocalFiles.thumbnail(getContentResolver(),uri,large?1440:420);
                event(obj("k","image","id",id,"data",data,"large",large));
            }catch(Exception ignored){}
        });
    }
    void command(JSONObject cmd){
        String k=cmd.optString("k");
        Session s=active;
        if(k.matches("text|sample|capture|pause|resume|cancel")&&(s==null||!s.connected||!s.sid.equals(cmd.optString("sid")))){
            if(k.equals("capture"))event(obj("k","captured","ok",false));
            toast("A conexão mudou. Confira o aparelho antes de enviar.");return;
        }
        switch(k){
            case "sync":sync();break;
            case "wake":accepting=true;linkError="";inviteAfter=retryAt=0;state();if(peers.client())connect(peers.ip(),true);break;
            case "switch":switchPeer(cmd.optString("key"),cmd.optString("id"));break;
            case "connect":connect(cmd.optString("ip"),false);break;
            case "scan":
                if(!visible||searching)return;
                searching=true;
                final String slot=peers.slot;
                background.execute(()->{
                    JSONArray found=Nearby.find();
                    searching=false;
                    if(slot.equals(peers.slot))event(obj("k","nearby","items",found));
                });
                break;
            case "disconnect":disconnect();break;
            case "forget":forget();break;
            case "erase":clearHistory();break;
            case "approve":case "reject":
                if(canConfirm(s)&&s.code.equals(cmd.optString("code"))){
                    s.decide("approve".equals(k));
                    refreshScreen();
                }
                break;
            case "details":groupStatus();break;
            case "password":
                if(!visible||!cmd.has("value"))return;
                background.execute(()->{
                    boolean ok=false;
                    try{ok=password.store(cmd.getString("value"));}catch(Exception ignored){}
                    event(obj("k","password","ok",ok,"customPass",password.custom()));
                    if(ok)refreshScreen();
                });
                break;
            case "direct-off":direct.stop();break;
            case "capture":capture(s,cmd);break;
            case "voice":voice(cmd.optString("id"));break;
            case "image":image(cmd.optString("id"),cmd.optBoolean("large"));break;
            default:
                if(s==null||!s.connected){toast("Conecte o outro aparelho primeiro.");return;}
                if("text".equals(k))s.text(cmd.optString("text"));
                if("sample".equals(k))s.enqueue(LocalFiles.sample());
                if("pause".equals(k)||"resume".equals(k)||"cancel".equals(k))s.control(cmd.optString("id"),k,true);
        }
    }
    @Override public void onDestroy(){
        stopped=true;screen=null;accepting=false;
        synchronized(this){endDial();}
        if(active!=null)active.shutdown();
        if(direct!=null)direct.close();
        SSLServerSocket incoming=listener;
        if(incoming!=null)try{incoming.close();}catch(Exception ignored){}
        DatagramSocket discovery=udp;
        if(discovery!=null)discovery.close();
        synchronized(this){if(wifiLock!=null&&wifiLock.isHeld())wifiLock.release();}
        if(wake!=null&&wake.isHeld())wake.release();
        pulse.shutdownNow();background.shutdownNow();prepare.shutdownNow();
        failPending();
        super.onDestroy();
    }
}
