using System;
using System.Net;
using System.Linq;

namespace Synko {
    internal sealed class CheckLink {
        public static int Main(string[] args) {
            if(args.Length!=1||Lan.Route(args[0])==null){Console.WriteLine("Informe o IPv4 do Synko Android na rede local.");return 2;}
            string pin=null;
            Lan.Route(args[0]).Find((addr,key,label)=>{
                if(addr==args[0]){pin=key;Console.WriteLine("Descoberta OK");}
            },()=>pin!=null);
            string where="TLS";
            try{
                using(var wire=new Wire(args[0],pin??"")){
                    wire.Connect();Console.WriteLine("TLS OK");
                    where="Saudação";var greeting=wire.Expect("hello");
                    J.Check(J.Number(greeting,"v")==1);
                    Console.WriteLine("Protocolo OK");
                }
                return 0;
            }
            catch(Exception err){
                Console.WriteLine("Falha em "+where);
                for(Exception e=err;e!=null;e=e.InnerException)Console.WriteLine(e.GetType().Name+" "+e.Message);
                return 1;
            }
        }
    }
}
