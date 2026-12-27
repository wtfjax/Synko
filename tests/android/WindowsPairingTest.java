package br.com.synko.previa;

import android.content.Context;
import android.os.Looper;
import java.net.InetAddress;
import java.net.Socket;
import java.util.concurrent.atomic.AtomicReference;
import java.util.function.BooleanSupplier;
import javax.net.ssl.SSLSocket;
import org.json.JSONObject;
import org.junit.Test;
import org.junit.runner.RunWith;
import org.robolectric.Robolectric;
import org.robolectric.RobolectricTestRunner;
import org.robolectric.annotation.Config;
import org.robolectric.annotation.LooperMode;
import org.robolectric.shadows.ShadowLog;
import static org.junit.Assert.*;
import static org.robolectric.Shadows.shadowOf;

// Launched by windows_interop.py with an isolated Windows engine. The
// service and session are the same classes packed into the Android app.
// Only the TCP transport is connected directly, on loopback. No LAN, no
// discovery, no AndroidKeyStore, no real contact, no persistent profile.
@RunWith(RobolectricTestRunner.class)
@Config(manifest=Config.NONE, sdk={29,35})
@LooperMode(LooperMode.Mode.PAUSED)
public class WindowsPairingTest {
    private final AtomicReference<String> last=new AtomicReference<>("{}");
    private final AtomicReference<Throwable> failure=new AtomicReference<>();

    private void pump() {
        shadowOf(Looper.getMainLooper()).idle();
        if(failure.get()!=null)throw new AssertionError(failure.get());
    }
    private String lastStage(){
        String stage="No initial-session diagnostic";
        for(ShadowLog.LogItem item:ShadowLog.getLogsForTag("SynkoLink"))stage=item.msg;
        return stage;
    }
    private void waitFor(String what,BooleanSupplier done) throws Exception {
        long end=System.nanoTime()+12_000_000_000L;
        do {
            pump();
            if(done.getAsBoolean())return;
            Thread.sleep(10);
        }while(System.nanoTime()<end);
        fail("No response for "+what);
    }
    private JSONObject state() throws Exception {
        pump();
        return new JSONObject(last.get());
    }
    private void signal(String text) {
        System.out.println("\nSYNKO-TEST "+text);
        System.out.flush();
    }
    private void acceptEvent(String json){
        try {
            JSONObject o=new JSONObject(json);
            if(o.getString("k").equals("state"))last.set(json);
        }catch(Exception e){failure.set(e);}
    }
    private boolean messageConfirmed(LinkService service,String name,boolean out){
        synchronized(service.book){
            for(JSONObject m:service.messages.values())
                if(m.optBoolean("out")==out&&"done".equals(m.optString("s"))&&name.equals(m.optString("name")))return true;
            return false;
        }
    }
    @Test public void realWindowsSessionWithUnavailableListener() throws Exception {
        int port=Integer.parseInt(System.getProperty("synko.test.port"));
        assertTrue(port>0&&port<=65535);
        LinkService service=Robolectric.buildService(LinkService.class).get();
        service.prefs=service.getSharedPreferences("synko-interoperability",Context.MODE_PRIVATE);
        service.prefs.edit().clear().putString("pref.alerts","off").commit();
        service.peers=new AddressBook(service.prefs);
        service.password=new DirectPassword(service.prefs);
        service.alerts=new LocalAlerts(service);
        service.error="Recepção indisponível no teste";
        try {
            for(int round=0;round<3;round++){
                last.set("{}");
                service.screen=null;
                service.visible=true;
                String pin=service.prefs.getString("remotePin","");
                // Match LinkService.connect, including its explicit TLS peer name.
                Socket raw=new Socket(InetAddress.getByName("127.0.0.1"),port);
                SSLSocket socket=(SSLSocket)Wire.clientFactory(pin).createSocket(raw,"synko.local",port,true);
                Session s=service.active=new Session(service,socket,true);
                // The user dialled in the foreground, then briefly switched
                // apps before the Windows confirmation challenge arrived.
                if(round==1)service.setVisible(false);
                Thread worker=new Thread(s);
                worker.start();
                try{
                    if(round<2){
                        // The WebView missed the first notification entirely.
                        waitFor("pending code",()->s.waiting||s.closing);
                        assertTrue(lastStage(),s.waiting);
                        service.setVisible(false);
                        service.screen=this::acceptEvent;
                        assertEquals("",service.snapshot().getString("code"));
                        service.command(Wire.obj("k","approve","code",s.code));
                        assertFalse(s.accepted);
                        service.setVisible(true);
                        JSONObject shown=state();
                        assertEquals("pair",shown.getString("state"));
                        String digits=shown.getString("code");
                        assertTrue(digits.matches("[0-9]{8}"));
                        // Test code only, over the private pipe to the Windows test.
                        signal("code "+digits);
                        if(round==0){
                            waitFor("rejection",()->service.active==null);
                            assertFalse(service.trusted());
                            assertEquals("",service.snapshot().getString("code"));
                            signal("rejected");
                            continue;
                        }
                        service.command(Wire.obj("k","approve","code",digits));
                        Thread.sleep(650);
                        service.refreshScreen();
                        assertTrue(state().getBoolean("approved"));
                        assertEquals(digits,state().getString("code"));
                        assertFalse(s.connected);
                        signal("approved");
                    }else{
                        service.screen=this::acceptEvent;
                    }
                    waitFor("online",()->s.connected||s.waiting&&!s.accepted||s.closing);
                    service.refreshScreen();
                    assertTrue(lastStage(),s.connected);
                    assertTrue(service.trusted());
                    assertEquals("online",state().getString("state"));
                    assertEquals("",state().getString("code"));
                    final String phone="phone-"+round,pc="pc-"+round;
                    service.command(Wire.obj("k","text","sid",s.sid,"text",phone));
                    waitFor("messages",()->messageConfirmed(service,phone,true)&&messageConfirmed(service,pc,false));
                    signal("messages");
                    waitFor("disconnect",()->service.active==null);
                }finally{
                    s.shutdown();
                    worker.join(4000);
                    assertFalse(worker.isAlive());
                }
            }
        }finally{
            service.stopped=true;
            service.background.shutdownNow();
            service.prepare.shutdownNow();
            service.pulse.shutdownNow();
        }
    }
}
