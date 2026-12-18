using System;
using System.Collections.Generic;
using System.Globalization;
using System.IO;
using System.Net;
using System.Net.NetworkInformation;
using System.Net.Security;
using System.Net.Sockets;
using System.Security.Authentication;
using System.Security.Cryptography;
using System.Security.Cryptography.X509Certificates;
using System.Text;
using System.Text.RegularExpressions;
using System.Web.Script.Serialization;
using Data = System.Collections.Generic.Dictionary<string, object>;

namespace Synko {
    internal static class J {
        public static Data Obj(params object[] pairs) {
            var result = new Data(StringComparer.Ordinal);
            for(int i=0;i<pairs.Length;i+=2) result.Add((string)pairs[i],pairs[i+1]);
            return result;
        }
        static JavaScriptSerializer Json() { return new JavaScriptSerializer { MaxJsonLength=12*1024*1024,RecursionLimit=16 }; }
        public static string Print(object obj) { return Json().Serialize(obj); }
        public static Data Read(string text) {
            var value=Json().DeserializeObject(text) as Data;
            Check(value!=null);return value;
        }
        public static void Check(bool success) { if(!success)throw new InvalidDataException("Dados inválidos na conexão."); }
        public static string Get(Data data,string name,string fallback="") {
            object found;
            return data.TryGetValue(name,out found)&&found is string?(string)found:fallback;
        }
        public static string Need(Data data,string name,int length) {
            var value=Get(data,name,null);Check(value!=null&&value.Length<=length);return value;
        }
        public static long Number(Data data,string name) {
            object found;
            Check(data.TryGetValue(name,out found)&&(found is int||found is long));return Convert.ToInt64(found);
        }
        public static bool Bool(Data data,string name) {
            object found;return data.TryGetValue(name,out found)&&found is bool&&(bool)found;
        }
        public static string Id(Data data) { var id=Need(data,"id",32);Check(Valid(id,32));return id; }
        public static bool Valid(string hex,int len) {return hex!=null&&hex.Length==len&&Regex.IsMatch(hex,@"\A[0-9a-f]+\z");}
        public static bool Busy(string status) {return status=="queued"||status=="running"||status=="paused"||status=="waiting";}
        public static string Label(string input) {
            string name=Regex.Replace(input,@"[^\p{L}\p{Nd} _.-]","").Trim();
            return name.Length==0?"Android":name.Substring(0,Math.Min(44,name.Length));
        }
        public static long Now {get{return (DateTime.UtcNow.Ticks-621355968000000000L)/10000L;}}
        public static readonly Encoding Utf8=new UTF8Encoding(false,true);
        public static string Hex(byte[] bytes) {return BitConverter.ToString(bytes).Replace("-","").ToLowerInvariant();}
        public static string Random(int length) {
            byte[] data=new byte[length];using(var rng=RandomNumberGenerator.Create())rng.GetBytes(data);return Hex(data);
        }
        public static string Hash(byte[] bytes) {using(var h=SHA256.Create())return Hex(h.ComputeHash(bytes));}
        public static string Hash(string s) {return Hash(Utf8.GetBytes(s));}
        public static string Proof(string key,string text) {
            using(var h=new HMACSHA256(Utf8.GetBytes(key)))return Hex(h.ComputeHash(Utf8.GetBytes(text)));
        }
        public static string Digits(string transcript) {
            return (UInt32.Parse(Hash(transcript).Substring(0,8),NumberStyles.HexNumber,CultureInfo.InvariantCulture)%100000000U).ToString("D8",CultureInfo.InvariantCulture);
        }
    }

