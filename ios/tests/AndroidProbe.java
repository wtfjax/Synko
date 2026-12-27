package br.com.synko.previa;

import android.net.Uri;
import org.json.JSONObject;
import java.io.*;
import java.net.*;
import java.nio.file.*;
import java.security.*;
import java.security.cert.CertificateFactory;
import java.security.cert.X509Certificate;
import java.security.spec.PKCS8EncodedKeySpec;
import java.util.*;
import java.util.concurrent.*;
import java.util.function.BooleanSupplier;
import javax.net.ssl.*;

// Run the shipping Session.java + Wire.java on the JVM. Only the Android
// service, storage, key store, clock and logging are replaced for this test.
public final class AndroidProbe {
    static void until(BooleanSupplier condition,String step)throws Exception{
        long end=System.nanoTime()+TimeUnit.SECONDS.toNanos(15);
        while(!condition.getAsBoolean()){
            if(System.nanoTime()>end)throw new IOException(step);
            Thread.sleep(10);
        }
    }
    public static void main(String[] args){
        try{
            if(args.length==2)asClient(Integer.parseInt(args[1]));else check(Paths.get(args[0]));
            System.exit(0);
        }
        catch(Exception e){e.printStackTrace();System.exit(1);}
    }
    static void asClient(int port)throws Exception{
        LinkService app=new LinkService();
        BufferedReader pipe=new BufferedReader(new InputStreamReader(System.in));
        for(int n=0;n<2;n++){
            app.done.clear();
            SSLSocket sock=(SSLSocket)Wire.clientFactory(app.prefs.pin)
                .createSocket(InetAddress.getByName("127.0.0.1"),port);
            Session s=app.active=new Session(app,sock,true);
            Thread worker=new Thread(s);worker.start();
            if(n==0){
                until(()->s.waiting,"código no cliente Android");
                System.out.println(s.code);
                Wire.require("approve".equals(pipe.readLine()));
                s.decide(true);
            }
            until(()->s.connected&&app.trusted(),"conexão no cliente Android");
            s.text("Do outro lado ✓");
            if(n==0){
                LocalFiles.Source src=new LocalFiles.Source();
                Wire.require(s.enqueue(src));
                until(()->app.done.containsAll(Arrays.asList("peer.bin","iPhone.bin")),"arquivos no cliente Android");
                Wire.require(Arrays.equals(LocalFiles.Sink.received,src.data));
            }
            until(()->app.done.containsAll(Arrays.asList("Olá do iPhone 👋","Do outro lado ✓")),"mensagens no cliente Android");
            app.checkNotices(n == 0 ? 2 : 3);
            System.out.println("ok");Wire.require("close".equals(pipe.readLine()));s.shutdown();worker.join(5000);
        }
    }
    static void check(Path root)throws Exception{
        PrivateKey privateKey=KeyFactory.getInstance("RSA").generatePrivate(
            new PKCS8EncodedKeySpec(Files.readAllBytes(root.resolve("temporary.pk8"))));
        X509Certificate certificate;
        try(InputStream in=Files.newInputStream(root.resolve("test.der"))){
            certificate=(X509Certificate)CertificateFactory.getInstance("X.509").generateCertificate(in);
        }
        KeyStore store=KeyStore.getInstance("PKCS12");store.load(null,null);
        char[] password=Wire.random(8).toCharArray();
        store.setKeyEntry("temporary",privateKey,password,new X509Certificate[]{certificate});
        KeyManagerFactory factory=KeyManagerFactory.getInstance(KeyManagerFactory.getDefaultAlgorithm());
        factory.init(store,password);
        SSLContext tls=SSLContext.getInstance("TLSv1.2");
        tls.init(factory.getKeyManagers(),null,new SecureRandom());
        LinkService app=new LinkService();
        app.identity.pin=Wire.hex(Wire.digest().digest(certificate.getEncoded()));
        testAndroidPair(tls,app.identity.pin);
        try(SSLServerSocket listen=(SSLServerSocket)tls.getServerSocketFactory()
                .createServerSocket(0,1,InetAddress.getByName("127.0.0.1"))){
            listen.setSoTimeout(20000);
            System.out.println(listen.getLocalPort());
            Session s=app.active=new Session(app,(SSLSocket)listen.accept());
            Thread worker=new Thread(s);worker.start();
            BufferedReader pipe=new BufferedReader(new InputStreamReader(System.in));
            until(()->s.waiting,"código no Android");
            System.out.println(s.code);
            Wire.require("approve".equals(pipe.readLine()));
            s.decide(true);
            until(()->s.connected&&app.trusted(),"conexão no Android");
            s.text("Do outro lado ✓");
            LocalFiles.Source src=new LocalFiles.Source();
            Wire.require(s.enqueue(src));
            until(()->app.done.containsAll(Arrays.asList("peer.bin","iPhone.bin",
                "Olá do iPhone 👋","Do outro lado ✓")),"itens no Android");
            Wire.require(Arrays.equals(LocalFiles.Sink.received,src.data));
            app.checkNotices(2);
            System.out.println("ok");
            Wire.require("close".equals(pipe.readLine()));
            s.shutdown();worker.join(5000);
        }
    }
    static void testAndroidPair(SSLContext tls,String pin)throws Exception{
        LinkService a=new LinkService(), b=new LinkService();
        b.identity.pin=pin;
        Wire.require(Wire.sameNet(Wire.ipv4("192.168.4.1"),Wire.ipv4("192.168.4.12"),24));
        for(String ip:new String[]{"192.168.4.255","192.168.4.0","192.168.4.12","127.0.0.1","8.8.8.8","192.168.3.2"})
            Wire.require(!Wire.sameNet(Wire.ipv4(ip),Wire.ipv4("192.168.4.12"),24));
        InetAddress loop=InetAddress.getByName("127.0.0.1");
        try(SSLServerSocket ln=(SSLServerSocket)tls.getServerSocketFactory().createServerSocket(0,1,loop)){
            ln.setSoTimeout(8000);
            for(boolean refusedByServer:new boolean[]{true,false}){
                LinkService caller=new LinkService(),receiver=new LinkService();
                receiver.identity.pin=pin;
                SSLSocket sock=(SSLSocket)Wire.clientFactory("").createSocket(loop,ln.getLocalPort());
                Session server=receiver.active=new Session(receiver,(SSLSocket)ln.accept());
                Session client=caller.active=new Session(caller,sock,true);
                Thread ta=new Thread(client),tb=new Thread(server);tb.start();ta.start();
                try{
                    until(()->server.waiting&&client.waiting,"Aguardando as duas confirmações");
                    Wire.require(server.code.equals(client.code));
                    if(refusedByServer)server.decide(false);
                    else{
                        client.decide(true);
                        Thread.sleep(650); // server is waiting for its local confirmation
                        Wire.require(client.waiting&&!server.connected&&!client.connected);
                        client.decide(false);
                    }
                    ta.join(4000);tb.join(4000);
                    Wire.require(!ta.isAlive()&&!tb.isAlive()&&!caller.trusted()&&!receiver.trusted());
                }finally{server.shutdown();client.shutdown();}
            }
            for(int round=0;round<2;round++){
                SSLSocket sock=(SSLSocket)Wire.clientFactory(a.prefs.pin).createSocket(loop,ln.getLocalPort());
                Session server=b.active=new Session(b,(SSLSocket)ln.accept());
                Session client=a.active=new Session(a,sock,true);
                Thread ta=new Thread(client),tb=new Thread(server);tb.start();ta.start();
                if(round==0){
                    until(()->server.waiting&&client.waiting,"Android ↔ Android");
                    Wire.require(server.code.equals(client.code)&&server.code.length()==8);
                    Thread.sleep(800);
                    client.decide(true);
                    Thread.sleep(600);
                    Wire.require(client.waiting&&!client.connected&&!server.connected);
                    server.decide(true);
                }
                until(()->server.connected&&client.connected,"Androids conectados");
                String text="Cliente "+round,reply="Resposta "+round;
                client.text(text);server.text(reply);
                LocalFiles.Source data=new LocalFiles.Source();
                a.done.remove("peer.bin"); b.done.remove("peer.bin");
                Wire.require(client.enqueue(data)&&server.enqueue(new LocalFiles.Source()));
                until(()->a.done.containsAll(Arrays.asList(text,reply,"peer.bin"))&&b.done.containsAll(Arrays.asList(text,reply,"peer.bin"))&&!client.inTransfer()&&!server.inTransfer(),"texto e arquivos Android");
                Wire.require(Arrays.equals(LocalFiles.Sink.received,data.data));
                a.checkNotices(2*(round+1));b.checkNotices(2*(round+1));
                server.shutdown();client.shutdown();ta.join(3000);tb.join(3000);
            }
        }
        System.err.println("Android ↔ Android: primeiro vínculo, texto, arquivos, reconexão OK");
    }
}

