using System;
using System.Collections.Concurrent;
using System.IO;
using System.Threading;
using Data = System.Collections.Generic.Dictionary<string,object>;

namespace Synko {
    internal static class TestPort {public static int Value;}
    internal static class WindowsProbe {
        static readonly ConcurrentDictionary<string,Data> rows=new ConcurrentDictionary<string,Data>();
        static void Until(Func<bool> ok,string what){
            if(!SpinWait.SpinUntil(ok,15000))throw new IOException(what);
        }
        static void Event(string json){
            Data p=J.Read(json);
            if(J.Get(p,"k")=="item"){
                Data m=(Data)p["item"];
                if(J.Get(m,"s")=="done")rows[J.Get(m,"name")]=m;
            }
        }
        public static int Main(string[] args) {
            try{
                TestPort.Value=Int32.Parse(args[0]);
                bool fresh=args[1]=="first";
                J.Check(Files.Root==Environment.GetEnvironmentVariable("SYNKO_TEST_DIR") &&
                    Files.Inbox==Path.Combine(Files.Root,"Recebidos"));
#if SYNKO_IPHONE
                J.Check(Files.IphoneProfile && Files.MutexPrefix==@"Local\Synko.Conexao.iPhone." && Files.AppTitle=="Synko · iPhone");
#else
                J.Check(!Files.IphoneProfile && Files.MutexPrefix==@"Local\Synko.Conexao." && Files.AppTitle=="Synko");
#endif
                using(var app=new LinkClient(Event,Files.Root)){
                    J.Check(app.Known!=fresh);
                    app.Connect("127.0.0.1","");
                    if(fresh){
                        Until(()=>app.Active!=null&&app.Active.Waiting,"código no Windows");
                        Console.WriteLine(app.Active.Code);
                        J.Check(Console.ReadLine()=="approve");
                        app.Command(J.Obj("k","approve","code",app.Active.Code));
                    }
                    Until(()=>app.Active!=null&&app.Active.Connected&&app.Known,"conexão no Windows");
                    app.Command(J.Obj("k","text","text","Do outro lado ✓"));
                    if(fresh){
                        byte[] data=new byte[262431];
                        for(int i=0;i<data.Length;i++)data[i]=(byte)(i%251);
                        string file=Path.Combine(Files.Root,"peer.bin");
                        File.WriteAllBytes(file,data);
                        app.Prepare(new[]{file},false,app.Active);
                        Until(()=>rows.ContainsKey("peer.bin")&&rows.ContainsKey("iPhone.bin"),"arquivos no Windows");
                        J.Check(J.Hash(File.ReadAllBytes(Path.Combine(Files.Inbox,"iPhone.bin")))==J.Hash(data));
                    }
                    Until(()=>rows.ContainsKey("Olá do iPhone 👋")&&rows.ContainsKey("Do outro lado ✓"),"mensagens no Windows");
                    Console.WriteLine("ok");
                    J.Check(Console.ReadLine()=="close");
                }
                return 0;
            }catch(Exception ex){Console.Error.WriteLine(ex);return 1;}
        }
    }
}
