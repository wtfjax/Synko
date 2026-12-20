package br.com.synko.previa;

// Immutable snapshot. No Uri, full path, or credentials go to the system.
final class Arrival {
    final String title, body, contact;
    final boolean test;

    private Arrival(String title,String body,String contact,boolean test){
        this.title=title;this.body=body;this.contact=contact;this.test=test;
    }
    static Arrival test(){
        return new Arrival("Synko","Tudo certo! Os avisos deste aparelho estão funcionando.","test",true);
    }
    static String compact(String s,int limit){
        StringBuilder b=new StringBuilder();
        boolean space=false;
        for(int i=0;i<s.length();){
            int c=s.codePointAt(i);
            i+=Character.charCount(c);
            if(Character.isWhitespace(c)||Character.isSpaceChar(c)||Character.isISOControl(c)){
                space=b.length()!=0;continue;
            }
            if((Character.getType(c)==Character.FORMAT&&c!=0x200d)||Character.getType(c)==Character.SURROGATE)continue;
            if(b.length()+(space?1:0)+Character.charCount(c)>limit){b.append('…');break;}
            if(space){b.append(' ');space=false;}
            b.appendCodePoint(c);
        }
        return b.toString();
    }
    static Arrival received(String contact,String peer,String kind,String name,String saved,
                            String status,boolean outgoing,boolean previews){
        if(outgoing||!"done".equals(status))return null;
        String body;
        if("file".equals(kind)){
            if(saved.isEmpty()||saved.contains("/")||saved.contains("\\"))return null;
            body="Arquivo recebido";
            if(previews)body+=" · "+compact(saved,145);
        }else if("text".equals(kind)){
            body=previews?compact(name,168):"";
            if(body.isEmpty())body="Nova mensagem";
        }else return null;
        String title=compact(peer,48);
        return new Arrival(title.isEmpty()?"Synko":title,body,contact,false);
    }
}
