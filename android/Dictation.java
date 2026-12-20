package br.com.synko.previa;

import android.annotation.SuppressLint;
import android.content.res.AssetManager;
import android.media.AudioFormat;
import android.media.AudioRecord;
import android.media.MediaRecorder;
import android.os.SystemClock;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.concurrent.atomic.AtomicInteger;

// Single short-lived job, independent of LinkService. Audio never enters the
// WebView, the transfer queue or a temporary file.
final class Dictation implements Runnable {
    private static final int RATE=16000, LIMIT=60*RATE;
    private static final AtomicInteger counter=new AtomicInteger();
    private static final Object engine=new Object();
    interface Listener { void receive(Dictation job,String phase,String text,String error); }
    private static native byte[] transcribe(AssetManager assets,short[] samples,int count,int token);
    private static native void cancelNative(int token);
    private final int token=counter.incrementAndGet();
    private final Listener listener;
    private final AssetManager assets;
    final String id;
    final Session peer;
    private volatile boolean cancelled,stop,processing;
    Dictation(String id,Session peer,AssetManager assets,Listener listener){
        this.id=id;this.peer=peer;this.assets=assets;this.listener=listener;
    }
    void start(){new Thread(this,"Synko-Ditado").start();}
    void cancel(){
        cancelled=true;
        if(processing)cancelNative(token);
    }
    void finish(){stop=true;}
    private boolean invalid(){return cancelled||!peer.connected;}
    private void emit(String phase,String text,String error){
        if(!cancelled)listener.receive(this,phase,text,error);
    }
    @SuppressLint("MissingPermission") // Activity checks permission after the explicit microphone tap.
    private int listen(short[] data){
        int channels=AudioFormat.CHANNEL_IN_MONO, encoding=AudioFormat.ENCODING_PCM_16BIT;
        int min=AudioRecord.getMinBufferSize(RATE,channels,encoding);
        if(min<=0)return -1;
        AudioRecord mic=new AudioRecord(MediaRecorder.AudioSource.VOICE_RECOGNITION,RATE,channels,encoding,Math.max(min,8192));
        try{
            if(mic.getState()!=AudioRecord.STATE_INITIALIZED||invalid())return -1;
            mic.startRecording();
            if(mic.getRecordingState()!=AudioRecord.RECORDSTATE_RECORDING)return -1;
            emit("live","","");
            int total=0;
            long until=SystemClock.elapsedRealtime()+60000;
            while(total<LIMIT&&!invalid()&&SystemClock.elapsedRealtime()<until){
                int n=mic.read(data,total,Math.min(1600,LIMIT-total),AudioRecord.READ_NON_BLOCKING);
                if(n<0)return -1;
                total+=n;
                if(stop)break;
                if(n==0)SystemClock.sleep(15);
            }
            return total;
        }finally{
            try{if(mic.getRecordingState()==AudioRecord.RECORDSTATE_RECORDING)mic.stop();}
            finally{mic.release();}
        }
    }
    @Override public void run(){
        short[] audio=null;
        String failure="model";
        try{
            System.loadLibrary("synko_speech");
            if(invalid())return;
            audio=new short[LIMIT];
            failure="microphone";
            int count=listen(audio);
            if(invalid())return;
            if(count<0){emit("failed","","microphone");return;}
            if(count<RATE/5){emit("failed","","empty");return;}
            emit("working","","");
            failure="model";
            byte[] result;
            synchronized(engine){
                processing=true;
                try{
                    if(invalid())return;
                    result=transcribe(assets,audio,count,token);
                }finally{processing=false;}
            }
            if(invalid())return;
            if(result!=null&&result.length>1&&result[0]==0){
                emit("text",new String(result,1,result.length-1,StandardCharsets.UTF_8),"");
            }else{
                int reason=result!=null&&result.length>0?result[0]:2;
                emit("failed","",reason==1?"empty":reason==4?"limit":"model");
            }
        }catch(SecurityException denied){emit("failed","","denied");}
        catch(RuntimeException|LinkageError|OutOfMemoryError error){emit("failed","",failure);}
        finally{if(audio!=null)Arrays.fill(audio,(short)0);}
    }
}