    internal sealed class Lan {
        public IPAddress Address,Broadcast;
        byte[] mask;
        public static bool Private(IPAddress ip) {
            if(ip==null||ip.AddressFamily!=AddressFamily.InterNetwork)return false;
            var a=ip.GetAddressBytes();
            return a[0]==10||(a[0]==172&&a[1]>=16&&a[1]<=31)||(a[0]==192&&a[1]==168)||(a[0]==169&&a[1]==254);
        }
        public static List<Lan> List() {
            var result=new List<Lan>();
            foreach(var nic in NetworkInterface.GetAllNetworkInterfaces()) {
                if(nic.OperationalStatus!=OperationalStatus.Up)continue;
                switch(nic.NetworkInterfaceType) {
                    case NetworkInterfaceType.Wireless80211:
                    case NetworkInterfaceType.Ethernet:
                    case NetworkInterfaceType.GigabitEthernet:
                    case NetworkInterfaceType.FastEthernetT:break;
                    default:continue;
                }
                try {
                    foreach(var a in nic.GetIPProperties().UnicastAddresses) {
                        if(!Private(a.Address)||a.IPv4Mask==null)continue;
                        var bits=a.IPv4Mask.GetAddressBytes();
                        if(bits.Length!=4||bits[0]==0)continue;
                        var broadcast=a.Address.GetAddressBytes();
                        for(int index=0;index<4;index++)broadcast[index]|=(byte)~bits[index];
                        result.Add(new Lan{Address=a.Address,Broadcast=new IPAddress(broadcast),mask=bits});
                    }
                }catch(NetworkInformationException){}
            }
            return result;
        }
        public bool Includes(IPAddress peer) {
            if(!Private(peer)||Address.Equals(peer)||Broadcast.Equals(peer))return false;
            var a=Address.GetAddressBytes();var b=peer.GetAddressBytes();
            for(int i=0;i<4;i++)if(((a[i]^b[i])&mask[i])!=0)return false;
            return true;
        }
        public static Lan Route(string remote) {
            IPAddress ip;
            if(!IPAddress.TryParse(remote,out ip)||ip.ToString()!=remote||!Private(ip))return null;
            foreach(var range in List())if(range.Includes(ip))return range;
            return null;
        }
        public void Find(Action<string,string,string> found,Func<bool> stop) {
            try {
                using(var udp=new UdpClient(new IPEndPoint(Address,0))) {
                    udp.EnableBroadcast=true;udp.Client.ReceiveTimeout=375;udp.Ttl=1;
                    string nonce=J.Random(16);
                    byte[] query=J.Utf8.GetBytes("SYNKO?1:"+nonce);
                    IPEndPoint dest=new IPEndPoint(Broadcast,Wire.Discovery);
                    IPEndPoint sender=new IPEndPoint(IPAddress.Any,0);
                    for(int i=0;i<6&&!stop();i++) {
                        if(i==0||i==3)udp.Send(query,query.Length,dest);
                        try {
                            var reply=udp.Receive(ref sender);
                            if(sender.Port!=Wire.Discovery||!Includes(sender.Address)||reply.Length>400)continue;
                            string[] parts=Encoding.ASCII.GetString(reply).Split(':');
                            if(parts.Length!=4||parts[0]!="SYNKO!1"||parts[1]!=nonce||!J.Valid(parts[2],64))continue;
                            string name=J.Utf8.GetString(Convert.FromBase64String(parts[3]));
                            if(name.Length>48)continue;
                            found(sender.Address.ToString(),parts[2],J.Label(name));
                        }catch(SocketException){}catch(FormatException){}catch(ArgumentException){}
                    }
                }
            }catch(Exception){}
        }
    }

