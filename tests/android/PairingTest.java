package br.com.synko.previa;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.Context;
import android.view.View;
import android.webkit.ValueCallback;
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
import org.robolectric.android.controller.ActivityController;
import org.robolectric.shadows.ShadowAlertDialog;

import javax.net.ssl.SSLSocket;
import java.net.InetAddress;
import java.net.ServerSocket;
import java.net.Socket;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.TimeUnit;
import static org.junit.Assert.*;
import static org.robolectric.Shadows.shadowOf;

// Real LinkService snapshots and commands, a local socket and a test-only
// pending session. No user profile, OS Wi-Fi access, or external peer.
@RunWith(RobolectricTestRunner.class)
@Config(manifest=Config.NONE, sdk={29,35})
@LooperMode(LooperMode.Mode.PAUSED)
public class PairingTest {
    private LinkService service;
    private Session peer;
    private Socket receiver;
    private PairingPrompt prompt;
    private ActivityController<Activity> activity;
    private final List<String> events=new ArrayList<>();
    private static final String CODE="00123456";

    @Before public void setUp() throws Exception {
        service=Robolectric.buildService(LinkService.class).get();
        service.prefs=service.getSharedPreferences("synko-pair-qa",Context.MODE_PRIVATE);
        service.prefs.edit().clear().commit();
        service.peers=new AddressBook(service.prefs);
        service.password=new DirectPassword(service.prefs);
        service.screen=events::add;
        service.visible=true;
        InetAddress loop=InetAddress.getByName("127.0.0.1");
        try(ServerSocket listen=new ServerSocket(0,1,loop)){
            SSLSocket sock=(SSLSocket)Wire.clientFactory("").createSocket(loop,listen.getLocalPort());
            receiver=listen.accept();
            service.active=peer=new Session(service,sock,true);
        }
        peer.peer="Notebook de teste";
    }
    @After public void stop() throws Exception {
        if(prompt!=null)prompt.clear();
        if(activity!=null)activity.pause().stop().destroy();
        if(service!=null){
            service.stopped=true;
            service.background.shutdownNow();
            service.prepare.shutdownNow();
            service.pulse.shutdownNow();
        }
        if(peer!=null){
            peer.shutdown();
            peer.output.shutdownNow();
            peer.controls.shutdownNow();
        }
        if(receiver!=null)receiver.close();
    }
    private void pending(){
        peer.code=CODE;
        peer.waiting=true;
    }
    private void startPrompt(){
        pending();
        activity=Robolectric.buildActivity(Activity.class).setup();
        prompt=new PairingPrompt(activity.get());
    }
    private AlertDialog afterDelay(){
        shadowOf(Looper.getMainLooper()).idleFor(1300,TimeUnit.MILLISECONDS);
        AlertDialog d=ShadowAlertDialog.getLatestAlertDialog();
        return d!=null&&d.isShowing()?d:null;
    }
    @Test public void renderedPageDoesNotDuplicateThePrompt(){
        startPrompt();
        prompt.observe(peer).onReceiveValue("true");
        assertNull(afterDelay());
        assertFalse(peer.accepted);
    }
    @Test public void absentPageGetsNativeConfirmationAndCancellation(){
        startPrompt();
        prompt.observe(peer);
        AlertDialog d=afterDelay();
        assertNotNull(d);
        assertTrue(shadowOf(d).getMessage().toString().contains("0012 3456"));
        assertTrue(shadowOf(d).getMessage().toString().contains(peer.peer));
        assertFalse(peer.accepted);
        d.getButton(AlertDialog.BUTTON_POSITIVE).performClick();
        assertTrue(peer.accepted);
        assertFalse(peer.connected);
        assertTrue(d.isShowing());
        assertEquals(View.GONE,d.getButton(AlertDialog.BUTTON_POSITIVE).getVisibility());
        assertTrue(shadowOf(d).getMessage().toString().contains("Aguardando"));
        d.getButton(AlertDialog.BUTTON_NEGATIVE).performClick();
        assertNull(afterDelay());
        assertTrue(peer.closing);
        assertFalse(service.trusted());
    }
    @Test public void staleAcknowledgementCannotHideNewPrompt(){
        startPrompt();
        ValueCallback<String> stale=prompt.observe(peer);
        prompt.clear();
        prompt.observe(peer).onReceiveValue("false");
        stale.onReceiveValue("true");
        assertNotNull(afterDelay());
        prompt.observe(null);
        assertNull(afterDelay());
        assertFalse(peer.accepted);
    }
    @Test public void missingPageDoesNotExposeHiddenOrExpiredCode(){
        startPrompt();
        prompt.observe(peer);
        service.setVisible(false);
        assertNull(afterDelay());
        service.setVisible(true);
        prompt.observe(peer);
        peer.shutdown();
        assertNull(afterDelay());
    }
    @Test public void pendingNativeButtonCannotApproveReplacement(){
        startPrompt();
        prompt.observe(peer);
        AlertDialog dialog=afterDelay();
        assertNotNull(dialog);
        service.active=null;
        dialog.getButton(AlertDialog.BUTTON_POSITIVE).performClick();
        assertFalse(peer.accepted);
        assertFalse(service.trusted());
    }
    private JSONObject latest() throws Exception {
        shadowOf(Looper.getMainLooper()).idle();
        return new JSONObject(events.get(events.size()-1));
    }
    @Test public void listenerErrorDoesNotHideOutgoingPair() throws Exception {
        // A local port can be in use even while an outbound session works.
        service.error="Não foi possível receber conexões.";
        pending();
        service.state();
        JSONObject state=latest();
        assertEquals("pair",state.getString("state"));
        assertEquals(CODE,state.getString("code"));
        assertEquals("",state.getString("error"));
        peer.waiting=false;
        peer.connected=true;
        service.state();
        assertEquals("online",latest().getString("state"));
        assertEquals("",latest().getString("code"));
        service.active=null;
        service.state();
        assertEquals("error",latest().getString("state"));
    }
    @Test public void returnToForegroundReplaysPendingCode() throws Exception {
        pending();
        service.setVisible(false);
        service.screen=null;
        service.state();
        shadowOf(Looper.getMainLooper()).idle();
        service.screen=events::add;
        service.setVisible(true);
        assertEquals("pair",latest().getString("state"));
        assertEquals(CODE,latest().getString("code"));
    }
    @Test public void consentRequiresTheDisplayedCode() throws Exception {
        pending();
        service.command(Wire.obj("k","approve","code","87654321"));
        assertFalse(peer.accepted);
        assertEquals(1,peer.consent.getCount());
        service.command(Wire.obj("k","approve","code",CODE));
        assertTrue(peer.accepted);
        assertEquals(0,peer.consent.getCount());
        assertFalse(peer.connected);
        assertTrue(service.snapshot().getBoolean("approved"));
    }
    @Test public void queuedEventReadsCurrentState() throws Exception {
        // Hold the UI queue still until the worker has moved from
        // connecting to pairing. Never deliver a stale connecting event.
        Thread worker=new Thread(service::state);
        worker.start();
        worker.join(5000);
        assertFalse(worker.isAlive());
        pending();
        service.state();
        assertEquals("pair",latest().getString("state"));
        assertEquals(CODE,latest().getString("code"));
    }
    @Test public void backgroundCannotApprove() throws Exception {
        pending();
        service.setVisible(false);
        assertEquals("",service.snapshot().getString("code"));
        service.command(Wire.obj("k","approve","code",CODE));
        assertFalse(peer.accepted);
        service.setVisible(true);
        assertEquals(CODE,latest().getString("code"));
    }
    @Test public void noStaleCodeAfterReject() throws Exception {
        pending();
        service.command(Wire.obj("k","reject","code",CODE));
        assertTrue(peer.closing);
        assertEquals("",service.snapshot().getString("code"));
        assertFalse(service.trusted());
    }
    @Test public void pausedSessionDoesNotExposeCode() throws Exception {
        pending();
        service.accepting=false;
        assertEquals("off",service.snapshot().getString("state"));
        assertEquals("",service.snapshot().getString("code"));
        service.command(Wire.obj("k","approve","code",CODE));
        assertFalse(peer.accepted);
    }
    @Test public void expiredSessionDoesNotExposeCode() throws Exception {
        pending();
        peer.shutdown();
        assertNotEquals("pair",service.snapshot().getString("state"));
        assertEquals("",service.snapshot().getString("code"));
        service.command(Wire.obj("k","approve","code",CODE));
        assertFalse(peer.accepted);
    }
    @Test public void incompleteCodeDoesNotAllowConsent() throws Exception {
        peer.waiting=true;
        for(String invalid:new String[]{"","1234567","123456789","1234x678"}){
            peer.code=invalid;
            assertEquals("",service.snapshot().getString("code"));
            service.command(Wire.obj("k","approve","code",invalid));
            assertFalse(peer.accepted);
        }
    }
}
