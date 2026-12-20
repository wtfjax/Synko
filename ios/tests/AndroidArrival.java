package br.com.synko.previa;

// JVM-only test of the same immutable notice that the Android service posts.
public final class AndroidArrival {
    private static void check(boolean b){if(!b)throw new AssertionError();}
    public static void main(String[] args){
        for(String state:new String[]{"waiting","running","queued","paused","failed","cancelled"}){
            check(Arrival.received("1","PC","file","a","a",state,false,true)==null);
        }
        check(Arrival.received("1","PC","file","a","","done",false,true)==null);
        check(Arrival.received("1","PC","file","a","/docs/a","done",false,true)==null);
        check(Arrival.received("1","PC","text","minha","","done",true,true)==null);
        Arrival a=Arrival.received("1","PC","text","privado","","done",false,false);
        check("Nova mensagem".equals(a.body)&&"PC".equals(a.title)&&!a.test);
        check("Olá 👋 sem internet".equals(Arrival.received("1","PC","text","Olá 👋\n \u202esem internet","","done",false,true).body));
        check("Arquivo recebido".equals(Arrival.received("1","PC","file","a","b","done",false,false).body));
        check("Arquivo recebido · b".equals(Arrival.received("1","PC","file","a","b","done",false,true).body));
        check("🎧…".equals(Arrival.compact("🎧🎧",3)));
        check(Arrival.test().test);
        System.out.println("OK Android • chegada, nome salvo, privacidade, Unicode, falha, progresso e envio próprio");
    }
}