    internal sealed class Wire : IDisposable {
        public const int Port=47682, Discovery=47683, BlockSize=65536, Limit=131072;
        public const long MaxSize=32L*1024*1024*1024;
        readonly object writing=new object();
        readonly TcpClient client=new TcpClient(AddressFamily.InterNetwork);
        readonly byte[] prefix=new byte[4], header=new byte[36+BlockSize];
        readonly string target,expected;
        SslStream stream;
        public string Pin="",Local="";
        public bool Mismatch;
        public Wire(string ip,string pin) {target=ip;expected=pin;}
        public void Connect() {
            var range=Lan.Route(target);
            if(range==null)throw new InvalidOperationException("Use o IPv4 do celular na mesma rede Wi-Fi do PC.");
            Local=range.Address.ToString();
            client.Client.Bind(new IPEndPoint(range.Address,0));
            client.NoDelay=true;
            var connect=client.BeginConnect(IPAddress.Parse(target),Port,null,null);
            using(var handle=connect.AsyncWaitHandle) {
                if(!handle.WaitOne(4200))throw new TimeoutException();
                client.EndConnect(connect);
            }
            client.ReceiveTimeout=12000;client.SendTimeout=25000;
            stream=new SslStream(client.GetStream(),false,Validate);
            stream.AuthenticateAsClient("synko.local",null,SslProtocols.Tls12,false);
            J.Check(stream.IsEncrypted&&stream.IsSigned&&J.Valid(Pin,64)&&stream.SslProtocol==SslProtocols.Tls12);
        }
        bool Validate(object sender,X509Certificate cert,X509Chain chain,SslPolicyErrors errors) {
            if(cert==null)return false;
            using(var c=new X509Certificate2(cert)) {
                string fingerprint=J.Hash(c.RawData);
                if(!String.IsNullOrEmpty(expected)&&expected!=fingerprint){Mismatch=true;return false;}
                if(c.Subject!="CN=synko.local"||c.Issuer!=c.Subject||c.NotBefore>DateTime.Now||c.NotAfter<DateTime.Now||
                   c.GetKeyAlgorithm()!="1.2.840.113549.1.1.1"||c.PublicKey.Key.KeySize<2048)return false;
                // Uma identidade nova só recebe dados depois da comparação do código nos dois aparelhos.
                Pin=fingerprint;return true;
            }
        }
        public void TimeoutMs(int ms) {stream.ReadTimeout=ms;}
        void Full(byte[] bytes,int count) {
            int offset=0;
            while(offset<count){
                int n=stream.Read(bytes,offset,count-offset);
                if(n<1)throw new EndOfStreamException();offset+=n;
            }
        }
        public int Count() {
            Full(prefix,4);
            return (prefix[0]<<24)|(prefix[1]<<16)|(prefix[2]<<8)|prefix[3];
        }
        public void Bytes(byte[] buf,int n) {Full(buf,n);}
        public Data Packet(int n) {
            J.Check(n>=2&&n<=Limit);
            var bytes=new byte[n];Full(bytes,n);return J.Read(J.Utf8.GetString(bytes));
        }
        public Data Expect(string kind) {
            var obj=Packet(Count());
            if(J.Get(obj,"k")=="blocked")throw new InvalidOperationException(J.Get(obj,"reason")=="paired"?
                "O celular já tem um vínculo. Para refazer a conexão, esqueça o vínculo nos dois aparelhos.":"Abra o Synko no celular e tente outra vez.");
            J.Check(J.Get(obj,"k")==kind);return obj;
        }
        static void SetSize(byte[] buf,int len) {
            buf[0]=(byte)(len>>24);buf[1]=(byte)(len>>16);buf[2]=(byte)(len>>8);buf[3]=(byte)len;
        }
        public void Send(Data packet) {
            var bytes=J.Utf8.GetBytes(J.Print(packet));J.Check(bytes.Length>0&&bytes.Length<=Limit);
            var data=new byte[bytes.Length+4];
            SetSize(data,bytes.Length);Buffer.BlockCopy(bytes,0,data,4,bytes.Length);
            lock(writing)stream.Write(data,0,data.Length);
        }
        public void Block(string id,byte[] bytes,int n) {
            J.Check(n>0&&n<=BlockSize);
            lock(writing) {
                SetSize(header,-n);Encoding.ASCII.GetBytes(id,0,32,header,4);Buffer.BlockCopy(bytes,0,header,36,n);
                stream.Write(header,0,36+n);
            }
        }
        public void Dispose() {
            try{client.Close();}catch{}
            try{if(stream!=null)stream.Dispose();}catch{}
        }
    }
}
