package br.com.synko.previa;

import android.app.Notification;
import android.app.NotificationManager;
import android.content.Context;
import android.content.Intent;
import android.net.Uri;
import android.os.Looper;
import org.json.JSONObject;
import org.junit.After;
import org.junit.Before;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.annotation.Config;
import org.robolectric.annotation.LooperMode;
import org.robolectric.shadows.ShadowNotificationManager;
import java.util.List;
import static org.junit.Assert.*;
import static org.robolectric.Shadows.shadowOf;

// Attach the packaged service classes to a simulated Android runtime, without
// starting a listener, accessing a device or calling the user's Activity.
@RunWith(RobolectricTestRunner.class)
@Config(manifest=Config.NONE, sdk={29,35})
@LooperMode(LooperMode.Mode.PAUSED)
public class LocalAlertsTest {
    private LinkService service;
    private NotificationManager manager;
    private ShadowNotificationManager system;
    private static final String A="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa";
    private static final String B="bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb";
    private final Uri saved=Uri.parse("content://media/external/downloads/55");

    @Before public void setUp(){
        service=Robolectric.buildService(LinkService.class).get();
        service.prefs=service.getSharedPreferences("synko-qa",Context.MODE_PRIVATE);
        service.prefs.edit().clear().putString("peer","Notebook").commit();
        service.peers=new AddressBook(service.prefs);
        service.password=new DirectPassword(service.prefs);
        manager=service.getSystemService(NotificationManager.class);
        system=shadowOf(manager);
        system.setNotificationsEnabled(true);
        service.alerts=new LocalAlerts(service);
        assertNull(service.screen);
        assertFalse(service.visible);
        assertTrue(service.alerts.allowed());
        assertTrue(service.alerts.enabled());
        assertFalse(service.alerts.previews());
    }
    @After public void stop(){
        if(service==null)return;
        service.stopped=true;
        service.background.shutdownNow();
        service.prepare.shutdownNow();
        service.pulse.shutdownNow();
        if(manager!=null)manager.cancelAll();
    }
    private void idle(){shadowOf(Looper.getMainLooper()).idle();}
    private JSONObject item(String id,String kind,String state,boolean outgoing){
        return Wire.obj("id",id,"name","Exemplo interno","kind",kind,"s",state,"out",outgoing);
    }
    private void none(){idle();assertTrue(system.getAllNotifications().isEmpty());}
    private Notification single(String body){
        idle();
        List<Notification> posted=system.getAllNotifications();
        assertEquals(1,posted.size());
        Notification n=posted.get(0);
        assertEquals(body,n.extras.getCharSequence(Notification.EXTRA_TEXT).toString());
        assertEquals(Notification.CATEGORY_MESSAGE,n.category);
        assertEquals(LocalAlerts.CHANNEL,n.getChannelId());
        assertEquals(Notification.VISIBILITY_PRIVATE,n.visibility);
        assertNotNull(n.publicVersion);
        assertEquals("Novo aviso",n.publicVersion.extras.getCharSequence(Notification.EXTRA_TEXT));
        assertTrue((n.flags&Notification.FLAG_AUTO_CANCEL)!=0);
        return n;
    }

    @Test public void backgroundTextAndIntent(){
        assertEquals(NotificationManager.IMPORTANCE_HIGH,manager.getNotificationChannel(LocalAlerts.CHANNEL).getImportance());
        service.record(item(A,"text","done",false),null,true);
        Notification n=single("Nova mensagem");
        assertEquals("Notebook",n.extras.getCharSequence(Notification.EXTRA_TITLE));
        Intent intent=shadowOf(n.contentIntent).getSavedIntent();
        assertEquals(LocalAlerts.OPEN,intent.getAction());
        assertEquals(MainActivity.class.getName(),intent.getComponent().getClassName());
        assertEquals(service.peers.slot,intent.getStringExtra("contact"));
        assertEquals(1,intent.getExtras().size());
        service.alerts.clear();
        none();
        service.record(item(A,"text","done",false),null,true);
        service.messages.clear();
        service.restore();
        service.sync();
        assertTrue(service.messages.containsKey(A));
        none();
    }

    @Test public void fileNeedsCompletionAndSavedName(){
        service.prefs.edit().putString("pref.previews","on").commit();
        service.record(item(A,"file","running",false),null,false);
        service.update(A,"running",4,2,null,null,null);
        none();
        service.update(A,"done",8,0,"digest",saved,"Fotos (1).zip");
        single("Arquivo recebido · Fotos (1).zip");
        service.alerts.clear();
        service.update(A,"done",8,0,"digest",saved,"Fotos (1).zip");
        service.record(item(B,"file","running",false),null,false);
        service.update(B,"failed",5,0,null,null,null);
        none();
    }

    @Test public void preferencesAndPermission(){
        service.record(item(A,"text","done",true),null,true);
        none();
        service.prefs.edit().putString("pref.alerts","off").commit();
        service.record(item(B,"text","done",false),null,true);
        service.alerts.show(Arrival.test());
        none();
        service.prefs.edit().putString("pref.alerts","on").commit();
        system.setNotificationsEnabled(false);
        assertFalse(service.alerts.allowed());
        service.alerts.show(Arrival.test());
        assertEquals(android.provider.Settings.ACTION_APP_NOTIFICATION_SETTINGS,service.alerts.settings().getAction());
        none();
        system.setNotificationsEnabled(true);
        service.alerts.show(Arrival.test());
        Notification n=single(Arrival.test().body);
        assertFalse(shadowOf(n.contentIntent).getSavedIntent().hasExtra("contact"));
    }

    @Test public void latestPerChatAndPendingPrivacyChange(){
        service.prefs.edit().putString("pref.previews","on").commit();
        service.record(item(A,"text","done",false),null,true);
        single("Exemplo interno");
        service.record(item(B,"file","running",false),null,false);
        service.update(B,"done",8,0,"digest",saved,"Foto.jpg");
        single("Arquivo recebido · Foto.jpg");
        service.alerts.clear();
        none();
        service.record(item("cccccccccccccccccccccccccccccccc","text","done",false),null,true);
        service.prefs.edit().putString("pref.previews","off").commit();
        none();
        String id="dddddddddddddddddddddddddddddddd";
        service.record(item(id,"file","running",false),null,false);
        service.update(id,"done",8,0,"digest",saved,"Foto.jpg");
        single("Arquivo recebido");
    }

    @Test public void serviceIndicatorSurvivesMute(){
        manager.createNotificationChannel(new android.app.NotificationChannel(LinkService.CHANNEL,
            "Conexão local",NotificationManager.IMPORTANCE_LOW));
        service.state();
        service.record(item(A,"text","done",false),null,true);
        idle();
        assertEquals(2,system.getAllNotifications().size());
        service.alerts.clear();
        idle();
        assertEquals(1,system.getAllNotifications().size());
        assertEquals(LinkService.CHANNEL,system.getAllNotifications().get(0).getChannelId());
        assertEquals(android.provider.Settings.ACTION_CHANNEL_NOTIFICATION_SETTINGS,service.alerts.settings().getAction());
        assertEquals(LocalAlerts.CHANNEL,service.alerts.settings().getStringExtra(android.provider.Settings.EXTRA_CHANNEL_ID));
    }
}
