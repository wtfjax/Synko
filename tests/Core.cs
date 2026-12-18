using System;
using System.IO;
using System.IO.Compression;
using System.Linq;
using System.Text;
using System.Threading;

namespace Synko {
    // O script compila uma cópia dos fontes com pastas exclusivas para os testes.
    internal class CoreTest {
        static int checks;
        static void Check(bool ok,string cause) {
            if(!ok)throw new Exception("Falhou: "+cause);
            ++checks;
        }
        static void Invalid(Action action,string cause) {
            try{action();}catch(InvalidDataException){++checks;return;}
            throw new Exception("Aceitou entrada inválida: "+cause);
        }
        public static int Main() {
            try{return Verify();}
            catch(Exception error){Console.Error.WriteLine(error);return 1;}
        }
        static int Verify(){
            var root=Environment.GetEnvironmentVariable("SYNKO_TEST_DIR");
            Check(!String.IsNullOrEmpty(root)&&Path.GetFullPath(root)==Files.Root&&Path.GetFileName(root).StartsWith("qa-"),"isolamento");
            Check(Files.Inbox==Path.Combine(root,"Recebidos"),"pasta de saída");
            Check(Directory.Exists(root)&&!Directory.EnumerateFiles(root).Any(),"diretório de teste");
            Check(Lan.Route("127.0.0.1")==null&&Lan.Route("8.8.8.8")==null&&Lan.Route("teste.invalid")==null,"bloqueio de destinos externos");
            Check(Wire.MaxSize==34359738368L&&Wire.BlockSize==65536,"constantes");
            var json=J.Obj("k","offer","name","música 🔊.flac","size",Wire.MaxSize,"id",J.Random(16));
            var read=J.Read(J.Print(json));
            Check(J.Number(read,"size")==Wire.MaxSize&&J.Id(read)==J.Id(json)&&J.Need(read,"name",155)=="música 🔊.flac","JSON, Unicode e tamanho de 64 bits");
            Invalid(()=>J.Id(J.Obj("id","abc")),"id curto");
            Invalid(()=>J.Number(J.Obj("size","10"),"size"),"tamanho como texto");
            Invalid(()=>J.Need(read,"name",2),"nome muito longo");
            Check(J.Hash("abc")=="ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad","SHA-256");
            Check(J.Proof("key","The quick brown fox jumps over the lazy dog")=="f7bc83f430538424b13298e6aa6fb143ef4d59a14946175997479dbc2d1a3cd8","HMAC");
            Check(J.Digits("abc")==(0xba7816bfU%100000000U).ToString("D8",System.Globalization.CultureInfo.InvariantCulture),"comparação com zeros iniciais");
            foreach(var name in new[]{"..\\pasta/foto.jpg","nul.txt",".","CON","áudio:2.mp3","f\u202eile.exe","..","COM1.doc"," nota.  ","a\u0000b",String.Concat(Enumerable.Repeat("📷",120))+".png"}){
                var cleaned=Files.Clean(name);
                Check(cleaned.Length<=155&&cleaned.Length>0&&J.Utf8.GetByteCount(cleaned)<=195&&cleaned==Path.GetFileName(cleaned)&&
                    cleaned.IndexOfAny(Path.GetInvalidFileNameChars())<0&&!cleaned.StartsWith(".")&&!cleaned.EndsWith(".")&&cleaned==cleaned.Trim(),"nome local");
            }
            Check(Files.Clean("NUL.txt")=="_NUL.txt"&&Files.Clean("Lpt1")=="_Lpt1","nomes reservados");
            var example=Files.Source.Test();
            using(var src=example.Open())Check(src.Length==example.Size&&src.Length>100&&example.PublicLocation==null,"exemplo gerado");
            var bytes=new byte[Wire.BlockSize*5+23];
            new Random(42).NextBytes(bytes);
            string first;
            using(var dst=new Files.Sink("ação.bin",bytes.Length)){
                dst.Write(bytes,bytes.Length);dst.Publish();first=dst.Location;
                Check(File.ReadAllBytes(first).SequenceEqual(bytes),"publicação integral");
            }
            using(var dst=new Files.Sink("ação.bin",0)){
                dst.Publish();
                Check(dst.Location!=first&&new FileInfo(dst.Location).Length==0&&File.ReadAllBytes(first).SequenceEqual(bytes),"colisão sem sobrescrever e arquivo vazio");
            }
            using(var dst=new Files.Sink("parcial.dat",bytes.Length))dst.Write(bytes,30);
            Check(Directory.GetFiles(Files.Inbox).Length==2,"cancelamento limpa o temporário");
            Invalid(()=>new Files.Sink("invalido",Wire.MaxSize+1),"acima do limite");
            Invalid(()=>new Files.Sink("invalido",-1),"tamanho negativo");
            var dir=Path.Combine(root,"Família");
            Directory.CreateDirectory(Path.Combine(dir,"Nível 1","Vazia"));
            File.WriteAllBytes(Path.Combine(dir,"Nível 1","dado.bin"),bytes);
            File.WriteAllText(Path.Combine(dir,"olá.txt"),"café",J.Utf8);
            string temp;
            using(var item=Files.Source.Folder(dir,()=>false)){
                temp=item.Location;
                Check(item.PublicLocation==null&&item.Name=="Família.zip","ZIP temporário");
                using(var content=item.Open())
                using(var zip=new ZipArchive(content,ZipArchiveMode.Read)){
                    Check(zip.GetEntry("Nível 1/Vazia/")!=null&&zip.GetEntry("olá.txt")!=null,"acentos e pasta vazia");
                    using(var source=zip.GetEntry("Nível 1/dado.bin").Open())
                    using(var actual=new MemoryStream()){
                        source.CopyTo(actual);
                        Check(actual.ToArray().SequenceEqual(bytes),"conteúdo ZIP");
                    }
                }
            }
            Check(!File.Exists(temp),"limpeza ZIP");
            Invalid(()=>Files.Source.Folder(dir,()=>true),"interromper criação de ZIP");
            Check(!Directory.EnumerateFiles(Files.Cache).Any(),"sem ZIP parcial");
            var vault=new Vault(root);
            vault.Save("teste",J.Obj("value","quatro"));
            vault.Save("teste",J.Obj("value","cinco"));
            Check(J.Get(vault.Load("teste"),"value")=="cinco","substituição de registro local");
            Check(!Encoding.UTF8.GetString(File.ReadAllBytes(Path.Combine(root,"teste.dat"))).Contains("cinco"),"registro protegido");
            using(var c=new LinkClient(s=>{},root)){
                for(int i=0;i<155;i++)c.Record(J.Obj("id",i.ToString("x32"),"kind","text","name","teste","s","done"));
                c.Record(J.Obj("id",155.ToString("x32"),"kind","file","name","pendente","s","running"));
                Check(!c.Exists(5.ToString("x32"))&&c.Exists(6.ToString("x32")),"limite de histórico");
            }
            string history="";
            using(var reopened=new LinkClient(s=>{if(J.Get(J.Read(s),"k")=="sync")history=s;},root)){
                reopened.Sync();
                Check(history.Contains("failed")&&!history.Contains("running"),"recuperação depois de fechar");
            }
            Console.WriteLine("OK: "+checks+" verificações do núcleo Windows e dos arquivos em pastas de teste.");
            return 0;
        }
    }
}
