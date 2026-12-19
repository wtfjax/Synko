package br.com.synko.previa;

import android.Manifest;
import android.annotation.SuppressLint;
import android.app.Activity;
import android.content.*;
import android.content.pm.PackageManager;
import android.graphics.Color;
import android.net.Uri;
import android.os.*;
import android.provider.Settings;
import android.view.*;
import android.webkit.*;
import android.widget.FrameLayout;
import android.widget.TextView;
import org.json.JSONObject;
import java.io.*;
import java.util.*;

public final class MainActivity extends Activity implements LinkService.Screen {
    private static final int FILES=51, TREE=52, NEARBY=53, MEDIA=54;
    private static final String ORIGIN="https://synko.invalid/";
    private PermissionRequest pending;
    private Session pendingPeer, pickerPeer;
    private WebView web;
    private FrameLayout frame;
    private LinkService service;
    private boolean foreground,bound,ready,ownPage;
    private final ServiceConnection link=new ServiceConnection(){
        public void onServiceConnected(ComponentName name,IBinder binder){
            service=((LinkService.Connection)binder).get();
            service.screen=MainActivity.this;
            service.setVisible(foreground);
            if(ready){preferences();service.sync();}
        }
        public void onServiceDisconnected(ComponentName name){
            service=null;
            event(Wire.obj("k","state","state","error","error","Reabra o Synko para iniciar a conexão.").toString());
        }
    };
    @SuppressLint("SetJavaScriptEnabled")
    @Override protected void onCreate(Bundle saved) {
        super.onCreate(saved);
        frame=new FrameLayout(this);
        if(Build.VERSION.SDK_INT>=30){
            getWindow().setDecorFitsSystemWindows(false);
            frame.setOnApplyWindowInsetsListener((view,insets)->{
                android.graphics.Insets pad=insets.getInsets(WindowInsets.Type.systemBars()|WindowInsets.Type.displayCutout()|WindowInsets.Type.ime());
                view.setPadding(pad.left,pad.top,pad.right,pad.bottom);return WindowInsets.CONSUMED;
            });
        }
        setContentView(frame);
        bars(getSharedPreferences("synko-live-v1",MODE_PRIVATE).getString("pref.color","light"));
        try{
            web=new WebView(this);
            web.setBackgroundColor(Color.TRANSPARENT);web.setSaveEnabled(false);
            web.setImportantForAutofill(View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS);
            web.setOverScrollMode(View.OVER_SCROLL_NEVER);
            WebSettings settings=web.getSettings();
            settings.setJavaScriptEnabled(true);settings.setDomStorageEnabled(true);
            settings.setAllowFileAccess(false);settings.setAllowContentAccess(false);
            settings.setGeolocationEnabled(false);settings.setBlockNetworkLoads(true);
            settings.setMixedContentMode(WebSettings.MIXED_CONTENT_NEVER_ALLOW);
            settings.setSupportMultipleWindows(false);settings.setJavaScriptCanOpenWindowsAutomatically(false);
            settings.setMediaPlaybackRequiresUserGesture(false);
            if(Build.VERSION.SDK_INT>=33)settings.setAlgorithmicDarkeningAllowed(false);
            web.setWebViewClient(new WebViewClient(){
                @Override public boolean shouldOverrideUrlLoading(WebView view,WebResourceRequest r){return true;}
                @Override public void onPageStarted(WebView v,String url,android.graphics.Bitmap icon){
                    ownPage="https://synko.invalid/".equals(url)||"about:blank".equals(url);
                    if(!ownPage){v.removeJavascriptInterface("SynkoAndroid");v.stopLoading();}
                }
            });
            web.setWebChromeClient(new WebChromeClient(){
                @Override public void onPermissionRequest(PermissionRequest request){askMedia(request);}
                @Override public void onPermissionRequestCanceled(PermissionRequest request){
                    if(request==pending){pending=null;pendingPeer=null;}
                }
            });
            web.addJavascriptInterface(new Bridge(),"SynkoAndroid");
            frame.addView(web,new FrameLayout.LayoutParams(-1,-1));
            String page;
            try(InputStream input=getAssets().open("Synko.html");ByteArrayOutputStream out=new ByteArrayOutputStream()){
                byte[] b=new byte[16384];int n;
                while((n=input.read(b))!=-1)out.write(b,0,n);
                page=out.toString("UTF-8");
            }
            ownPage=true;
            web.loadDataWithBaseURL("https://synko.invalid/",page,"text/html",null,"https://synko.invalid/");
        }catch(Exception e){
            TextView label=new TextView(this);
            label.setText("O Synko não conseguiu abrir. Confira se o Android System WebView está disponível.");
            label.setTextColor(Color.GRAY);label.setPadding(52,90,52,40);frame.addView(label);
        }
    }
    @Override protected void onStart(){
        super.onStart();
        foreground=true;
        if(!bound){
            Intent intent=new Intent(this,LinkService.class);
            startForegroundService(intent);bound=bindService(intent,link,BIND_AUTO_CREATE);
        }else if(service!=null){service.setVisible(true);if(ready)service.sync();}
    }
    @Override protected void onStop(){
        if(ready)event(Wire.obj("k","suspend").toString());
        if(pending!=null)resolveMedia(false);
        foreground=false;if(service!=null)service.setVisible(false);super.onStop();
    }
    @Override public void event(String json){
        runOnUiThread(()->{
            if(web==null||!ready||!ownPage)return;
            String safe=JSONObject.quote(json).replace("\u2028","\\u2028").replace("\u2029","\\u2029");
            web.evaluateJavascript("window.synkoReceive&&window.synkoReceive(JSON.parse("+safe+"))",null);
        });
    }
    private void bars(String color){
        boolean light=!"night".equals(color);
        int shade=light?Color.rgb(248,249,251):Color.BLACK;
        Window w=getWindow();frame.setBackgroundColor(shade);
        w.setNavigationBarContrastEnforced(false);
        if(Build.VERSION.SDK_INT>=30){
            WindowInsetsController ctrl=w.getInsetsController();
            int mask=WindowInsetsController.APPEARANCE_LIGHT_STATUS_BARS|WindowInsetsController.APPEARANCE_LIGHT_NAVIGATION_BARS;
            if(ctrl!=null)ctrl.setSystemBarsAppearance(light?mask:0,mask);
            w.setStatusBarColor(Color.TRANSPARENT);w.setNavigationBarColor(Color.TRANSPARENT);
        }else{
            w.setStatusBarColor(shade);w.setNavigationBarColor(shade);
            w.getDecorView().setSystemUiVisibility(light?View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR|View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR:0);
        }
    }
    private void preferences(){
        String theme=service.prefs.getString("pref.color","light");bars(theme);
        event(Wire.obj("k","prefs","color",theme,
            "accent",service.prefs.getString("pref.accent","silver"),"motion",service.prefs.getString("pref.motion","auto")).toString());
    }
    private void askMedia(PermissionRequest request){
        String[] list=request.getResources();
        if(pending!=null||!ownPage||!ready||!foreground||service==null||service.active==null||!service.active.connected||
            list.length!=1||!(ORIGIN.equals(request.getOrigin().toString())||"https://synko.invalid".equals(request.getOrigin().toString()))){
            request.deny();return;
        }
        String needed;
        if(PermissionRequest.RESOURCE_AUDIO_CAPTURE.equals(list[0]))needed=Manifest.permission.RECORD_AUDIO;
        else if(PermissionRequest.RESOURCE_VIDEO_CAPTURE.equals(list[0]))needed=Manifest.permission.CAMERA;
        else{request.deny();return;}
        pending=request;pendingPeer=service.active;
        if(checkSelfPermission(needed)==PackageManager.PERMISSION_GRANTED)resolveMedia(true);
        else requestPermissions(new String[]{needed},MEDIA);
    }
    private void resolveMedia(boolean allowed){
        PermissionRequest request=pending;Session peer=pendingPeer;
        pending=null;pendingPeer=null;
        if(request==null)return;
        if(allowed&&ownPage&&foreground&&service!=null&&peer!=null&&service.active==peer&&peer.connected)
            request.grant(new String[]{request.getResources()[0]});
        else request.deny();
    }
    private final class Bridge {
        @JavascriptInterface public void post(String message){
            if(message==null||message.length()>2801000)return;
            final JSONObject cmd;
            try{cmd=new JSONObject(message);}catch(Exception e){return;}
            if(message.length()>35000&&!"capture".equals(cmd.optString("k")))return;
            runOnUiThread(()->{
                if(web==null||!ownPage)return;
                try{
                    String kind=cmd.getString("k");
                    if("sync".equals(kind))ready=true;
                    if(service==null&&!"sync".equals(kind)){event(Wire.obj("k","toast","text","Aguarde a conexão iniciar.").toString());return;}
                    if(service==null)return;
                    switch(kind){
                        case "pick":
                            Session peer=service.active;
                            if(peer!=null&&peer.sid.equals(cmd.optString("sid")))select(cmd.optString("type"));break;
                        case "view":showFile(cmd.optString("id"));break;
                        case "direct":requestDirect();break;
                        case "wifi":startActivity(new Intent(Settings.ACTION_WIFI_SETTINGS));break;
                        case "downloads":startActivity(new Intent(android.app.DownloadManager.ACTION_VIEW_DOWNLOADS));break;
                        case "pref":
                            String k=cmd.optString("key"),value=cmd.optString("value");
                            if(k.matches("color|accent|motion")&&value.length()<15)service.prefs.edit().putString("pref."+k,value).apply();
                            if("color".equals(k))bars(value);
                            break;
                        default:
                            if("sync".equals(kind))preferences();
                            service.command(cmd);
                    }
                }catch(Exception e){if(service!=null)service.toast("Não foi possível abrir essa opção no aparelho.");}
            });
        }
    }
    void select(String type){
        if(!foreground||service.active==null||!service.active.connected)return;
        pickerPeer=service.active;
        if("folder".equals(type)){
            startActivityForResult(new Intent(Intent.ACTION_OPEN_DOCUMENT_TREE).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION),TREE);return;
        }
        String mime="*/*";
        if("photos".equals(type))mime="image/*";
        if("video".equals(type))mime="video/*";
        if("audio".equals(type))mime="audio/*";
        if("apk".equals(type))mime="application/vnd.android.package-archive";
        Intent intent=new Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
            .setType(mime).putExtra(Intent.EXTRA_ALLOW_MULTIPLE,true)
            .putExtra(Intent.EXTRA_LOCAL_ONLY,true).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
        startActivityForResult(intent,FILES);
    }
    @Override protected void onActivityResult(int req,int result,Intent data){
        super.onActivityResult(req,result,data);
        if((req!=FILES&&req!=TREE)||result!=RESULT_OK||data==null||service==null)return;
        if(pickerPeer==null||service.active!=pickerPeer||!pickerPeer.connected){
            service.toast("A conexão mudou. Escolha o arquivo novamente.");return;
        }
        pickerPeer=null;
        LinkedHashSet<Uri> chosen=new LinkedHashSet<>();
        if(LocalFiles.localUri(data.getData()))chosen.add(data.getData());
        if(req==FILES&&data.getClipData()!=null){
            ClipData clip=data.getClipData();
            for(int n=0;n<clip.getItemCount();n++){
                Uri uri=clip.getItemAt(n).getUri();if(LocalFiles.localUri(uri))chosen.add(uri);
            }
        }
        if(chosen.isEmpty()||chosen.size()>40){service.toast("Selecione de 1 a 40 arquivos.");return;}
        service.offerUris(new ArrayList<>(chosen),req==TREE);
    }
    void showFile(String id){
        Uri uri=service.location(id);
        if(!LocalFiles.localUri(uri)){service.toast("Abra o arquivo na pasta de origem.");return;}
        try{
            String name=LocalFiles.title(getContentResolver(),uri,"arquivo");
            String mime=LocalFiles.mime(name);
            if(!name.toLowerCase(Locale.ROOT).matches(".*\\.(pdf|png|jpg|jpeg|webp|heic|gif|mp3|mp4|mkv|mov|avi|m4a|webm|wav|flac|ogg|txt|opus|csv|aac)$")){
                startActivity(new Intent(android.app.DownloadManager.ACTION_VIEW_DOWNLOADS));return;
            }
            Intent i=new Intent(Intent.ACTION_VIEW).setDataAndType(uri,mime).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
            startActivity(Intent.createChooser(i,"Abrir arquivo com"));
        }catch(Exception e){service.toast("Procure o arquivo em Downloads/Synko ou na pasta de origem.");}
    }
    String nearbyPermission(){return Build.VERSION.SDK_INT>=33?Manifest.permission.NEARBY_WIFI_DEVICES:Manifest.permission.ACCESS_FINE_LOCATION;}
    void requestDirect(){
        if(checkSelfPermission(nearbyPermission())!=PackageManager.PERMISSION_GRANTED){
            requestPermissions(new String[]{nearbyPermission()},NEARBY);return;
        }
        service.direct.start();
    }
    @Override public void onRequestPermissionsResult(int req,String[] permissions,int[] results){
        super.onRequestPermissionsResult(req,permissions,results);
        if(req==MEDIA){resolveMedia(results.length==1&&results[0]==PackageManager.PERMISSION_GRANTED);return;}
        if(req==NEARBY&&service!=null){
            if(results.length>0&&results[0]==PackageManager.PERMISSION_GRANTED)service.direct.start();
            else service.toast("O Wi-Fi Direct precisa da permissão. A opção de rede local continua disponível.");
        }
    }
    @Override public void onBackPressed(){
        if(web==null){super.onBackPressed();return;}
        web.evaluateJavascript("Boolean(window.synkoBack&&window.synkoBack())",result->{
            if(!"true".equals(result)&&!isFinishing())moveTaskToBack(true);
        });
    }
    @Override protected void onPause(){if(web!=null)web.onPause();super.onPause();}
    @Override protected void onResume(){super.onResume();if(web!=null)web.onResume();}
    @Override protected void onDestroy(){
        ready=false;
        if(service!=null&&service.screen==this)service.screen=null;
        if(bound){unbindService(link);bound=false;}
        if(web!=null){web.removeJavascriptInterface("SynkoAndroid");frame.removeView(web);web.destroy();web=null;}
        super.onDestroy();
    }
}
