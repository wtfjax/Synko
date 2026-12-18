package br.com.synko.previa;

import android.content.Context;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import org.json.JSONObject;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import javax.net.ssl.*;
import javax.security.auth.x500.X500Principal;
import java.io.*;
import java.math.BigInteger;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.security.*;
import java.security.cert.X509Certificate;
import java.util.*;

final class Wire {
    static final int PORT=47682, DISCOVERY=47683, BLOCK=65536, LIMIT=131072;
    static final long MAX=32L*1024*1024*1024;
    static final String PREFIX="Synko-1|";
    static final SecureRandom RNG=new SecureRandom();
    static final char[] HEX="0123456789abcdef".toCharArray();
    static byte[] utf(String s){return s.getBytes(StandardCharsets.UTF_8);}
    static String hex(byte[] b) {
        char[] out=new char[b.length*2];
        for(int i=0;i<b.length;i++){out[2*i]=HEX[(b[i]&255)>>4];out[2*i+1]=HEX[b[i]&15];}
        return new String(out);
    }
    static String random(int bytes){byte[] b=new byte[bytes];RNG.nextBytes(b);return hex(b);}
    static MessageDigest digest(){try{return MessageDigest.getInstance("SHA-256");}catch(Exception x){throw new IllegalStateException(x);}}
    static String sha(String s){return hex(digest().digest(utf(s)));}
    static String proof(String token,String transcript)throws Exception {
        Mac mac=Mac.getInstance("HmacSHA256");
        mac.init(new SecretKeySpec(utf(token),"HmacSHA256"));
        return hex(mac.doFinal(utf(transcript)));
    }
    static String digits(String message){
        return String.format(Locale.ROOT,"%08d",Long.parseLong(sha(message).substring(0,8),16)%100000000L);
    }
    static boolean matches(String a,String b){return MessageDigest.isEqual(utf(a),utf(b));}
    static JSONObject obj(Object... keys){
        JSONObject o=new JSONObject();
        try{for(int n=0;n<keys.length;n+=2)o.put((String)keys[n],keys[n+1]);}
        catch(Exception e){throw new IllegalArgumentException(e);}
        return o;
    }
    static void require(boolean valid)throws IOException{if(!valid)throw new IOException("Dados da conexão inválidos.");}
    static String get(JSONObject o, String field, int cap)throws IOException{
        Object v=o.opt(field);require(v instanceof String&&((String)v).length()<=cap);return (String)v;
    }
    static String id(JSONObject msg)throws IOException{
        String s=get(msg,"id",32);require(validId(s));return s;
    }
    static boolean validId(String s){return s!=null&&s.matches("[0-9a-f]{32}");}
    static String clean(String name) {
        String n=name.replaceAll("[\\p{Cntrl}\\\\/:*?\"<>|\\u200b-\\u200f\\u202a-\\u202e\\u2066-\\u2069\\ufeff]","_").trim().replaceAll("[. ]+$","");
        if(n.startsWith("."))n="_"+n;
        if(n.isEmpty())n="Arquivo";
        if(n.matches("(?i)^(CON|PRN|AUX|NUL|COM[0-9]|LPT[0-9])(\\..*)?$")) n="_"+n;
        while(utf(n).length>195 || n.length()>155){
            int j=n.lastIndexOf('.');
            if(j<1||n.length()-j>20)j=n.length();
            n=n.substring(0,n.offsetByCodePoints(j,-1))+n.substring(j);
        }
        return n;
    }
    static final class Identity {
        final SSLContext context;
        final String pin;
        Identity()throws Exception{
            String key="Synko-TLS-2";
            KeyStore ks=KeyStore.getInstance("AndroidKeyStore");
            ks.load(null);
            if(!ks.containsAlias(key)){
                KeyPairGenerator g=KeyPairGenerator.getInstance("RSA","AndroidKeyStore");
                // O provedor TLS do Android calcula o resumo e, conforme o aparelho,
                // também prepara o bloco de assinatura antes de chamar o Keystore.
                g.initialize(new KeyGenParameterSpec.Builder(key,KeyProperties.PURPOSE_SIGN|KeyProperties.PURPOSE_VERIFY|KeyProperties.PURPOSE_DECRYPT)
                    .setKeySize(2048)
                    .setCertificateSubject(new X500Principal("CN=synko.local"))
                    .setCertificateSerialNumber(new BigInteger(120,RNG).setBit(119))
                    .setCertificateNotBefore(new Date(System.currentTimeMillis()-86400000L))
                    .setCertificateNotAfter(new Date(System.currentTimeMillis()+315360000000L))
                    .setDigests(KeyProperties.DIGEST_NONE,KeyProperties.DIGEST_SHA256,KeyProperties.DIGEST_SHA384,KeyProperties.DIGEST_SHA512)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE,KeyProperties.ENCRYPTION_PADDING_RSA_PKCS1)
                    .setSignaturePaddings(KeyProperties.SIGNATURE_PADDING_RSA_PKCS1,KeyProperties.SIGNATURE_PADDING_RSA_PSS)
                    .build());
                g.generateKeyPair();
                ks.load(null);
            }
            X509Certificate cert=(X509Certificate)ks.getCertificate(key);
            pin=hex(digest().digest(cert.getEncoded()));
            final PrivateKey privateKey=(PrivateKey)ks.getKey(key,null);
            context=SSLContext.getInstance("TLS");
            context.init(new KeyManager[]{new X509ExtendedKeyManager(){
                public String[] getClientAliases(String type,Principal[] issuers){return null;}
                public String chooseClientAlias(String[] type,Principal[] issuers,Socket socket){return null;}
                public String[] getServerAliases(String type,Principal[] issuers){return "RSA".equals(type)?new String[]{key}:null;}
                public String chooseServerAlias(String type,Principal[] issuers,Socket socket){return "RSA".equals(type)?key:null;}
                public String chooseEngineServerAlias(String type,Principal[] issuers,SSLEngine engine){return "RSA".equals(type)?key:null;}
                public X509Certificate[] getCertificateChain(String alias){return key.equals(alias)?new X509Certificate[]{cert}:null;}
                public PrivateKey getPrivateKey(String alias){return key.equals(alias)?privateKey:null;}
            }},null,RNG);
        }
    }
    final SSLSocket socket;
    final DataInputStream in;
    final DataOutputStream out;
    Wire(SSLSocket s)throws Exception{
        socket=s;
        s.setSoTimeout(12000);
        s.setTcpNoDelay(true);
        s.setKeepAlive(true);
        s.setUseClientMode(false);
        s.setEnabledProtocols(new String[]{"TLSv1.2"});
        s.setEnabledCipherSuites(new String[]{"TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256","TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384"});
        s.startHandshake();
        in=new DataInputStream(new BufferedInputStream(s.getInputStream(),BLOCK));
        out=new DataOutputStream(new BufferedOutputStream(s.getOutputStream(),BLOCK+64));
    }
    synchronized void send(JSONObject obj)throws IOException{
        byte[] b=utf(obj.toString());require(b.length>0&&b.length<=LIMIT);
        out.writeInt(b.length);out.write(b);out.flush();
    }
    synchronized void block(String id,byte[] b,int len)throws IOException{
        out.writeInt(-len);out.write(utf(id));out.write(b,0,len);out.flush();
    }
    JSONObject json(int count)throws Exception{
        require(count>=2&&count<=LIMIT);
        byte[] b=new byte[count];in.readFully(b);return new JSONObject(new String(b,StandardCharsets.UTF_8));
    }
    JSONObject expect(String kind)throws Exception{
        JSONObject o=json(in.readInt());require(kind.equals(o.optString("k")));return o;
    }
    static List<InterfaceAddress> addresses(){
        List<InterfaceAddress> out=new ArrayList<>();
        try{
            for(NetworkInterface network:Collections.list(NetworkInterface.getNetworkInterfaces())){
                if(!network.isUp()||!network.getName().matches("(?i)(wlan|swlan|wifi|p2p|ap\\d|eth|softap|aware).*"))continue;
                for(InterfaceAddress a:network.getInterfaceAddresses()){
                    InetAddress ip=a.getAddress();
                    if(ip instanceof Inet4Address && (ip.isSiteLocalAddress()||ip.isLinkLocalAddress()) && a.getNetworkPrefixLength()>0)out.add(a);
                }
            }
        }catch(Exception ignored){}
        return out;
    }
    static boolean local(InetAddress peer,InetAddress our){
        if(!(peer instanceof Inet4Address)||!(peer.isSiteLocalAddress()||peer.isLinkLocalAddress()))return false;
        for(InterfaceAddress a:addresses()){
            if(our!=null&&!our.equals(a.getAddress()))continue;
            byte[] x=a.getAddress().getAddress(),y=peer.getAddress();
            int bits=a.getNetworkPrefixLength();
            if(bits>32)continue;
            boolean match=true;
            for(int i=0;i<bits;i++)if(((x[i>>3]^y[i>>3])&(128>>(i&7)))!=0){match=false;break;}
            if(match)return true;
        }
        return false;
    }
}
