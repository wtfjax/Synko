package br.com.synko.previa;

import android.content.SharedPreferences;
import java.lang.reflect.*;
import java.util.*;
import static br.com.synko.previa.Wire.*;

// Isolate Android's storage adapter from Android framework calls in the JVM.
// The AddressBook implementation and JSON history format are the real ones.
public final class ContactsProbe {
    final Map<String,String> data = new HashMap<>();
    final Map<String,String> pending = new HashMap<>();
    private <T> T proxy(Class<T> cls,InvocationHandler handler){
        return cls.cast(Proxy.newProxyInstance(getClass().getClassLoader(),new Class<?>[]{cls},handler));
    }
    private final SharedPreferences.Editor editor=proxy(SharedPreferences.Editor.class,(o,m,args)->{
        switch(m.getName()){
            case "putString":pending.put((String)args[0],(String)args[1]);return o;
            case "remove":pending.put((String)args[0],null);return o;
            case "commit":case "apply":
                for(Map.Entry<String,String> row:pending.entrySet()){
                    if(row.getValue()==null)data.remove(row.getKey());
                    else data.put(row.getKey(),row.getValue());
                }
                pending.clear();return "commit".equals(m.getName())?Boolean.TRUE:null;
            default:throw new AssertionError(m);
        }
    });
    private final SharedPreferences prefs=proxy(SharedPreferences.class,(o,m,args)->{
        switch(m.getName()){
            case "edit":return editor;
            case "getString":return data.getOrDefault((String)args[0],(String)args[1]);
            default:throw new AssertionError(m);
        }
    });
    void test()throws Exception{
        String token1=random(32), token2=random(32), pin=random(32);
        prefs.edit().putString("peer","Meu PC").putString("token",token1)
            .putString("lastIP","192.168.0.2").putString("log","[1]").apply();
        AddressBook book=new AddressBook(prefs);
        String pc=book.slot;
        require(!book.client()&&book.others().length()==0);
        book.select("");
        String android=book.slot;
        require(!android.equals(pc)&&data.get("log")==null&&data.get("token")==null);
        prefs.edit().putString("peer","Outro Android").putString("token",token2)
            .putString("remotePin",pin).putString("lastIP","192.168.0.3").putString("log","[2]").apply();
        book=new AddressBook(prefs);
        require(book.client()&&book.slot.equals(android)&&book.others().length()==1);
        require(!book.others().toString().contains(token1));
        book.select(pc);
        require(!book.client()&&data.get("peer").equals("Meu PC")&&data.get("log").equals("[1]"));
        require(data.get("token").equals(token1)&&book.ip().equals("192.168.0.2"));
        boolean rejected=false;
        try{book.select(random(16));}catch(Exception expected){rejected=true;}
        require(rejected&&book.slot.equals(pc)&&!book.others().toString().contains(pin));
        book=new AddressBook(prefs);
        book.select(android);
        require(book.client()&&data.get("remotePin").equals(pin)&&data.get("log").equals("[2]"));
        require(data.get("token").equals(token2)&&book.ip().equals("192.168.0.3"));
        book.clearCurrent();
        require(!book.client()&&book.others().length()==1&&data.get("log")==null);
        book.select(pc);
        require(!book.client()&&data.get("log").equals("[1]")&&book.others().length()==0);
        System.out.println("Android: original history, saved contacts, switching, restart and removal OK");
    }
    public static void main(String[] args)throws Exception {new ContactsProbe().test();}
}
