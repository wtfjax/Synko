package br.com.synko.previa;

import android.content.*;
import android.database.Cursor;
import android.graphics.Bitmap;
import android.graphics.BitmapFactory;
import android.net.Uri;
import android.os.*;
import android.provider.DocumentsContract;
import android.provider.DocumentsContract.Document;
import android.provider.MediaStore;
import android.provider.OpenableColumns;
import android.util.Base64;
import android.webkit.MimeTypeMap;
import java.io.*;
import java.util.*;
import java.util.zip.*;
import static br.com.synko.previa.Wire.*;

final class LocalFiles {
    static final String FOLDER = Environment.DIRECTORY_DOWNLOADS+"/Synko/";
    static final int MAX_ENTRIES=10000;
    static String mime(String name){
        int dot=name.lastIndexOf('.');
        String value=dot<0?null:MimeTypeMap.getSingleton().getMimeTypeFromExtension(name.substring(dot+1).toLowerCase(Locale.ROOT));
        return value==null?"application/octet-stream":value;
    }
    static boolean localUri(Uri uri){
        return uri!=null&&"content".equalsIgnoreCase(uri.getScheme())&&uri.getAuthority()!=null;
    }
    static String title(ContentResolver resolver, Uri uri, String fallback){
        try(Cursor c=resolver.query(uri,new String[]{OpenableColumns.DISPLAY_NAME},null,null,null)){
            if(c!=null&&c.moveToFirst()&&!c.isNull(0))return clean(c.getString(0));
        }catch(Exception ignored){}
        return fallback;
    }
    static final class Source {
        String name;
        long size;
        Uri uri;
        File temporary;
        byte[] bytes;
        InputStream open(ContentResolver resolver)throws IOException{
            InputStream in=bytes!=null?new ByteArrayInputStream(bytes):temporary!=null?new FileInputStream(temporary):resolver.openInputStream(uri);
            if(in==null)throw new FileNotFoundException();
            return in;
        }
        void clear(){if(temporary!=null)temporary.delete();}
    }
    static Source sample(){
        Source s=new Source();
        s.name="Synko-Android-"+random(3)+".txt";
        s.bytes=utf("Synko\nArquivo de teste enviado pelo Android.\n\nAcentos: ação, coração e café.\nIdentificador: "+random(24)+"\n");
        s.size=s.bytes.length;
        return s;
    }
    static void room(long bytes)throws IOException{
        long free=new StatFs(Environment.getDataDirectory().getAbsolutePath()).getAvailableBytes();
        require(bytes>=0&&bytes<=MAX&&free>bytes+48L*1024*1024);
    }
    static Source document(Context ctx,Uri uri)throws Exception{
        require(localUri(uri));
        ContentResolver cr=ctx.getContentResolver();
        Source s=new Source();s.uri=uri;s.name=title(cr,uri,"Arquivo");s.size=-1;
        try(Cursor c=cr.query(uri,new String[]{OpenableColumns.SIZE},null,null,null)){
            if(c!=null&&c.moveToFirst()&&!c.isNull(0))s.size=c.getLong(0);
        }catch(Exception ignored){}
        if(s.size<0){
            s.temporary=File.createTempFile("synko-",".tmp",ctx.getCacheDir());
            try(InputStream in=cr.openInputStream(uri);OutputStream o=new FileOutputStream(s.temporary)){
                require(in!=null);s.size=copy(in,o,new byte[BLOCK],0);
            }catch(Exception e){s.clear();throw e;}
        }
        require(s.size>=0&&s.size<=MAX);
        return s;
    }
    static long copy(InputStream in,OutputStream out,byte[] buffer,long current)throws IOException{
        int n;long written=0,next=0;
        while((n=in.read(buffer))!=-1){
            if(Thread.currentThread().isInterrupted())throw new InterruptedIOException();
            require(current+written+n<=MAX);
            if(written>=next){room(BLOCK);next+=4L*1024*1024;}
            out.write(buffer,0,n);written+=n;
        }
        return written;
    }
    static Source folder(Context ctx,Uri tree)throws Exception{
        require(localUri(tree)&&DocumentsContract.isTreeUri(tree));
        ContentResolver cr=ctx.getContentResolver();
        String root=DocumentsContract.getTreeDocumentId(tree);
        String name=title(cr,DocumentsContract.buildDocumentUriUsingTree(tree,root),"Pasta");
        Source s=new Source(); s.name=clean(name+".zip");
        s.temporary=File.createTempFile("synko-",".zip",ctx.getCacheDir());
        try(ZipOutputStream z=new ZipOutputStream(new BufferedOutputStream(new FileOutputStream(s.temporary),BLOCK))){
            z.setLevel(Deflater.BEST_SPEED);
            new ZipTree(cr,tree,z).add(root,"",0);
        }catch(Exception e){s.clear();throw e;}
        s.size=s.temporary.length();
        if(s.size>MAX){s.clear();throw new IOException();}
        return s;
    }
    static final class ZipTree {
        final ContentResolver cr;
        final Uri tree;
        final ZipOutputStream z;
        final Set<String> visited=new HashSet<>();
        final byte[] buffer=new byte[BLOCK];
        long written;
        int count;
        ZipTree(ContentResolver resolver,Uri treeUri,ZipOutputStream out){cr=resolver;tree=treeUri;z=out;}
        void add(String id,String path,int depth)throws Exception{
            require(depth<=32 && visited.add(id));
            Set<String> entries=new HashSet<>();
            Uri children=DocumentsContract.buildChildDocumentsUriUsingTree(tree,id);
            try(Cursor c=cr.query(children,new String[]{Document.COLUMN_DOCUMENT_ID,Document.COLUMN_DISPLAY_NAME,Document.COLUMN_MIME_TYPE},null,null,null)){
                require(c!=null);
                while(c.moveToNext()){
                    if(Thread.currentThread().isInterrupted())throw new InterruptedIOException();
                    require(++count<=MAX_ENTRIES);
                    String key=c.getString(0),original=clean(c.getString(1)),name=original;
                    for(int i=2;!entries.add(name.toLowerCase(Locale.ROOT));i++)name=i+"_"+original;
                    boolean dir=Document.MIME_TYPE_DIR.equals(c.getString(2));
                    String item=path+name+(dir?"/":"");
                    require(!key.equals(id)&&item.length()<=1800);
                    z.putNextEntry(new ZipEntry(item));
                    if(!dir){
                        try(InputStream in=cr.openInputStream(DocumentsContract.buildDocumentUriUsingTree(tree,key))){
                            require(in!=null);written+=copy(in,z,buffer,written);
                        }
                    }
                    z.closeEntry();
                    if(dir)add(key,item,depth+1);
                }
            }
        }
    }
    static final class Sink implements Closeable {
        final ContentResolver cr;
        final Uri uri;
        String display;
        private OutputStream stream;
        private boolean published;
        private final SharedPreferences ledger;
        Sink(Context ctx,String name,long length)throws Exception{
            room(length);
            ledger=ctx.getSharedPreferences("receiving",Context.MODE_PRIVATE);
            cr=ctx.getContentResolver();
            display=clean(name);
            ContentValues attrs=new ContentValues();
            attrs.put(MediaStore.MediaColumns.DISPLAY_NAME,display);
            attrs.put(MediaStore.MediaColumns.MIME_TYPE,mime(display));
            attrs.put(MediaStore.MediaColumns.IS_PENDING,1);
            attrs.put(MediaStore.MediaColumns.RELATIVE_PATH,FOLDER);
            uri=cr.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI,attrs);
            require(uri!=null);
            ledger.edit().putBoolean(uri.toString(),true).commit();
            try{
                OutputStream f=cr.openOutputStream(uri,"w");
                require(f!=null);stream=new BufferedOutputStream(f,2*BLOCK);
            }catch(Exception e){close();throw e;}
        }
        synchronized void write(byte[] block,int n)throws IOException{require(stream!=null);stream.write(block,0,n);}
        synchronized void publish()throws Exception{
            require(stream!=null);
            stream.close();stream=null;
            ContentValues cv=new ContentValues();cv.put(MediaStore.MediaColumns.IS_PENDING,0);
            require(cr.update(uri,cv,null,null)==1);
            published=true;
            ledger.edit().remove(uri.toString()).apply();
            display=title(cr,uri,display);
        }
        public synchronized void close(){
            if(stream!=null){try{stream.close();}catch(Exception ignored){}stream=null;}
            if(!published){
                try{cr.delete(uri,null,null);ledger.edit().remove(uri.toString()).apply();}catch(Exception ignored){}
            }
        }
    }
    static void cleanPending(Context ctx){
        SharedPreferences ledger=ctx.getSharedPreferences("receiving",Context.MODE_PRIVATE);
        ContentResolver cr=ctx.getContentResolver();
        for(String raw:ledger.getAll().keySet()){
            Uri uri=Uri.parse(raw);
            if(!raw.startsWith(MediaStore.Downloads.EXTERNAL_CONTENT_URI+"/"))continue;
            try(Cursor c=cr.query(uri,new String[]{MediaStore.MediaColumns.IS_PENDING},null,null,null)){
                if(c!=null&&c.moveToFirst()&&c.getInt(0)==1)cr.delete(uri,null,null);
                ledger.edit().remove(raw).apply();
            }catch(Exception ignored){}
        }
        File[] stale=ctx.getCacheDir().listFiles((dir,name)->name.startsWith("synko-")&&(name.endsWith(".tmp")||name.endsWith(".zip")));
        if(stale!=null)for(File f:stale)if(f.lastModified()<System.currentTimeMillis()-86400000L)f.delete();
    }
    static String thumbnail(ContentResolver cr,Uri uri,int max)throws Exception{
        require(localUri(uri));
        BitmapFactory.Options op=new BitmapFactory.Options();op.inJustDecodeBounds=true;
        try(InputStream in=cr.openInputStream(uri)){BitmapFactory.decodeStream(in,null,op);}
        require(op.outWidth>0&&op.outHeight>0&&(long)op.outWidth*op.outHeight<=80000000L);
        op.inSampleSize=1;op.inJustDecodeBounds=false;
        while(Math.max(op.outWidth,op.outHeight)/op.inSampleSize>max)op.inSampleSize*=2;
        Bitmap bitmap;
        try(InputStream in=cr.openInputStream(uri)){bitmap=BitmapFactory.decodeStream(in,null,op);}
        require(bitmap!=null);
        ByteArrayOutputStream b=new ByteArrayOutputStream();
        try{bitmap.compress(Bitmap.CompressFormat.JPEG,84,b);}finally{bitmap.recycle();}
        return Base64.encodeToString(b.toByteArray(),Base64.NO_WRAP);
    }
}
