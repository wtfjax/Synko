package br.com.synko.previa;

import android.content.SharedPreferences;
import android.security.keystore.KeyGenParameterSpec;
import android.security.keystore.KeyProperties;
import android.util.Base64;
import java.nio.charset.StandardCharsets;
import java.security.KeyStore;
import java.security.SecureRandom;
import java.util.Arrays;
import javax.crypto.Cipher;
import javax.crypto.KeyGenerator;
import javax.crypto.SecretKey;
import javax.crypto.spec.GCMParameterSpec;

/** Configuração da próxima rede. Não altera a chave de identidade do pareamento. */
final class DirectPassword {
    private static final String STORE="AndroidKeyStore",ALIAS="Synko.Direct.v1",FIELD="direct.v1";
    private static final String ALPHABET="ABCDEFGHJKLMNPQRSTUVWXYZ23456789";
    private static final SecureRandom RNG=new SecureRandom();
    private final SharedPreferences prefs;
    DirectPassword(SharedPreferences prefs){this.prefs=prefs;}
    boolean custom(){return prefs.contains(FIELD);}
    static boolean valid(String text){
        return text!=null&&text.matches("[ -~]{8,63}")&&text.trim().equals(text);
    }
    static String generate(){
        StringBuilder password=new StringBuilder(10);
        for(int i=0;i<10;i++)password.append(ALPHABET.charAt(RNG.nextInt(ALPHABET.length())));
        return password.toString();
    }
    private SecretKey key(boolean create)throws Exception{
        KeyStore keys=KeyStore.getInstance(STORE);keys.load(null);
        SecretKey existing=(SecretKey)keys.getKey(ALIAS,null);
        if(existing!=null)return existing;
        if(!create)throw new java.security.KeyStoreException();
        KeyGenerator gen=KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES,STORE);
        gen.init(new KeyGenParameterSpec.Builder(ALIAS,KeyProperties.PURPOSE_ENCRYPT|KeyProperties.PURPOSE_DECRYPT)
            .setKeySize(256).setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE).build());
        return gen.generateKey();
    }
    synchronized boolean store(String custom)throws Exception{
        if(custom.isEmpty())return prefs.edit().remove(FIELD).commit();
        if(!valid(custom))return false;
        Cipher cipher=Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.ENCRYPT_MODE,key(true));
        byte[] iv=cipher.getIV(),plain=custom.getBytes(StandardCharsets.US_ASCII);
        if(iv.length!=12)return false;
        try{
            byte[] sealed=cipher.doFinal(plain),pack=Arrays.copyOf(iv,iv.length+sealed.length);
            System.arraycopy(sealed,0,pack,iv.length,sealed.length);
            return prefs.edit().putString(FIELD,Base64.encodeToString(pack,Base64.NO_WRAP)).commit();
        }finally{Arrays.fill(plain,(byte)0);}
    }
    synchronized String forNewGroup()throws Exception{
        String stored=prefs.getString(FIELD,null);
        if(stored==null)return generate();
        byte[] pack=Base64.decode(stored,Base64.NO_WRAP);
        if(pack.length<36||pack.length>91)throw new java.security.GeneralSecurityException();
        Cipher cipher=Cipher.getInstance("AES/GCM/NoPadding");
        cipher.init(Cipher.DECRYPT_MODE,key(false),new GCMParameterSpec(128,pack,0,12));
        byte[] plain=cipher.doFinal(pack,12,pack.length-12);
        try{
            String value=new String(plain,StandardCharsets.US_ASCII);
            if(!valid(value))throw new java.security.GeneralSecurityException();
            return value;
        }finally{Arrays.fill(plain,(byte)0);}
    }
}
