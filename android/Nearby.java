package br.com.synko.previa;

import android.util.Base64;
import java.net.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
import org.json.JSONArray;
import static br.com.synko.previa.Wire.*;

final class Nearby {
    // One short, explicit UDP query per local Wi-Fi interface. A result is
    // only a suggestion. TLS and the comparison code still authenticate it.
    static JSONArray find(){
        JSONArray results=new JSONArray();
        Set<String> seen=new HashSet<>();
        String nonce=random(16);
        byte[] request=utf("SYNKO?1:"+nonce);
        try(DatagramSocket sock=new DatagramSocket()){
            sock.setBroadcast(true);
            for(InterfaceAddress a:addresses()){
                InetAddress dest=a.getBroadcast();
                if(dest==null||a.getNetworkPrefixLength()>30)continue;
                try{sock.send(new DatagramPacket(request,request.length,dest,DISCOVERY));}catch(Exception ignored){}
            }
            byte[] data=new byte[512];
            sock.setSoTimeout(220);
            long until=System.nanoTime()+1500000000L;
            while(System.nanoTime()<until&&seen.size()<32){
                DatagramPacket packet=new DatagramPacket(data,data.length);
                try{
                    sock.receive(packet);
                    if(packet.getPort()!=DISCOVERY||!local(packet.getAddress(),null))continue;
                    String[] parts=new String(data,0,packet.getLength(),StandardCharsets.US_ASCII).split(":",-1);
                    if(parts.length!=4||!"SYNKO!1".equals(parts[0])||!nonce.equals(parts[1])||
                        !parts[2].matches("[0-9a-f]{64}")||parts[3].length()>256)continue;
                    String name=LinkService.friendly(new String(Base64.decode(parts[3],Base64.NO_WRAP),StandardCharsets.UTF_8),"Dispositivo");
                    String ip=packet.getAddress().getHostAddress();
                    if(seen.add(ip))results.put(obj("name",name,"ip",ip));
                }catch(Exception ignored){}
            }
        }catch(Exception ignored){}
        return results;
    }
}
