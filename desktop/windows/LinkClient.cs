using System;
using System.Collections.Concurrent;
using System.Collections.Generic;
using System.Diagnostics;
using System.IO;
using System.Linq;
using System.Runtime.InteropServices;
using System.Security.Cryptography;
using System.Text;
using System.Threading;
using Data = System.Collections.Generic.Dictionary<string,object>;

namespace Synko {
    internal sealed class Session {
        public readonly string Sid;
        public bool Connected {get{return Sid.Length>0;}}
        public Session(string sid){Sid=sid;}
    }
    internal sealed class LinkClient : IDisposable {
        [DllImport("kernel32.dll")]
        static extern bool IsProcessorFeaturePresent(uint feature);
        readonly Action<string> notify;
        internal Action<string,string,string> Arrival;
        readonly string root, inbox;
        readonly BlockingCollection<string> outgoing=new BlockingCollection<string>(128);
        readonly bool test;
        readonly Vault vault;
        Process worker;
        Thread input,output;
        volatile bool black,stopped;
        volatile Session active;
        public Session Active {get{return active;}}
        public bool Black {get{return black;}}
        internal LinkClient(Action<string> callback,string testRoot=null){
            notify=callback;test=testRoot!=null;
            root=test?Path.Combine(testRoot,"Universal"):Files.Root;
            inbox=test?Path.Combine(testRoot,"Downloads","Synko"):Files.Inbox;
            vault=new Vault(root);
            try{black=J.Get(vault.Load("aparencia"),"color")=="night";}catch{}
        }
        string DeviceKey(){
            const string name="dispositivo";
            if(!File.Exists(Path.Combine(root,name+".dat"))){
                if(File.Exists(Path.Combine(root,"Identity.dat"))||File.Exists(Path.Combine(root,"Library.dat")))throw new InvalidDataException();
                byte[] bytes=new byte[32];
                using(var random=RandomNumberGenerator.Create())random.GetBytes(bytes);
                vault.Save(name,J.Obj("key",Convert.ToBase64String(bytes)));Array.Clear(bytes,0,bytes.Length);
            }
            return J.Need(vault.Load(name),"key",44);
        }
        List<Data> Prior(){
            var rows=new List<Data>();
            if(File.Exists(Path.Combine(root,"Library.dat")))return rows;
            foreach(string profile in new[]{"Local","iPhone"}){
                var dir=Path.Combine(Path.GetDirectoryName(root),profile);
                if(!File.Exists(Path.Combine(dir,"vinculo.dat")))continue;
                try{
                    var previous=new Vault(dir);var peer=previous.Load("vinculo");
                    if(!J.Valid(J.Get(peer,"pin"),64)||!J.Valid(J.Get(peer,"token"),64))continue;
                    var row=J.Obj("peer",J.Get(peer,"peer"),"pin",J.Get(peer,"pin"),"token",J.Get(peer,"token"),"ip",J.Get(peer,"ip"));
                    try{
                        var p=previous.Load("preferencias");foreach(var k in new[]{"accent","motion","color"})row[k]=J.Get(p,k);
                        var log=previous.Load("conversa");
                        if(log.ContainsKey("items"))row["items"]=log["items"];
                    }catch{}
                    rows.Add(row);
                }catch{}
            }
            return rows;
        }
        public void Start(string address=null){
            string key=DeviceKey();
            string folder=Program.Extract("SynkoCore.exe",root);
            // PF_AVX2_INSTRUCTIONS_AVAILABLE. Older machines use the portable build.
            string engine=IsProcessorFeaturePresent(40) ? "SynkoVoiceAvx2.exe" : "SynkoVoice.exe";
            string voice=Path.Combine(Program.Extract(engine,root),engine);
            string model=Program.Extract("ggml-base-q5_1.bin",root);
            var p=new ProcessStartInfo(Path.Combine(folder,"SynkoCore.exe")){
                UseShellExecute=false,CreateNoWindow=true,WorkingDirectory=folder,
                RedirectStandardInput=true,RedirectStandardOutput=true,StandardOutputEncoding=J.Utf8
            };
            string first=J.Print(J.Obj("op","start","root",root,"docs",inbox,"key",key,"profiles",Prior(),"test",test,"voice",voice,"model",model));
            worker=Process.Start(p);
            input=new Thread(delegate(){
                try{
                    using(var writer=new StreamWriter(worker.StandardInput.BaseStream,new UTF8Encoding(false))){
                        writer.AutoFlush=true;
                        foreach(string line in outgoing.GetConsumingEnumerable())writer.WriteLine(line);
                    }
                }catch(Exception){if(!stopped)Toast("A comunicação local foi interrompida. Abra o Synko novamente.");}
            }){IsBackground=true,Name="Synko input"};
            output=new Thread(delegate(){
                try{
                    string line;
                    while((line=worker.StandardOutput.ReadLine())!=null){
                        var v=J.Read(line);string k=J.Get(v,"k");
                        if(k=="arrival"&&Arrival!=null){
                            Arrival(J.Get(v,"title"),J.Get(v,"body"),J.Get(v,"contact"));
                            continue;
                        }
                        if(k=="state"){
                            string sid=J.Get(v,"sid");
                            if(J.Get(v,"state")!="online"||String.IsNullOrEmpty(sid))active=null;
                            else if(active==null||active.Sid!=sid)active=new Session(sid);
                        }else if(k=="prefs"){black=J.Get(v,"color")=="night";}
                        notify(line);
                    }
                }catch(Exception){}finally{
                    active=null;
                    if(!stopped)Toast("O serviço do Synko foi interrompido. Confira o espaço disponível e reabra o aplicativo.");
                }
            }){IsBackground=true,Name="Synko output"};
            output.Start();input.Start();
            Enqueue(first);
            if(!String.IsNullOrWhiteSpace(address))Command(J.Obj("k","connect","ip",address));
        }
        internal void Toast(string s){notify(J.Print(J.Obj("k","toast","text",s)));}
        void Enqueue(string line){
            if(!stopped&&!outgoing.TryAdd(line))Toast("Aguarde a operação atual e tente novamente.");
        }
        public void Command(Data msg){
            if(J.Get(msg,"k")=="pref"&&J.Get(msg,"key")=="color"){
                black=J.Get(msg,"value")=="night";
                try{vault.Save("aparencia",J.Obj("color",black?"night":"light"));}catch{}
            }
            Enqueue(J.Print(J.Obj("op","cmd","value",msg)));
        }
        public void Prepare(string[] paths,bool folder,Session peer){
            if(active==null||peer!=active){Toast("O aparelho mudou. Selecione os itens novamente.");return;}
            if(paths.Length>40||!paths.All(Files.LocalPath)){Toast("Selecione até 40 itens locais.");return;}
            Enqueue(J.Print(J.Obj("op","choose","sid",peer.Sid,"folder",folder,"paths",paths)));
        }
        public void Dispose(){
            if(stopped)return;
            stopped=true;outgoing.CompleteAdding();
            if(worker!=null){
                try{
                    if(!worker.WaitForExit(3500))worker.Kill();
                    if(input!=null&&input.IsAlive)input.Join(350);
                    if(output!=null&&output.IsAlive)output.Join(350);
                }catch{}finally{worker.Dispose();}
            }
        }
    }
}
