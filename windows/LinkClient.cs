using System;
using System.Collections;
using System.Collections.Generic;
using System.IO;
using System.Linq;
using System.Security.Cryptography;
using System.Threading;
using Data = System.Collections.Generic.Dictionary<string, object>;

namespace Synko {
    internal class Vault {
        readonly string root;
        public Vault(string path){root=path;Directory.CreateDirectory(path);}
        public Data Load(string name){
            var path=Path.Combine(root,name+".dat");
            if(!File.Exists(path))return new Data();
            var bytes=ProtectedData.Unprotect(File.ReadAllBytes(path),J.Utf8.GetBytes("Synko v1 "+name),DataProtectionScope.CurrentUser);
            return J.Read(J.Utf8.GetString(bytes));
        }
        public void Save(string name,Data obj) {
            string path=Path.Combine(root,name+".dat"),tmp=path+"."+J.Random(6)+".tmp";
            var data=ProtectedData.Protect(J.Utf8.GetBytes(J.Print(obj)),J.Utf8.GetBytes("Synko v1 "+name),DataProtectionScope.CurrentUser);
            try{
                File.WriteAllBytes(tmp,data);
                if(File.Exists(path))File.Replace(tmp,path,null);else File.Move(tmp,path);
            } finally {if(File.Exists(tmp))File.Delete(tmp);}
        }
    }

#if !SYNKO_UNIVERSAL
    internal sealed class LinkClient : IDisposable {
        public const string Name="Meu PC";
        readonly object gate=new object(),book=new object();
        readonly Vault vault;
        readonly Action<string> notify;
        readonly Dictionary<string,Data> history=new Dictionary<string,Data>();
        readonly List<string> order=new List<string>();
        readonly Dictionary<string,string> locations=new Dictionary<string,string>();
        readonly Dictionary<string,Data> devices=new Dictionary<string,Data>();
        readonly Timer pulse,saveTimer;
        readonly object preparation=new object(),rendering=new object();
        Data prefs=new Data();
        volatile Session active;
        volatile bool stopped,enabled=true;
        volatile string ip="",peer="",pin="",credential="",failure="";
        bool dirty,restoreWarning;
        long scanAfter,tryAfter;
        int busyScan,scanEpoch;
        public Session Active {get{return active;}}
        public bool Black {get{return J.Get(prefs,"color")=="night";}}
        public bool Known {get{return pin!=""&&credential!="";}}
        public LinkClient(Action<string> callback,string root=null) {
            vault=new Vault(root??Files.Root);notify=callback;
            saveTimer=new Timer(delegate{SaveHistory();},null,Timeout.Infinite,Timeout.Infinite);
            try {
                var trust=vault.Load("vinculo");
                if(J.Valid(J.Get(trust,"token"),64)&&J.Valid(J.Get(trust,"pin"),64)){
                    credential=J.Get(trust,"token");pin=J.Get(trust,"pin");peer=J.Label(J.Get(trust,"peer"));ip=J.Get(trust,"ip");
                }
                prefs=vault.Load("preferencias");
                var log=vault.Load("conversa");
                if(log.ContainsKey("items")){
                    foreach(object raw in (IEnumerable)log["items"]){
                        var row=(Data)raw;var item=(Data)row["item"];
                        if(J.Busy(J.Get(item,"s")))item["s"]="failed";
                        string id=J.Id(item);
                        history.Add(id,item);order.Add(id);
                        if(!String.IsNullOrEmpty(J.Get(row,"path")))locations[id]=J.Get(row,"path");
                    }
                }
            }catch{restoreWarning=true;}
            pulse=new Timer(Tick,null,Timeout.Infinite,Timeout.Infinite);
        }
        public void Start(string firstIp=null) {
            pulse.Change(500,1500);
            if(!String.IsNullOrEmpty(firstIp))Connect(firstIp,"");
            else if(Known&&ip!="")Connect(ip,"");
            else Scan();
        }
        void Tick(object state) {
            if(stopped)return;
            try {
                var s=active;
                if(s!=null){s.Beat();return;}
                if(!enabled)return;
                if(J.Now>=scanAfter)Scan();
                if(Known&&J.Now>=tryAfter&&ip!="")Connect(ip,"",true);
            }catch{}
        }
        public void Scan() {
            // The iPhone does not advertise itself over UDP. Use only the
            // supplied IP address or the last confirmed peer in this profile.
            if(Files.IphoneProfile)return;
            if(stopped||active!=null||Interlocked.CompareExchange(ref busyScan,1,0)!=0)return;
            int current=Interlocked.Increment(ref scanEpoch);
            lock(gate){scanAfter=J.Now+6500;devices.Clear();}
            ListDevices();
            ThreadPool.QueueUserWorkItem(delegate{
                try{
                    var interfaces=Lan.List();
                    System.Threading.Tasks.Parallel.ForEach(interfaces,new System.Threading.Tasks.ParallelOptions{ MaxDegreeOfParallelism=4 },net=>
                        net.Find((address,key,name)=>{
                            bool reconnect=false;
                            lock(gate){
                                if(stopped||current!=scanEpoch||active!=null||!enabled||devices.Count>=32)return;
                                if(Known&&key!=pin)return;
                                devices[address]=J.Obj("ip",address,"name",name,"pin",key);
                                reconnect=Known&&(address!=ip||J.Now>=tryAfter);
                            }
                            ListDevices();
                            if(reconnect)Connect(address,key,true);
                        },()=>stopped||active!=null||current!=scanEpoch||!enabled));
                }catch{}finally{Interlocked.Exchange(ref busyScan,0);ListDevices();}
            });
        }
        void ListDevices() {
            lock(gate)Emit(J.Obj("k","devices","scanning",busyScan>0,"devices",devices.Values.Select(d=>J.Obj("ip",J.Get(d,"ip"),"name",J.Get(d,"name"))).ToArray()));
        }
        public void Connect(string address,string advertised,bool auto=false) {
            lock(gate){
                if(stopped||active!=null||auto&&!enabled)return;
                if(Known&&advertised!=""&&advertised!=pin){Toast("Esse celular é diferente do aparelho vinculado.");return;}
                if(String.IsNullOrWhiteSpace(address)||address.Length>15){Toast("Informe o IPv4 que aparece no celular.");return;}
                enabled=true;failure="";tryAfter=J.Now+10000;
                var session=new Session(this,address,Known?pin:advertised,credential);
                active=session;State();ThreadPool.QueueUserWorkItem(delegate{session.Run();});
            }
        }
        public void Remember(Session session,string fingerprint,string token) {
            lock(gate){
                J.Check(active==session&&!stopped&&enabled&&J.Valid(fingerprint,64)&&J.Valid(token,64));
                if(pin==fingerprint&&ip==session.Host&&token==credential)return;
                vault.Save("vinculo",J.Obj("peer",session.Peer,"ip",session.Host,"token",token,"pin",fingerprint));
                credential=token;pin=fingerprint;ip=session.Host;peer=session.Peer;
            }
        }
        public void End(Session previous,string error) {
            lock(gate){
                if(active!=previous)return;
                FailPending();active=null;
                if(stopped)return;
                scanAfter=0;tryAfter=J.Now+5500;
                if(enabled)failure=error;
                State();
            }
        }
        void Disconnect(bool forget) {
            lock(gate){
                enabled=false;failure="";
                var old=active;if(old!=null)old.Shutdown();
                if(forget) {
                    vault.Save("vinculo",new Data());pin="";ip="";peer="";credential="";
                    FailPending();Erase();
                }
                devices.Clear();ListDevices();State();
            }
        }
        public void Emit(Data e){if(!stopped)notify(J.Print(e));}
        public void Toast(string text){Emit(J.Obj("k","toast","text",text));}
        public void State(){
            var s=active;
            string status=!enabled?"off":s==null?"idle":s.Connected?"online":s.Waiting?"pair":"connecting";
            Emit(J.Obj("k","state","state",status,"known",Known,"self",Name,"peer",s!=null&&s.Peer!=""?s.Peer:peer,
                "ip",s!=null?s.Host:ip,"addr",s!=null?s.Wire.Local:"","code",s!=null&&s.Waiting?s.Code:"",
                "mode",s!=null&&s.Direct?"Wi-Fi Direct":"Wi-Fi local","error",failure));
        }
        public void Sync(){
            Emit(J.Obj("k","prefs","color",J.Get(prefs,"color","light"),"accent",J.Get(prefs,"accent","silver"),"motion",J.Get(prefs,"motion","auto")));
            lock(book)Emit(J.Obj("k","sync","items",order.Select(key=>history[key]).ToArray()));
            State();ListDevices();
            if(restoreWarning){restoreWarning=false;Toast("Não consegui recuperar todos os dados locais deste usuário.");}
        }
        void MarkSave(){dirty=true;saveTimer.Change(300,Timeout.Infinite);}
        void SaveHistory() {
            lock(book){
                if(!dirty)return;
                try{
                    var entries=order.Select(key=>J.Obj("item",history[key],"path",Location(key))).ToArray();
                    vault.Save("conversa",J.Obj("items",entries));dirty=false;
                }catch{Toast("Não consegui guardar a conversa no PC.");}
            }
        }
        public bool Exists(string id){lock(book)return history.ContainsKey(id);}
        public string Location(string id){lock(book){string path;return locations.TryGetValue(id,out path)?path:null;}}
        public void Record(Data item,string location=null) {
            lock(book) {
                string id=J.Id(item);
                if(!history.ContainsKey(id))order.Add(id);
                history[id]=item;
                if(location!=null)locations[id]=location;
                while(order.Count>150) {
                    var key=order.FirstOrDefault(x=>!J.Busy(J.Get(history[x],"s")));
                    if(key==null)break;
                    order.Remove(key);history.Remove(key);locations.Remove(key);
                }
                Emit(J.Obj("k","item","item",item));MarkSave();
            }
        }
        public void Update(string id,string status,long count=-1,long rate=0,string sum=null,string location=null) {
            lock(book) {
                Data item;
                if(!history.TryGetValue(id,out item)||!J.Busy(J.Get(item,"s")))return;
                item["s"]=status;
                if(count>=0)item["loaded"]=count;
                item["rate"]=rate;
                if(sum!=null)item["sha"]=sum;
                if(location!=null){locations[id]=location;item["saved"]=Path.GetFileName(location);}
                Emit(J.Obj("k","item","item",item));
                if(!J.Busy(status))MarkSave();
            }
        }
        void FailPending(){
            lock(book){foreach(string key in order)Update(key,"failed");}
        }
        void Erase(){
            lock(book){
                foreach(string key in order.ToArray())if(!J.Busy(J.Get(history[key],"s"))) {
                    history.Remove(key);order.Remove(key);locations.Remove(key);
                }
                dirty=true;SaveHistory();
                Emit(J.Obj("k","sync","items",order.Select(key=>history[key]).ToArray()));
            }
        }
        public void Prepare(string[] paths,bool folder,Session intended) {
            if(intended==null||active!=intended||!intended.Connected){Toast("A conexão mudou. Selecione os arquivos novamente.");return;}
            if(paths.Length==0||paths.Length>40){Toast("Selecione de 1 a 40 itens.");return;}
            ThreadPool.QueueUserWorkItem(delegate{
                lock(preparation){
                    foreach(string path in paths){
                        if(stopped||active!=intended||!intended.Connected)break;
                        try {
                            if(folder)Toast("Preparando a pasta em ZIP…");
                            var item=folder?Files.Source.Folder(path,()=>!intended.Connected||stopped):Files.Source.Document(path);
                            intended.Enqueue(item);
                        }catch{Toast("Confira o acesso ao item local, o espaço disponível e o limite de 32 GB.");}
                    }
                }
            });
        }
        const int MediaLimit=2*1024*1024;
        internal static bool MediaHeader(byte[] bytes,bool voice){
            if(bytes==null||bytes.Length<32||bytes.Length>MediaLimit)return false;
            if(voice)return bytes[0]==0x1a&&bytes[1]==0x45&&bytes[2]==0xdf&&bytes[3]==0xa3;
            return bytes[0]==0xff&&bytes[1]==0xd8&&bytes[2]==0xff;
        }
        void Capture(Session intended,Data cmd){
            ThreadPool.QueueUserWorkItem(delegate{
                bool sent=false;
                try{
                    string type=J.Get(cmd,"type");bool voice=type=="voice";
                    J.Check(voice||type=="photo");
                    long seconds=J.Number(cmd,"seconds");
                    J.Check(!voice||seconds>=1&&seconds<=120);
                    byte[] bytes=Convert.FromBase64String(J.Need(cmd,"data",2800000));
                    J.Check(MediaHeader(bytes,voice));
                    string name=voice?"Synko-Voz-"+seconds+"s-"+J.Random(4)+".webm":"Synko-Foto-"+J.Random(4)+".jpg";
                    J.Check(intended!=null&&!stopped&&intended==active&&intended.Connected);
                    using(var output=new Files.Sink(name,bytes.Length)){
                        output.Write(bytes,bytes.Length);J.Check(intended==active&&intended.Connected);output.Publish();
                        J.Check(intended==active&&intended.Connected);
                        sent=intended.Enqueue(Files.Source.Document(output.Location));
                    }
                }catch{}
                Emit(J.Obj("k","captured","ok",sent));
            });
        }
        void Voice(string id){
            ThreadPool.QueueUserWorkItem(delegate{
                string data="",format="webm";
                try{
                    string path;long size;
                    lock(book){
                        var m=history[id];path=Location(id);
                        J.Check(path!=null&&J.Get(m,"kind")=="file"&&J.Get(m,"s")=="done");
                        string name=J.Get(m,"name");
                        if(Files.IphoneProfile&&name.EndsWith(".m4a",StringComparison.Ordinal))format="m4a";
                        J.Check(System.Text.RegularExpressions.Regex.IsMatch(name,@"\ASynko-Voz-[1-9][0-9]{0,2}s-[a-f0-9]{8}\."+format+@"\z"));
                        size=J.Number(m,"size");J.Check(size>=32&&size<=MediaLimit);
                    }
                    J.Check(Files.LocalPath(path)&&(File.GetAttributes(path)&FileAttributes.ReparsePoint)==0);
                    using(var input=new BinaryReader(new FileStream(path,FileMode.Open,FileAccess.Read,FileShare.Read))){
                        J.Check(input.BaseStream.Length==size);var bytes=input.ReadBytes((int)size);
                        J.Check(bytes.Length==size&&(format=="m4a"?System.Text.Encoding.ASCII.GetString(bytes,4,4)=="ftyp":MediaHeader(bytes,true)));
                        data=Convert.ToBase64String(bytes);
                    }
                }catch{}
                Emit(J.Obj("k","voice","id",id,"data",data,"format",format));
            });
        }
        public void Command(Data cmd){
            var s=active;string k=J.Need(cmd,"k",20);
            switch(k) {
                case "sync":Sync();break;
                case "scan":enabled=true;failure="";State();Scan();break;
                case "connect":{
                    string addr=J.Get(cmd,"ip").Trim(),key="";
                    lock(gate){Data d;if(devices.TryGetValue(addr,out d))key=J.Get(d,"pin");}
                    Connect(addr,key);break;
                }
                case "wake":enabled=true;failure="";State();if(Known&&ip!="")Connect(ip,"");else Scan();break;
                case "disconnect":Disconnect(false);break;
                case "forget":Disconnect(true);break;
                case "erase":Erase();break;
                case "capture":Capture(s,cmd);break;
                case "voice":Voice(J.Id(cmd));break;
                case "approve":case "reject":
                    if(s!=null&&s.Waiting&&s.Code==J.Get(cmd,"code"))s.Decide(k=="approve");break;
                case "pref":{
                    string setting=J.Get(cmd,"key"),value=J.Need(cmd,"value",15);
                    if(setting=="color"||setting=="motion"||setting=="accent"){prefs[setting]=value;vault.Save("preferencias",prefs);}
                    break;
                }
                case "image":{
                    string id=J.Id(cmd),path=Location(id);bool large=J.Bool(cmd,"large");
                    if(path!=null)ThreadPool.QueueUserWorkItem(delegate{
                        try{lock(rendering){
                            string data=Files.ImageData(path,large?1600:420);
                            if(Location(id)==path)Emit(J.Obj("k","image","id",id,"data",data,"large",large));
                        }}catch{}
                    });
                    break;
                }
                default:{
                    if(s==null||!s.Connected){Toast("Conecte o celular primeiro.");return;}
                    if(k=="text")s.Text(J.Need(cmd,"text",5000));
                    if(k=="sample")s.Enqueue(Files.Source.Test());
                    if(k=="pause"||k=="resume"||k=="cancel")s.Control(J.Id(cmd),k,true);
                    break;
                }
            }
        }
        public void Dispose(){
            lock(gate){
                stopped=true;enabled=false;pulse.Dispose();var session=active;if(session!=null)session.Shutdown();
                FailPending();SaveHistory();
            }
        }
    }
#endif
}
