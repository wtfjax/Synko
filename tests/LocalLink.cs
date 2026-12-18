using System;
using System.IO;
using System.Net;
using System.Net.Security;
using System.Net.Sockets;
using System.Security.Authentication;
using System.Security.Cryptography;
using System.Security.Cryptography.X509Certificates;
using System.Threading;
using System.Collections.Concurrent;
using Data = System.Collections.Generic.Dictionary<string,object>;

namespace Synko {
    // O teste usa apenas a interface local do computador e uma identidade descartável.
    // A rota e as pastas isoladas são definidas pela cópia que tests/local.ps1 compila.
    internal static class LocalLink {
        static readonly ConcurrentDictionary<string,Data> records=new ConcurrentDictionary<string,Data>();
        static readonly string token=J.Random(32);
        static int checks;
        static volatile Data lastMedia,voiceData;
        static void Check(bool ok,string step){
            if(!ok)throw new InvalidDataException("Falhou: "+step);
            ++checks;
        }
        static void Until(Func<bool> ready,string step){
            Check(SpinWait.SpinUntil(ready,5000),step);
        }
        static void Event(string str){
            var ev=J.Read(str);
            if(J.Get(ev,"k")=="captured")lastMedia=ev;
            if(J.Get(ev,"k")=="voice")voiceData=ev;
            if(J.Get(ev,"k")=="item"){
                var m=(Data)ev["item"];
                records[J.Id(m)]=m;
            }
        }
        static bool State(string id,string state){
            Data item;
            return records.TryGetValue(id,out item)&&J.Get(item,"s")==state;
        }
        static void Write(Stream stream,int count){
            var bytes=BitConverter.GetBytes(IPAddress.HostToNetworkOrder(count));stream.Write(bytes,0,4);
        }
        static void Send(Stream stream,Data data){
            var bytes=J.Utf8.GetBytes(J.Print(data));
            Write(stream,bytes.Length);stream.Write(bytes,0,bytes.Length);
        }
        static byte[] Bytes(Stream stream,int length){
            var b=new byte[length];int offset=0;
            while(offset<length){
                int count=stream.Read(b,offset,length-offset);
                if(count<=0)throw new EndOfStreamException();
                offset+=count;
            }
            return b;
        }
        static int Count(Stream stream){return IPAddress.NetworkToHostOrder(BitConverter.ToInt32(Bytes(stream,4),0));}
        static Data Expect(Stream stream,string kind){
            int count=Count(stream);Check(count>=2&&count<=Wire.Limit,"tamanho de pacote "+kind);
            var data=J.Read(J.Utf8.GetString(Bytes(stream,count)));
            Check(J.Get(data,"k")==kind,"esperado "+kind+" e recebido "+J.Get(data,"k"));
            return data;
        }
        static void Block(Stream stream,string id,byte[] bytes,int offset,int count){
            Write(stream,-count);stream.Write(J.Utf8.GetBytes(id),0,32);stream.Write(bytes,offset,count);
        }
        static void Pair(LinkClient client,Stream stream,string pin,bool first){
            Send(stream,J.Obj("k","hello","name","Aparelho de teste","direct",false,"v",1));
            var begin=Expect(stream,"begin");
            string challenge=J.Random(32);
            Send(stream,J.Obj("k","challenge","challenge",challenge));
            var proof=Expect(stream,"proof");string nonce=J.Get(proof,"nonce");
            string transcript="Synko-1|"+pin+"|"+nonce+"|"+challenge;
            Check(J.Hash(nonce)==J.Get(begin,"commit"),"desafio");
            Check(J.Get(proof,"proof")== (first?"":J.Proof(token,transcript)),"prova do vínculo");
            Send(stream,J.Obj("k","auth","pair",first));
            if(first){
                Until(()=>client.Active!=null&&client.Active.Waiting,"aguardando confirmação");
                Check(client.Active.Code==J.Digits(transcript),"os códigos precisam coincidir");
                client.Command(J.Obj("k","approve","code","invalido"));
                Check(!client.Active.Connected&&!client.Known,"não confirma outro código");
                client.Command(J.Obj("k","approve","code",J.Digits(transcript)));
            }
            Expect(stream,"confirm");
            Send(stream,J.Obj("k","ready","token",first?token:""));
            Expect(stream,"paired");
            Send(stream,J.Obj("k","online"));
            Until(()=>client.Active!=null&&client.Active.Connected&&client.Known,"vínculo gravado");
        }
        static void Messages(LinkClient client,Stream stream) {
            var value="Olá, ação, coração 🚲\n<conteúdo> & café";
            client.Command(J.Obj("k","text","text",value));
            var packet=Expect(stream,"text");var id=J.Id(packet);
            Check(J.Get(packet,"text")==value&&State(id,"waiting"),"texto enviado aguarda confirmação");
            Send(stream,J.Obj("k","ack","id",id));
            Until(()=>State(id,"done"),"recebimento confirmado");
            var reply=J.Random(16);
            Send(stream,J.Obj("k","text","id",reply,"text",value));
            Check(J.Id(Expect(stream,"ack"))==reply&&State(reply,"done")&&J.Get(records[reply],"name")==value,"resposta e acentos");
            Send(stream,J.Obj("k","ping"));Expect(stream,"pong");
        }
        static string Offer(Stream stream,int size){
            var id=J.Random(16);
            Send(stream,J.Obj("k","offer","id",id,"size",size,"name","Exemplo.bin"));
            Check(J.Id(Expect(stream,"go"))==id,"arquivo aceito");
            return id;
        }
        static void SendFromPhone(LinkClient app,Stream stream,byte[] bytes,string mode) {
            var id=Offer(stream,bytes.Length);
            int offset=0;
            while(offset<bytes.Length){
                int amount=Math.Min(64231,bytes.Length-offset);
                Block(stream,id,bytes,offset,amount);offset+=amount;
                if(mode=="cancel"){
                    app.Command(J.Obj("k","cancel","id",id));
                    Check(J.Id(Expect(stream,"cancel"))==id&&State(id,"cancelled")&&app.Location(id)==null,"cancelamento");
                    return;
                }
                if(mode=="drop")return;
            }
            var sum=J.Hash(bytes);
            Send(stream,J.Obj("k","end","id",id,"sha",mode=="invalid"?J.Hash("outro conteúdo"):sum));
            if(mode=="invalid"){
                Check(J.Id(Expect(stream,"cancel"))==id&&State(id,"failed")&&app.Location(id)==null,"descartar arquivo divergente");
            }else{
                var result=Expect(stream,"done");
                Check(J.Get(result,"sha")==sum&&State(id,"done")&&J.Hash(File.ReadAllBytes(app.Location(id)))==sum,"arquivo gravado e confirmado");
            }
        }
        static void SendFromPc(LinkClient app,Stream stream,byte[] bytes) {
            var file=Path.Combine(Files.Root,"Origem.bin");
            File.WriteAllBytes(file,bytes);
            app.Prepare(new[]{file},false,app.Active);
            var offer=Expect(stream,"offer");var id=J.Id(offer);
            Check(J.Number(offer,"size")==bytes.Length&&J.Get(offer,"name")=="Origem.bin","metadados");
            Send(stream,J.Obj("k","pause","id",id));
            Until(()=>State(id,"paused"),"pausar pelo celular");
            Send(stream,J.Obj("k","go","id",id));
            app.Command(J.Obj("k","resume","id",id));
            bool resumed=false;
            using(var received=new MemoryStream()){
                for(;;){
                    int n=Count(stream);
                    if(n>0) {
                        var obj=J.Read(J.Utf8.GetString(Bytes(stream,n)));
                        if(J.Get(obj,"k")=="resume"){resumed=true;continue;}
                        Check(J.Get(obj,"k")=="end"&&J.Id(obj)==id&&J.Get(obj,"sha")==J.Hash(bytes),"resumo do remetente");
                        break;
                    }
                    J.Check(n<0&&n>=-Wire.BlockSize&&J.Utf8.GetString(Bytes(stream,32))==id);
                    received.Write(Bytes(stream,-n),0,-n);
                }
                if(!resumed)Check(J.Id(Expect(stream,"resume"))==id,"retomar pelo computador");
                Check(J.Hash(received.ToArray())==J.Hash(bytes),"conteúdo do PC");
                Send(stream,J.Obj("k","done","id",id,"sha",J.Hash(received.ToArray())));
            }
            Until(()=>State(id,"done"),"arquivo enviado e conferido");
        }
        // Blocos de teste sem imagens nem voz de pessoas. Confere o transporte e a leitura, não o codec.
        static void Captures(LinkClient app,Stream stream,bool audio) {
            byte[] bytes=new byte[94041];new Random(4523).NextBytes(bytes);
            string kind=audio?"voice":"photo";
            var header=audio?new byte[]{26,69,223,163}:new byte[]{255,216,255};
            Array.Copy(header,bytes,header.Length);
            var b64=Convert.ToBase64String(bytes);
            lastMedia=null;
            app.Command(J.Obj("k","capture","type",kind,"seconds",audio?10:0,"data",b64));
            Until(()=>lastMedia!=null,"preparar mídia");
            Check(J.Bool(lastMedia,"ok"),"mídia pronta");
            var offer=Expect(stream,"offer");string id=J.Id(offer),name=J.Get(offer,"name");
            Check(J.Number(offer,"size")==bytes.Length&&name.StartsWith(audio?"Synko-Voz-10s-":"Synko-Foto-"),"nome e tamanho");
            Send(stream,J.Obj("k","go","id",id));
            using(var received=new MemoryStream()){
                while(received.Length<bytes.Length){
                    int n=Count(stream);
                    Check(n<0&&n>=-Wire.BlockSize&&J.Utf8.GetString(Bytes(stream,32))==id,"bloco de captura");
                    received.Write(Bytes(stream,-n),0,-n);
                }
                var end=Expect(stream,"end");var sha=J.Hash(bytes);
                Check(J.Id(end)==id&&J.Get(end,"sha")==sha&&J.Hash(received.ToArray())==sha,"integridade da captura");
                Send(stream,J.Obj("k","done","id",id,"sha",sha));
            }
            Until(()=>State(id,"done"),"confirmar mídia");
            voiceData=null;app.Command(J.Obj("k","voice","id",id));
            Until(()=>voiceData!=null,"ler áudio sob pedido");
            Check(J.Get(voiceData,"data")== (audio?b64:""),"leitura restrita à mensagem de voz");
            lastMedia=null;
            app.Command(J.Obj("k","capture","type",kind,"seconds",audio?121:0,"data",audio?b64:"abcd"));
            Until(()=>lastMedia!=null,"recusar captura");
            Check(!J.Bool(lastMedia,"ok"),"limites de tipo e tempo");
        }
        static void SessionTest(X509Certificate2 certificate,int number) {
            var listen=new TcpListener(IPAddress.Loopback,0);listen.Start();
            try{
                TestPort.Value=((IPEndPoint)listen.LocalEndpoint).Port;
                using(var app=new LinkClient(Event,Files.Root)){
                    Check(app.Known==(number!=0),"recuperar vínculo");
                    app.Connect("127.0.0.1","");
                    Until(()=>listen.Pending(),"conexão ao servidor local");
                    using(var socket=listen.AcceptTcpClient())
                    using(var stream=new SslStream(socket.GetStream(),false)){
                        socket.NoDelay=true;stream.ReadTimeout=6000;stream.WriteTimeout=6000;
                        try{stream.AuthenticateAsServer(certificate,false,SslProtocols.Tls12,false);}
                        catch(Exception){if(number!=2)throw;}
                        if(number==2){
                            Until(()=>app.Active==null,"outra identidade não pode entrar");
                            Check(app.Known,"mantém o vínculo original");return;
                        }
                        Pair(app,stream,J.Hash(certificate.RawData),number==0);
                        Messages(app,stream);
                        if(number==0){
                            Captures(app,stream,true);Captures(app,stream,false);
                            var bytes=new byte[2*1024*1024+77];new Random(84).NextBytes(bytes);
                            SendFromPhone(app,stream,bytes,"ok");
                            SendFromPhone(app,stream,new byte[0],"ok");
                            SendFromPhone(app,stream,bytes,"invalid");
                            SendFromPhone(app,stream,bytes,"cancel");
                            SendFromPc(app,stream,bytes);
                            SendFromPhone(app,stream,bytes,"drop");
                        }
                    }
                    Until(()=>app.Active==null,"detectar o fechamento e limpar");
                    Check(Directory.GetFiles(Files.Inbox,"*.part").Length==0,"nenhum item parcial");
                }
            }finally{listen.Stop();}
        }
        static X509Certificate2 Issue(RSA rsa){
            var req=new CertificateRequest("CN=synko.local",rsa,HashAlgorithmName.SHA256,RSASignaturePadding.Pkcs1);
            using(var temporary=req.CreateSelfSigned(DateTimeOffset.UtcNow.AddDays(-1),DateTimeOffset.UtcNow.AddDays(1))){
                // O Schannel do .NET Framework precisa de um contêiner de chave temporário.
                var bytes=temporary.Export(X509ContentType.Pfx);
                try{return new X509Certificate2(bytes);}
                finally{Array.Clear(bytes,0,bytes.Length);}
            }
        }
        public static int Main(){
            try{return Verify();}
            catch(Exception error){Console.Error.WriteLine(error);return 1;}
        }
        static int Verify(){
            Check(Files.Root==Environment.GetEnvironmentVariable("SYNKO_TEST_DIR")&&Path.GetFileName(Files.Root).StartsWith("qa-")&&
                Files.Inbox==Path.Combine(Files.Root,"Recebidos"),"isolamento");
            using(var key=new RSACng(2048))
            using(var certificate=Issue(key)){
                SessionTest(certificate,0);
                SessionTest(certificate,1);
                using(var other=new RSACng(2048))
                using(var second=Issue(other))SessionTest(second,2);
                SessionTest(certificate,3);
            }
            Console.WriteLine("OK: "+checks+" verificações de sessão TLS local com par de teste. Mensagens, mídia, arquivos, pausa, cancelamento, divergência, queda e reconexão.");
            return 0;
        }
    }
    internal static class TestPort {public static int Value;}
}
