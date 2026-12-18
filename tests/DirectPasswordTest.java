package br.com.synko.previa;

import java.util.HashSet;
import java.util.Set;
public final class DirectPasswordTest {
    static void expect(boolean result){if(!result)throw new AssertionError();}
    public static void main(String[] args){
        expect(!DirectPassword.valid(null));
        expect(!DirectPassword.valid(""));
        for(int n=1;n<=64;n++)expect(DirectPassword.valid(new String(new char[n]).replace('\0','A'))==(n>=8&&n<=63));
        expect(!DirectPassword.valid(" rede teste"));
        expect(!DirectPassword.valid("rede teste "));
        expect(!DirectPassword.valid("rede teste\n"));
        expect(!DirectPassword.valid("rede café"));
        expect(DirectPassword.valid("texto !@#?"));
        Set<String> all=new HashSet<>();
        for(int i=0;i<2000;i++){
            String p=DirectPassword.generate();
            expect(DirectPassword.valid(p)&&p.matches("[A-HJ-NP-Z2-9]{10}")&&all.add(p));
        }
        System.out.println("OK: regras de senha da rede, limites e 2000 senhas automáticas.");
    }
}
