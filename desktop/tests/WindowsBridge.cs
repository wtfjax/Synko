// Build this as a standalone test. It instantiates the LinkClient inside
// the exact shipping .exe under a temporary directory, without its GUI or LAN.
using System;
using System.IO;
using System.Linq;
using System.Text;
using System.Threading;
using System.Reflection;
using System.Collections.Concurrent;
using System.Web.Script.Serialization;
using System.Security.Cryptography;
using Data=System.Collections.Generic.Dictionary<string,object>;

class WindowsBridge {
    static readonly JavaScriptSerializer JSON=new JavaScriptSerializer();
    static readonly BlockingCollection<Data> events=new BlockingCollection<Data>();
    static void Check(bool ok){if(!ok)throw new Exception("Incorrect Windows bridge result");}
    static void OnEvent(string text){events.Add(JSON.Deserialize<Data>(text));}
    static Data Await(string key){
        Data row;
        while(events.TryTake(out row,20000)){
            if((string)row["k"]==key)return row;
            Check((string)row["k"]!="toast");
        }
        throw new Exception("No "+key+" event");
    }
    static void Seed(string dir,string name,Data data){
        Directory.CreateDirectory(dir);
        File.WriteAllBytes(Path.Combine(dir,name+".dat"),ProtectedData.Protect(Encoding.UTF8.GetBytes(JSON.Serialize(data)),Encoding.UTF8.GetBytes("Synko v1 "+name),DataProtectionScope.CurrentUser));
    }
    static int Main(string[] args){
        try {Test(args);return 0;} catch(Exception ex){Console.Error.WriteLine(ex);return 1;}
    }
    static void Test(string[] args){
        var app=Assembly.LoadFrom(Path.GetFullPath(args[0]));
        var type=app.GetType("Synko.LinkClient",true);
        var root=Path.Combine(Path.GetTempPath(),"synko-05-"+Guid.NewGuid().ToString("N"));
        Directory.CreateDirectory(root);
        try{
            string pin=new string('a',64),token=new string('d',64);
            foreach(var p in new[]{"Local","iPhone"}){
                var dir=Path.Combine(root,p);
                Seed(dir,"vinculo",new Data{{"peer",p},{"ip","192.168.0.10"},{"pin",p=="Local"?pin:new string('c',64)},{"token",token}});
                Seed(dir,"preferencias",new Data{{"color","night"},{"motion","off"}});
                Seed(dir,"conversa",new Data{{"items",new[]{new Data{{"item",new Data{{"kind","text"},{"id",new string('b',32)},{"name","Mensagem "+p+" ✓ á"},{"s","done"},{"out",false}}}}}}});
            }
            var f=Path.Combine(root,"Local","vinculo.dat");
            var original=File.ReadAllBytes(f);
            string first=null;
            for(int n=0;n<2;n++){
                Data d;while(events.TryTake(out d)){}
                using(var client=(IDisposable)Activator.CreateInstance(type,BindingFlags.Instance|BindingFlags.NonPublic,null,new object[]{(Action<string>)OnEvent,root},null)){
                    Action<Data> command=msg=>type.GetMethod("Command").Invoke(client,new object[]{msg});
                    type.GetMethod("Start").Invoke(client,new object[]{null});
                    Check(Await("started")["version"].Equals("0.5.0"));
                    command(new Data{{"k","sync"}});
                    Check(Await("prefs")["color"].Equals("night"));
                    var log=Await("sync");
                    var state=Await("state");
                    string expected=n==0?"Local":"iPhone";
                    Check(JSON.Serialize(log).Contains("Mensagem "+expected+" ✓ á"));
                    Check(state["peer"].Equals(expected)&&state["platform"].Equals("Windows")&&state["known"].Equals(true));
                    Check(!JSON.Serialize(state).Contains(token)&&!JSON.Serialize(state).Contains(pin));
                    if(n==0){
                        first=(string)state["contact"];
                        var id=(string)((Data)((System.Collections.IList)state["contacts"])[0])["id"];
                        command(new Data{{"k","switch"},{"key",first},{"id",id}});
                        var next=Await("sync");var selected=Await("state");
                        Check(selected["peer"].Equals("iPhone")&&JSON.Serialize(next).Contains("Mensagem iPhone"));
                    }else{
                        command(new Data{{"k","switch"},{"key",state["contact"]},{"id",first}});
                        Check(JSON.Serialize(Await("sync")).Contains("Mensagem Local"));
                        Check(Await("state")["peer"].Equals("Local"));
                    }
                }
            }
            Check(File.ReadAllBytes(f).SequenceEqual(original));
            Console.WriteLine("Windows bridge OK: DPAPI, both legacy profiles, Unicode, switching, restart and preserved source.");
        }finally{Directory.Delete(root,true);}
    }
}
