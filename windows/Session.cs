using System;
using System.IO;
using System.Collections.Concurrent;
using System.Diagnostics;
using System.Net.Sockets;
using System.Security.Authentication;
using System.Security.Cryptography;
using System.Text;
using System.Threading;
using Data = System.Collections.Generic.Dictionary<string, object>;

namespace Synko {
    internal sealed class Session {
        readonly LinkClient app;
        readonly string token;
        readonly ManualResetEventSlim consent=new ManualResetEventSlim();
        readonly BlockingCollection<Data> controls=new BlockingCollection<Data>(256);
        readonly BlockingCollection<Job> queue=new BlockingCollection<Job>(48);
        readonly ConcurrentDictionary<string,Job> jobs=new ConcurrentDictionary<string,Job>();
        readonly ConcurrentDictionary<string,byte> messages=new ConcurrentDictionary<string,byte>();
        readonly Stopwatch elapsed=Stopwatch.StartNew();
        long lastRead,lastPing;
        volatile Job incoming;
        volatile bool accepted,closed;
        public volatile bool Connected,Waiting,Direct;
        public volatile string Code="",Peer="";
        public readonly Wire Wire;
        public readonly string Host;
        public Session(LinkClient owner,string ip,string pin,string credential) {
            app=owner;Host=ip;Wire=new Wire(ip,pin);token=credential;
        }
        public void Decide(bool ok) {accepted=ok;consent.Set();if(!ok)Shutdown();}
        void Handshake() {
            Wire.Connect();
            var hello=Wire.Expect("hello");J.Check(J.Number(hello,"v")==1);
            Peer=J.Label(J.Need(hello,"name",48));Direct=J.Bool(hello,"direct");
            string nonce=J.Random(32);
            Wire.Send(J.Obj("k","begin","v",1,"name",LinkClient.Name,"commit",J.Hash(nonce)));
            var challenge=J.Need(Wire.Expect("challenge"),"challenge",64);J.Check(J.Valid(challenge,64));
            string transcript="Synko-1|"+Wire.Pin+"|"+nonce+"|"+challenge;
            Wire.Send(J.Obj("k","proof","nonce",nonce,"proof",token==""?"":J.Proof(token,transcript)));
            var auth=Wire.Expect("auth");
            bool needsPair=J.Bool(auth,"pair");
            if(needsPair){
                Code=J.Digits(transcript);Waiting=true;app.State();
                if(!consent.Wait(88000)||!accepted||closed)throw new TimeoutException();
            }else J.Check(J.Valid(token,64));
            Wire.TimeoutMs(90000);
            Wire.Send(J.Obj("k","confirm"));
            var response=Wire.Expect("ready");
            string current=needsPair?J.Need(response,"token",64):token;J.Check(J.Valid(current,64));
            Wire.TimeoutMs(12000);
            Wire.Send(J.Obj("k","paired"));
            Wire.Expect("online");
            J.Check(!closed&&app.Active==this);
            app.Remember(this,Wire.Pin,current);
            Wire.TimeoutMs(41000);
            Interlocked.Exchange(ref lastRead,elapsed.ElapsedMilliseconds);
            Interlocked.Exchange(ref lastPing,elapsed.ElapsedMilliseconds);
            Connected=true;Waiting=false;app.State();
        }
        public void Run(){
            string error="";
            try{
                Handshake();
                ThreadStart commands=delegate{
                    try{foreach(var packet in controls.GetConsumingEnumerable()){if(closed)break;Wire.Send(packet);}}
                    catch{Shutdown();}
                };
                ThreadStart files=delegate{
                    try{foreach(var j in queue.GetConsumingEnumerable()){if(closed)break;j.SendFile();}}
                    catch{Shutdown();}
                };
                new Thread(commands){IsBackground=true,Name="Synko • Controle"}.Start();
                new Thread(files){IsBackground=true,Name="Synko • Arquivos"}.Start();
                var block=new byte[Wire.BlockSize];var key=new byte[32];
                while(!closed){
                    int length=Wire.Count();
                    if(length<0) {
                        J.Check(length>=-Wire.BlockSize);
                        Wire.Bytes(key,32);Wire.Bytes(block,-length);
                        string id=Encoding.ASCII.GetString(key);Job job=incoming;
                        if(job!=null&&job.Id==id) {
                            try{job.Receive(block,-length);}
                            catch{job.Fail("failed");Send(J.Obj("k","cancel","id",id));}
                        }
                    }else Handle(Wire.Packet(length));
                    Interlocked.Exchange(ref lastRead,elapsed.ElapsedMilliseconds);
                }
            }catch(Exception e){
                if(!closed) {
                    if(Connected)error="A conexão caiu. Vou procurar o celular novamente.";
                    else if(Wire.Mismatch)error="A identidade do celular mudou. Confira o aparelho antes de refazer o vínculo.";
                    else if(e is InvalidOperationException&&e.Message.Length<170&&e.Message.StartsWith("Use o IPv4"))error=e.Message;
                    else if(e is InvalidOperationException&&(e.Message.StartsWith("O celular")||e.Message.StartsWith("Abra o Synko")))error=e.Message;
                    else if(Waiting)error="O vínculo não foi confirmado nos dois aparelhos. Tente outra vez.";
                    else if(e is AuthenticationException)error="Não consegui verificar a identidade do Synko. Confira a data e a hora dos aparelhos.";
                    else if(e is CryptographicException||e is UnauthorizedAccessException)error="Não consegui salvar o vínculo no Windows.";
                    else error="O celular não respondeu. Abra o Synko nele e confira o Wi-Fi e o endereço.";
                }
            }finally{
                Shutdown();Waiting=false;foreach(var job in jobs.Values)job.Fail("failed");
                app.End(this,error);
            }
        }
        public void Shutdown(){
            closed=true;Connected=false;consent.Set();
            controls.CompleteAdding();queue.CompleteAdding();
            Wire.Dispose();
        }
        public void Beat(){
            long now=elapsed.ElapsedMilliseconds;
            if(!Connected){if(now>110000)Shutdown();return;}
            if(now-Interlocked.Read(ref lastRead)>47000){Shutdown();return;}
            if(now-Interlocked.Read(ref lastPing)>9500){
                Interlocked.Exchange(ref lastPing,now);Send(J.Obj("k","ping"));
            }
        }
        void Send(Data packet) {
            if(closed||!Connected)return;
            try{if(!controls.TryAdd(packet))Shutdown();}catch(InvalidOperationException){}
        }
        public void Text(string message) {
            string value=message.Trim();
            if(value.Length==0||value.Length>5000||!Connected)return;
            string id=J.Random(16);messages.TryAdd(id,0);
            app.Record(J.Obj("id",id,"kind","text","name",value,"out",true,"at",J.Now,"s","waiting"));
            Send(J.Obj("k","text","id",id,"text",value));
        }
        public bool Enqueue(Files.Source source) {
            if(!Connected||closed||jobs.Count>=48){source.Dispose();app.Toast("A fila está cheia ou o celular está desconectado.");return false;}
            var job=new Job(this,J.Random(16),source.Name,source.Size,source);
            jobs.TryAdd(job.Id,job);job.Create();
            try{if(queue.TryAdd(job))return true;}catch(InvalidOperationException){}
            job.Fail("failed");return false;
        }
        void Handle(Data packet){
            string k=J.Need(packet,"k",16);
            if(k=="ping"){Send(J.Obj("k","pong"));return;}
            if(k=="pong")return;
            string id=J.Id(packet);Job work;jobs.TryGetValue(id,out work);
            switch(k) {
                case "text":{
                    string value=J.Need(packet,"text",5000);
                    J.Check(value.Trim().Length>0&&!app.Exists(id));
                    app.Record(J.Obj("id",id,"kind","text","name",value,"out",false,"at",J.Now,"s","done"));
                    Send(J.Obj("k","ack","id",id));break;
                }
                case "ack":{
                    byte ack;
                    if(messages.TryRemove(id,out ack))app.Update(id,"done");break;
                }
                case "offer":{
                    long size=J.Number(packet,"size");J.Check(size>=0&&size<=Wire.MaxSize&&!app.Exists(id)&&work==null);
                    if(incoming!=null){Send(J.Obj("k","cancel","id",id));break;}
                    var name=Files.Clean(J.Need(packet,"name",256));
                    var job=new Job(this,id,name,size,null);
                    try{
                        job.Sink=new Files.Sink(name,size);
                        jobs.TryAdd(id,job);job.Create();incoming=job;
                        Send(J.Obj("k","go","id",id));
                    }catch{
                        job.Fail("failed");app.Toast("Não consegui salvar o arquivo em Downloads\\Synko. Confira o espaço livre.");
                        Send(J.Obj("k","cancel","id",id));
                    }
                    break;
                }
                case "go":if(work!=null&&work.Out)work.Ready.Set();break;
                case "end":if(work!=null&&!work.Out)work.Finish(J.Need(packet,"sha",64));break;
                case "done":if(work!=null&&work.Out)work.Accept(J.Need(packet,"sha",64));break;
                case "cancel":case "pause":case "resume":Control(id,k,false);break;
                default:throw new InvalidDataException();
            }
        }
        public void Control(string id,string k,bool local){
            Job job;if(!jobs.TryGetValue(id,out job))return;
            if(k=="cancel")job.Fail("cancelled");else job.Pause(k=="pause");
            if(local)Send(J.Obj("k",k,"id",id));
        }
        sealed class Job {
            readonly Session channel;
            readonly LinkClient app;
            readonly Files.Source source;
            readonly string name;
            readonly long size;
            readonly ManualResetEventSlim finished=new ManualResetEventSlim();
            readonly object gate=new object();
            readonly SHA256 hash=SHA256.Create();
            volatile string expected="";
            volatile bool paused,closed;
            long count,previous,previousTime;
            public readonly string Id;
            public readonly bool Out;
            public readonly ManualResetEventSlim Ready=new ManualResetEventSlim();
            public Files.Sink Sink;
            public Job(Session peer,string id,string filename,long length,Files.Source src){
                channel=peer;app=peer.app;Id=id;name=filename;size=length;source=src;Out=src!=null;previousTime=peer.elapsed.ElapsedMilliseconds;
            }
            public void Create(){
                app.Record(J.Obj("id",Id,"kind","file","name",name,"size",size,"out",Out,"loaded",0,"at",J.Now,"s",Out?"queued":"running"),Out?source.PublicLocation:null);
            }
            public void Pause(bool hold) {
                lock(gate){
                    if(closed)return;
                    paused=hold;previous=count;previousTime=channel.elapsed.ElapsedMilliseconds;
                    app.Update(Id,hold?"paused":"running",count);Monitor.PulseAll(gate);
                }
            }
            void CanSend(){
                lock(gate){
                    while(paused&&!closed&&channel.Connected)Monitor.Wait(gate,900);
                    J.Check(!closed&&channel.Connected&&!channel.closed);
                }
            }
            void Progress(){
                long now=channel.elapsed.ElapsedMilliseconds,delta=now-previousTime;
                if(delta>=225||count==size){
                    app.Update(Id,paused?"paused":"running",count,1000L*(count-previous)/Math.Max(1L,delta));
                    previous=count;previousTime=now;
                }
            }
            string Sum(){hash.TransformFinalBlock(new byte[0],0,0);return J.Hex(hash.Hash);}
            public void SendFile(){
                try{
                    CanSend();
                    channel.Wire.Send(J.Obj("k","offer","id",Id,"name",name,"size",size));
                    J.Check(Ready.Wait(28000));CanSend();app.Update(Id,"running",0);
                    previousTime=channel.elapsed.ElapsedMilliseconds;
                    using(var file=source.Open()) {
                        byte[] bytes=new byte[Wire.BlockSize];int n;
                        while((n=file.Read(bytes,0,bytes.Length))!=0){
                            CanSend();J.Check(count+n<=size);
                            channel.Wire.Block(Id,bytes,n);
                            lock(gate){
                                if(closed)return;
                                hash.TransformBlock(bytes,0,n,null,0);count+=n;Progress();
                            }
                        }
                    }
                    J.Check(count==size);CanSend();
                    lock(gate){J.Check(!closed);expected=Sum();}
                    channel.Wire.Send(J.Obj("k","end","id",Id,"sha",expected));
                    J.Check(finished.Wait(55000));
                }catch{
                    if(!closed){Fail("failed");channel.Send(J.Obj("k","cancel","id",Id));}
                }finally{source.Dispose();}
            }
            public void Receive(byte[] bytes,int n) {
                lock(gate){
                    if(closed)return;
                    J.Check(count+n<=size);Sink.Write(bytes,n);hash.TransformBlock(bytes,0,n,null,0);count+=n;Progress();
                }
            }
            public void Finish(string remote) {
                lock(gate){
                    if(closed)return;
                    try{
                        string sum=Sum();J.Check(size==count&&remote==sum);
                        Sink.Publish();Close();app.Update(Id,"done",size,0,sum,Sink.Location);
                        channel.Send(J.Obj("k","done","id",Id,"sha",sum));
                    }catch{Fail("failed");channel.Send(J.Obj("k","cancel","id",Id));}
                }
            }
            public void Accept(string remote) {
                lock(gate){
                    if(closed)return;
                    if(expected!=""&&remote==expected){Close();app.Update(Id,"done",size,0,expected);}
                    else Fail("failed");
                }
            }
            void Close(){
                closed=true;Ready.Set();finished.Set();Monitor.PulseAll(gate);hash.Dispose();
                Job removed;channel.jobs.TryRemove(Id,out removed);
                if(channel.incoming==this)channel.incoming=null;
            }
            public void Fail(string status){
                lock(gate){
                    if(closed)return;
                    Close();
                    if(Sink!=null)Sink.Dispose();
                    if(source!=null)source.Dispose();
                    app.Update(Id,status,count);
                }
            }
        }
    }
}