final class LinkService {
    final String name="Android de teste",groupIp="127.0.0.1";
    final Identity identity=new Identity();
    static final class Identity { String pin; }
    static final class Prefs {String pin="";String getString(String key,String fallback){return key.equals("remotePin")?pin:fallback;}}
    final Prefs prefs=new Prefs();
    volatile Session active;
    volatile boolean visible=true,accepting=true;
    volatile String secret="";
    final Map<String,String> names=new ConcurrentHashMap<>();
    final Map<String,JSONObject> items=new ConcurrentHashMap<>();
    final List<String> notices=new CopyOnWriteArrayList<>();
    void checkNotices(int count)throws Exception{
        Wire.require(notices.size()==count);
        Wire.require(Collections.frequency(notices,"Nova mensagem")==(count+1)/2);
        Wire.require(Collections.frequency(notices,"Arquivo recebido")==count/2);
    }
    void notice(JSONObject entry,String status,String saved){
        Arrival a=Arrival.received("test","Dispositivo",entry.optString("kind"),entry.optString("name"),
            saved==null?"":saved,status,entry.optBoolean("out",true),false);
        if(a!=null)notices.add(a.body);
    }
    final Set<String> done=ConcurrentHashMap.newKeySet();
    static String friendly(String name,String fallback){return name.isEmpty()?fallback:name;}
    String token(){return secret;}
    boolean trusted(){return !secret.isEmpty();}
    void remember(Session owner,String name,String token,String pin){secret=token;prefs.pin=pin;}
    boolean exists(String id){return names.containsKey(id);}
    void record(JSONObject entry,Uri uri,boolean save){
        String name=entry.optString("name");
        items.put(entry.optString("id"),entry);
        notice(entry,entry.optString("s"),"");
        names.put(entry.optString("id"),name);
        if("done".equals(entry.optString("s")))done.add(name);
    }
    void update(String id,String status,long loaded,long rate,String hash,Uri location,String display){
        notice(items.get(id),status,display);
        if("done".equals(status))done.add(names.get(id));
    }
    Object getContentResolver(){return null;}
    void state(){}
    void toast(String text){}
    void quitSession(Session s){}
}
final class LocalFiles {
    static final class Source {
        final String name="peer.bin";final int size=262431;
        final byte[] data=new byte[size];Uri uri=null;
        Source(){for(int i=0;i<size;i++)data[i]=(byte)(i%251);}
        InputStream open(Object resolver){return new ByteArrayInputStream(data);}
        void clear(){}
    }
    static final class Sink {
        static volatile byte[] received;
        final Uri uri=null;final String display;
        final ByteArrayOutputStream out=new ByteArrayOutputStream();
        Sink(LinkService app,String name,long size)throws IOException{Wire.require(size==262431);display=name;}
        void write(byte[] block,int n){out.write(block,0,n);}
        void publish(){received=out.toByteArray();}
        void close(){}
    }
}
