package br.com.synko.previa;

import android.app.*;
import android.content.*;
import android.provider.Settings;

// The foreground service has a separate, quiet, ongoing notification.
// Arrival alerts are dismissible and work even with no Activity attached.
final class LocalAlerts {
    static final String CHANNEL="synko_recebidos";
    static final String OPEN="br.com.synko.previa.ABRIR_CONVERSA";
    private static final int ID=803;
    private final LinkService service;
    private final NotificationManager manager;

    LocalAlerts(LinkService service){
        this.service=service;
        manager=service.getSystemService(NotificationManager.class);
        try{
            NotificationChannel ch=new NotificationChannel(CHANNEL,"Mensagens e arquivos",NotificationManager.IMPORTANCE_HIGH);
            ch.setDescription("Avisar quando chegar uma mensagem ou quando um arquivo terminar de ser salvo.");
            ch.setLockscreenVisibility(Notification.VISIBILITY_PRIVATE);
            manager.createNotificationChannel(ch);
        }catch(RuntimeException ignored){}
    }
    boolean enabled(){return !"off".equals(service.prefs.getString("pref.alerts","on"));}
    boolean previews(){return "on".equals(service.prefs.getString("pref.previews","off"));}
    boolean allowed(){
        try{
            NotificationChannel ch=manager.getNotificationChannel(CHANNEL);
            return manager.areNotificationsEnabled()&&ch!=null&&ch.getImportance()!=NotificationManager.IMPORTANCE_NONE;
        }catch(RuntimeException e){return false;}
    }
    Intent settings(){
        boolean channel=manager.areNotificationsEnabled()&&manager.getNotificationChannel(CHANNEL)!=null;
        Intent intent=new Intent(channel?Settings.ACTION_CHANNEL_NOTIFICATION_SETTINGS:Settings.ACTION_APP_NOTIFICATION_SETTINGS);
        if(channel)intent.putExtra(Settings.EXTRA_CHANNEL_ID,CHANNEL);
        return intent.putExtra(Settings.EXTRA_APP_PACKAGE,service.getPackageName());
    }
    void clear(){
        try{
            for(android.service.notification.StatusBarNotification current:manager.getActiveNotifications()){
                if(current.getId()==ID)manager.cancel(current.getTag(),ID);
            }
        }catch(RuntimeException ignored){}
    }
    void show(Arrival a){
        if(a==null||!enabled()||service.stopped)return;
        if(!allowed()){
            service.event(Wire.obj("k","notification-status","blocked",true));
            if(a.test)service.toast("Permita os avisos do Synko nos ajustes do Android.");
            return;
        }
        try{
            Intent launch=new Intent(service,MainActivity.class)
                .addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP|Intent.FLAG_ACTIVITY_SINGLE_TOP);
            launch.setIdentifier(a.contact);
            if(!a.test)launch.setAction(OPEN).putExtra("contact",a.contact);
            PendingIntent open=PendingIntent.getActivity(service,a.contact.hashCode(),launch,
                PendingIntent.FLAG_IMMUTABLE|PendingIntent.FLAG_UPDATE_CURRENT);
            Notification hidden=new Notification.Builder(service,CHANNEL)
                .setSmallIcon(R.drawable.status).setContentTitle("Synko").setContentText("Novo aviso").build();
            Notification message=new Notification.Builder(service,CHANNEL)
                .setSmallIcon(R.drawable.status).setContentTitle(a.title).setContentText(a.body)
                .setStyle(new Notification.BigTextStyle().bigText(a.body))
                .setCategory(Notification.CATEGORY_MESSAGE).setVisibility(Notification.VISIBILITY_PRIVATE)
                .setPublicVersion(hidden).setContentIntent(open).setAutoCancel(true).build();
            // Replace only the previous alert for this conversation.
            manager.notify(a.contact,ID,message);
        }catch(RuntimeException e){
            if(a.test)service.toast("Não consegui exibir o aviso. Confira as permissões do Synko.");
        }
    }
}
