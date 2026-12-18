package br.com.synko.previa;

import android.net.wifi.p2p.*;
import android.content.Context;
import android.os.Looper;
import java.net.*;

/** Só remove o grupo criado nesta sessão do Synko. */
final class DirectGroup {
    private final LinkService app;
    private WifiP2pManager manager;
    private WifiP2pManager.Channel channel;
    private boolean own;
    private String requested="";
    private int generation;
    DirectGroup(LinkService service){app=service;}
    private void reset(){
        own=false;requested="";
        app.groupName="";app.groupPass="";app.groupIp="";app.buildingGroup=false;
        app.state();
    }
    private void fail(String msg){
        app.buildingGroup=false;app.state();app.toast(msg);
    }
    void start(){
        if(app.buildingGroup||own)return;
        if(app.active!=null){app.toast("Desconecte o PC antes de criar outra rede.");return;}
        try{
            manager=(WifiP2pManager)app.getSystemService(Context.WIFI_P2P_SERVICE);
            if(manager==null){fail("Wi-Fi Direct indisponível neste aparelho.");return;}
            if(channel==null)channel=manager.initialize(app,Looper.getMainLooper(),()->{channel=null;reset();});
            if(channel==null){fail("Ative o Wi-Fi e tente novamente.");return;}
            app.accepting=true;app.buildingGroup=true;app.state();
            int run=++generation;
            manager.requestGroupInfo(channel,existing->{
                if(run!=generation||app.stopped)return;
                if(existing!=null){
                    fail("Já existe um grupo Wi-Fi Direct no celular. Encerre essa conexão antes de criar outra.");return;
                }
                try{
                    requested="DIRECT-"+Wire.random(1).toUpperCase(java.util.Locale.ROOT)+"-Synko";
                    String pass;
                    try{pass=app.password.forNewGroup();}
                    catch(Exception e){fail("Abra Ajustes e defina a senha do Wi-Fi Direct novamente.");return;}
                    WifiP2pConfig cfg=new WifiP2pConfig.Builder().setNetworkName(requested).setPassphrase(pass).enablePersistentMode(false).build();
                    manager.createGroup(channel,cfg,new WifiP2pManager.ActionListener(){
                        public void onSuccess(){
                            if(run!=generation||app.stopped)return;
                            own=true;request(run,0);
                        }
                        public void onFailure(int reason){
                            if(run!=generation)return;
                            fail(reason==WifiP2pManager.BUSY?"O Wi-Fi está ocupado. Tente novamente em instantes.":"Não foi possível criar o grupo. Confira o Wi-Fi e as permissões.");
                        }
                    });
                }catch(Exception e){fail("O Android não autorizou o Wi-Fi Direct. Confira os aparelhos próximos e a localização.");}
            });
            app.main.postDelayed(()->{
                if(generation==run&&app.buildingGroup){stop();fail("O Android não confirmou a rede. Confira se o Wi-Fi está ligado.");}
            },18000);
        }catch(Exception e){fail("Confira as permissões de dispositivos próximos e o estado do Wi-Fi.");}
    }
    void checkGroup(){if(own)request(generation,0);}
    private void request(int run,int attempt){
        if(run!=generation||!own||app.stopped||channel==null)return;
        try{
            manager.requestGroupInfo(channel,g->{
                if(run!=generation||!own||app.stopped)return;
                if(g!=null&&g.isGroupOwner()&&requested.equals(g.getNetworkName())&&g.getPassphrase()!=null){
                    manager.requestConnectionInfo(channel,info->{
                        if(run!=generation||app.stopped)return;
                        if(info!=null&&info.groupFormed&&info.isGroupOwner&&info.groupOwnerAddress instanceof Inet4Address){
                            boolean first=app.groupName.isEmpty();
                            app.groupIp=info.groupOwnerAddress.getHostAddress();
                            app.groupPass=g.getPassphrase();app.groupName=g.getNetworkName();app.buildingGroup=false;
                            app.state();if(first&&app.visible)app.groupStatus();
                        }else retry(run,attempt);
                    });
                }else retry(run,attempt);
            });
        }catch(Exception e){fail("Não foi possível consultar o Wi-Fi Direct.");}
    }
    private void retry(int run,int attempt){
        if(attempt<13)app.main.postDelayed(()->request(run,attempt+1),650);
        else{stop();fail("A rede direta não está ativa.");}
    }
    void stop(){
        ++generation;
        final String check=requested;
        boolean remove=own&&!check.isEmpty();
        reset();
        if(!remove||channel==null)return;
        final WifiP2pManager.Channel ch=channel;
        try{
            manager.requestGroupInfo(ch,g->{
                if(g!=null&&g.isGroupOwner()&&check.equals(g.getNetworkName())){
                    try{manager.removeGroup(ch,new WifiP2pManager.ActionListener(){
                        public void onSuccess(){}
                        public void onFailure(int reason){app.toast("Confira no Android se a rede direta foi encerrada.");}
                    });}catch(Exception ignored){}
                }
                if(app.stopped)app.main.postDelayed(ch::close,1200);
            });
        }catch(Exception ignored){}
    }
    void close(){
        boolean active=own;stop();
        if(channel!=null&&!active)channel.close();
    }
}
