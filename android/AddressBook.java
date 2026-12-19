package br.com.synko.previa;

import android.content.SharedPreferences;
import org.json.*;
import java.util.*;
import static br.com.synko.previa.Wire.*;

// Legacy installations keep their current peer, messages and URIs. Slots
// move in one editor commit and only opaque references reach the WebView.
final class AddressBook {
    final SharedPreferences prefs;
    volatile String slot;
    AddressBook(SharedPreferences p){
        prefs=p;slot=p.getString("slot","");
        if(!validId(slot)){slot=random(16);prefs.edit().putString("slot",slot).apply();}
    }
    JSONArray others(){
        try{return new JSONArray(prefs.getString("contacts","[]"));}
        catch(Exception e){return new JSONArray();}
    }
    boolean client(){return !prefs.getString("remotePin","").isEmpty();}
    String ip(){return prefs.getString("lastIP","");}
    void clearCurrent(){
        String fresh=random(16);
        prefs.edit().remove("token").remove("peer").remove("lastIP").remove("remotePin")
            .remove("log").putString("slot",fresh).apply();
        slot=fresh;
    }
    synchronized void select(String id)throws Exception{
        require(id.isEmpty()||validId(id));
        String name=prefs.getString("peer",""),token=prefs.getString("token","");
        if(slot.equals(id)||(id.isEmpty()&&token.isEmpty()))return;
        JSONArray list=others(),next=new JSONArray();
        if(!token.isEmpty())next.put(obj("name",name,"id",slot,"ip",ip()));
        boolean found=false;
        for(int n=0;n<list.length();n++){
            JSONObject c=list.getJSONObject(n);
            if(id.equals(c.getString("id")))found=true;
            else next.put(c);
        }
        require(next.length()<40&&(id.isEmpty()||found));
        SharedPreferences.Editor edit=prefs.edit();
        if(!token.isEmpty()){
            edit.putString("chat."+slot,obj("name",name,"token",token,"ip",ip(),
                "pin",prefs.getString("remotePin",""),"log",prefs.getString("log","[]")).toString());
        }
        String chosen=id;
        if(id.isEmpty()){
            chosen=random(16);
            edit.remove("token").remove("peer").remove("lastIP").remove("remotePin").remove("log");
        }else{
            JSONObject data=new JSONObject(prefs.getString("chat."+id,""));
            String pin=data.getString("pin");
            require(data.getString("token").matches("[a-f0-9]{64}")&&(pin.isEmpty()||pin.matches("[a-f0-9]{64}")));
            require(new JSONArray(data.getString("log")).length()<=150);
            edit.putString("token",data.getString("token")).putString("peer",data.getString("name"))
                .putString("lastIP",data.getString("ip")).putString("remotePin",pin)
                .putString("log",data.getString("log")).remove("chat."+id);
        }
        boolean written=edit.putString("contacts",next.toString()).putString("slot",chosen).commit();
        slot=prefs.getString("slot",slot);
        require(written);
    }
}
