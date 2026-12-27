package br.com.synko.previa;

import android.app.Activity;
import android.app.AlertDialog;
import android.os.Handler;
import android.os.Looper;
import android.view.View;
import android.webkit.ValueCallback;

// UI thread only. The normal screen acknowledges a visible code. When it
// cannot, keep the same two explicit choices available in an Android dialog.
final class PairingPrompt {
    private final Activity host;
    private final Handler main=new Handler(Looper.getMainLooper());
    private final Runnable fallback=this::show;
    private Session target;
    private AlertDialog dialog;
    private int revision;
    private boolean scheduled;

    PairingPrompt(Activity host){this.host=host;}

    void clear(){
        ++revision;
        target=null;
        main.removeCallbacks(fallback);
        scheduled=false;
        if(dialog!=null){dialog.dismiss();dialog=null;}
    }

    ValueCallback<String> observe(Session current){
        if(current!=target)clear();
        if(current==null)return null;
        target=current;
        if(dialog!=null){update(current);return null;}
        if(!scheduled){
            scheduled=true;
            main.postDelayed(fallback,1200);
        }
        int id=++revision;
        return value->{
            if(id==revision&&"true".equals(value)){
                main.removeCallbacks(fallback);
                scheduled=false;
            }
        };
    }

    private boolean eligible(Session s){
        return s!=null&&s==target&&s.app.canConfirm(s)&&!host.isFinishing()&&!host.isDestroyed();
    }
    private void decide(Session s,boolean approve){
        if(!eligible(s)||approve&&s.accepted)return;
        s.app.command(Wire.obj("k",approve?"approve":"reject","code",s.code));
        if(s==target&&dialog!=null){
            if(eligible(s))update(s);else clear();
        }
    }
    private void show(){
        scheduled=false;
        Session s=target;
        if(!eligible(s)||dialog!=null)return;
        dialog=new AlertDialog.Builder(host)
            .setTitle("Confirmar conexão")
            .setMessage(message(s))
            .setNegativeButton("Recusar",(d,b)->decide(s,false))
            .setPositiveButton("Código igual",null)
            .setOnCancelListener(d->decide(s,false))
            .create();
        dialog.setCanceledOnTouchOutside(false);
        dialog.show();
        dialog.getButton(AlertDialog.BUTTON_POSITIVE).setOnClickListener(v->decide(s,true));
        update(s);
    }
    private String message(Session s){
        return s.peer+"\n\n"+s.code.substring(0,4)+" "+s.code.substring(4)+"\n\n"+
            (s.accepted?"Aguardando o outro aparelho…":
             "Compare os oito dígitos nas duas telas. Após a confirmação, os aparelhos poderão trocar arquivos automaticamente com o Synko aberto.");
    }
    private void update(Session s){
        dialog.setMessage(message(s));
        dialog.getButton(AlertDialog.BUTTON_NEGATIVE).setText(s.accepted?"Cancelar":"Recusar");
        dialog.getButton(AlertDialog.BUTTON_POSITIVE).setVisibility(s.accepted?View.GONE:View.VISIBLE);
    }
}
