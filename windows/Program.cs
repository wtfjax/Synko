using System;
using System.Collections.Generic;
using System.Diagnostics;
using System.Drawing;
using System.IO;
using System.Linq;
using System.Reflection;
using System.Runtime.CompilerServices;
using System.Runtime.InteropServices;
using System.Text;
using System.Threading;
using System.Windows.Forms;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;
using Data = System.Collections.Generic.Dictionary<string, object>;

[assembly: AssemblyProduct("Synko")]
#if SYNKO_UNIVERSAL
[assembly: AssemblyTitle("Synko · Universal")]
[assembly: AssemblyVersion("0.7.0.0")]
[assembly: AssemblyFileVersion("0.7.0.0")]
#elif SYNKO_IPHONE
[assembly: AssemblyTitle("Synko · iPhone")]
[assembly: AssemblyVersion("0.4.0.0")]
[assembly: AssemblyFileVersion("0.4.0.0")]
#else
[assembly: AssemblyTitle("Synko")]
[assembly: AssemblyVersion("0.3.0.0")]
[assembly: AssemblyFileVersion("0.3.0.0")]
#endif

namespace Synko {
    static class Program {
        static readonly Dictionary<string,Assembly> Managed=new Dictionary<string,Assembly>();
        internal static byte[] Resource(string name){
            using(var input=Assembly.GetExecutingAssembly().GetManifestResourceStream(name))
            using(var output=new MemoryStream()){input.CopyTo(output);return output.ToArray();}
        }
        static string ExtractLoader(){return Extract("WebView2Loader.dll",Files.Root);}
        internal static string Extract(string name,string root){
            // Large resources are streamed, never kept in a second 60 MB buffer.
            using(var source=Assembly.GetExecutingAssembly().GetManifestResourceStream(name))
            using(var sha=System.Security.Cryptography.SHA256.Create()){
                var sum=J.Hex(sha.ComputeHash(source));
                string folder=Path.Combine(root,"Runtime",sum.Substring(0,20));
                Directory.CreateDirectory(folder);var path=Path.Combine(folder,name);
                if(!File.Exists(path)){
                    string part=path+"."+Guid.NewGuid().ToString("N")+".tmp";
                    try{
                        source.Position=0;
                        using(var f=new FileStream(part,FileMode.CreateNew,FileAccess.Write,FileShare.None))source.CopyTo(f);
                        using(var f=File.OpenRead(part))J.Check(J.Hex(sha.ComputeHash(f))==sum);
                        File.Move(part,path);
                    }finally{if(File.Exists(part))File.Delete(part);}
                }else using(var f=File.OpenRead(path))J.Check(J.Hex(sha.ComputeHash(f))==sum);
                return folder;
            }
        }
        static Assembly Resolve(object sender,ResolveEventArgs args) {
            var name=new AssemblyName(args.Name).Name;
            if(name!="Microsoft.Web.WebView2.Core"&&name!="Microsoft.Web.WebView2.WinForms")return null;
            lock(Managed){
                Assembly loaded;
                if(!Managed.TryGetValue(name,out loaded))Managed[name]=loaded=Assembly.Load(Resource(name+".dll"));
                return loaded;
            }
        }
        [DllImport("user32.dll")]static extern bool SetProcessDpiAwarenessContext(IntPtr mode);
        [DllImport("user32.dll")]static extern bool SetForegroundWindow(IntPtr handle);
        [DllImport("user32.dll")]static extern bool ShowWindowAsync(IntPtr handle,int command);
        [STAThread] static void Main(string[] args){
            bool created;
            var name=Files.MutexPrefix+System.Security.Principal.WindowsIdentity.GetCurrent().User.Value;
            using(var restore=new EventWaitHandle(false,EventResetMode.AutoReset,name+".Show"))
            using(var instance=new Mutex(true,name,out created)){
                if(!created){
                    restore.Set();
                    foreach(Process other in Process.GetProcessesByName(Process.GetCurrentProcess().ProcessName)){
                        if(other.Id!=Process.GetCurrentProcess().Id&&other.MainWindowTitle==Files.AppTitle){
                            ShowWindowAsync(other.MainWindowHandle,9);SetForegroundWindow(other.MainWindowHandle);break;
                        }
                    }
                    return;
                }
                try{
                    try{SetProcessDpiAwarenessContext(new IntPtr(-4));}catch{}
                    Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
                    AppDomain.CurrentDomain.AssemblyResolve+=Resolve;
                    string first=args.FirstOrDefault(x=>x.StartsWith("--conectar=",StringComparison.Ordinal));
                    Run(ExtractLoader(),first==null?null:first.Substring("--conectar=".Length),restore);
                }catch(Exception e){Error(e);}
            }
        }
        internal static void Error(Exception e) {
            MessageBox.Show("Não consegui iniciar o Synko. Confira se o Microsoft Edge WebView2 Runtime está instalado e se há espaço na pasta do usuário.\n\n"+e.GetType().Name,"Synko",MessageBoxButtons.OK,MessageBoxIcon.Error);
        }
        [MethodImpl(MethodImplOptions.NoInlining)]static void Run(string folder,string first,EventWaitHandle restore) {
            CoreWebView2Environment.SetLoaderDllFolderPath(folder);
            using(var frame=new Window(first,restore))Application.Run(frame);
        }
    }

    sealed class Window : Form {
        const string AppUri="https://synko.invalid/";
        [DllImport("dwmapi.dll")]static extern int DwmSetWindowAttribute(IntPtr handle,int attribute,ref int value,int size);
        void ThemeFrame(bool night){
            var shade=night?Color.Black:Color.FromArgb(248,249,251);
            BackColor=shade;
            try{
                int dark=night?1:0,caption=ColorTranslator.ToWin32(shade),ink=night?0xffffff:0x1b1817;
                DwmSetWindowAttribute(Handle,20,ref dark,4);
                DwmSetWindowAttribute(Handle,35,ref caption,4);
                DwmSetWindowAttribute(Handle,36,ref ink,4);
            }catch(EntryPointNotFoundException){}
        }
        readonly string initial;
        WebView2 web;
        LinkClient link;
        bool ready,exiting;
        readonly EventWaitHandle restore;
        Tray tray;
        public Window(string first,EventWaitHandle restoreEvent){
            restore=restoreEvent;
            initial=first;
            Text=Files.AppTitle;StartPosition=FormStartPosition.CenterScreen;
            Icon=Icon.ExtractAssociatedIcon(Application.ExecutablePath);
            AutoScaleMode=AutoScaleMode.None;
            var area=Screen.FromPoint(Cursor.Position).WorkingArea;
            Size=new Size(Math.Min(1220,(int)(area.Width*.93)),Math.Min(836,(int)(area.Height*.93)));
            MinimumSize=new Size(360,440);
            BackColor=Color.FromArgb(248,249,251);
            web=new WebView2{Dock=DockStyle.Fill,DefaultBackgroundColor=BackColor};
            Controls.Add(web);
        }
        protected override async void OnShown(EventArgs args) {
            base.OnShown(args);
            try{
                var env=await CoreWebView2Environment.CreateAsync(null,Path.Combine(Files.Root,"Interface"),null);
                if(exiting)return;
                await web.EnsureCoreWebView2Async(env);
                if(exiting)return;
                web.AllowExternalDrop=false;
                var core=web.CoreWebView2;
                core.Settings.IsWebMessageEnabled=true;
                core.Settings.AreDevToolsEnabled=false;
                core.Settings.IsStatusBarEnabled=false;
                core.Settings.AreHostObjectsAllowed=false;
                core.Settings.AreDefaultContextMenusEnabled=false;
                core.Settings.IsGeneralAutofillEnabled=false;
                core.Settings.IsPasswordAutosaveEnabled=false;
                core.NewWindowRequested+=(sender,e)=>e.Handled=true;
                core.PermissionRequested+=(sender,e)=>{
                    bool media=e.PermissionKind==CoreWebView2PermissionKind.Camera;
                    var peer=link==null?null:link.Active;
                    e.State=CoreWebView2PermissionState.Deny;
                    if(media&&e.Uri==AppUri&&ready&&!exiting&&peer!=null&&peer.Connected&&e.IsUserInitiated){
                        try{e.SavesInProfile=false;}catch(NotImplementedException){}
                        e.State=CoreWebView2PermissionState.Default;
                    }
                };
                core.DownloadStarting+=(sender,e)=>e.Cancel=true;
                // Uma única página da montagem. Nenhuma requisição vai à internet.
                var page=Program.Resource("Synko.html");
                core.AddWebResourceRequestedFilter("*",CoreWebView2WebResourceContext.All);
                core.WebResourceRequested+=(sender,e)=>{
                    bool local=e.ResourceContext==CoreWebView2WebResourceContext.Document&&e.Request.Uri==AppUri;
                    e.Response=local?env.CreateWebResourceResponse(new MemoryStream(page,false),200,"OK",
                        "Content-Type: text/html; charset=utf-8\r\nCache-Control: no-store\r\nPermissions-Policy: camera=(self), microphone=(), geolocation=()"):
                        env.CreateWebResourceResponse(null,403,"Forbidden","Cache-Control: no-store");
                };
                bool loadingLocalPage=true;
                core.NavigationStarting+=(sender,e)=>{
                    if(loadingLocalPage&&e.Uri==AppUri){
                        loadingLocalPage=false;return;
                    }
                    e.Cancel=true;
                };
                core.NavigationCompleted+=(sender,e)=>{
                    if(!e.IsSuccess&&!exiting&&!ready)
                        MessageBox.Show(this,"Não foi possível carregar a tela local do Synko. "+e.WebErrorStatus,"Synko");
                };
                core.WebMessageReceived+=Receive;
                link=new LinkClient(Post);
                tray=new Tray(this,Files.Root,Icon,restore,SuspendMedia);
#if SYNKO_UNIVERSAL
                link.Arrival=ShowArrival;
                tray.ArrivalOpened=contact=>Post(J.Print(J.Obj("k","notification-open","contact",contact)));
#endif
                ThemeFrame(link.Black);
                core.Navigate(AppUri);
                link.Start(initial);
            }catch(Exception ex){if(!exiting){Program.Error(ex);Close();}}
        }
        protected override void OnFormClosing(FormClosingEventArgs e){
            if(ready&&tray!=null&&tray.TryHide(e.CloseReason)){e.Cancel=true;return;}
            base.OnFormClosing(e);if(e.Cancel)return;
            exiting=true;ready=false;if(tray!=null)tray.Dispose();if(link!=null)link.Dispose();
        }
        void SuspendMedia(){
#if SYNKO_UNIVERSAL
            if(link!=null)link.Command(J.Obj("k","dictate","type","suspend"));
#endif
            Post(J.Print(J.Obj("k","suspend")));
        }
        void ShowTraySetting(){Post(J.Print(J.Obj("k","tray","enabled",tray.Enabled)));}
        void ShowArrival(string title,string body,string contact){
            if(exiting||IsDisposed||!IsHandleCreated)return;
            try{
                BeginInvoke(new Action(delegate{
                    if(!exiting&&tray!=null&&!tray.Alert(title,body,contact))
                        Post(J.Print(J.Obj("k","toast","text","O Windows não conseguiu exibir o aviso do Synko.")));
                }));
            }catch(InvalidOperationException){}
        }
        protected override void OnResize(EventArgs e){
            base.OnResize(e);
            if(ready&&WindowState==FormWindowState.Minimized)SuspendMedia();
        }
        void Post(string json){
            if(!ready||exiting||IsDisposed||!IsHandleCreated)return;
            try{
                BeginInvoke(new Action(delegate{
                    if(exiting||!ready||web.IsDisposed||web.CoreWebView2==null)return;
                    try{web.CoreWebView2.PostWebMessageAsString(json);}catch(InvalidOperationException){}
                }));
            }catch(InvalidOperationException){}
        }
        void Receive(object sender,CoreWebView2WebMessageReceivedEventArgs e){
            if(exiting||e.Source!=AppUri)return;
            try{
                string raw=e.TryGetWebMessageAsString();
                if(raw==null||raw.Length>2801000)return;
                var cmd=J.Read(raw);var k=J.Need(cmd,"k",20);
                if(raw.Length>35000&&k!="capture")return;
                if(k=="sync"){ready=true;ShowTraySetting();}
                if(!ready)return;
                switch(k){
                    case "tray":
                        try{tray.Set(J.Bool(cmd,"enabled"));}
                        finally{ShowTraySetting();}
                        break;
#if SYNKO_UNIVERSAL
                    case "dictate":
                        if(J.Get(cmd,"type")!="start"||(Visible&&WindowState!=FormWindowState.Minimized))link.Command(cmd);
                        break;
                    case "pick":
                        var peer=link.Active;
                        if(peer!=null&&peer.Sid==J.Get(cmd,"sid"))Pick(J.Get(cmd,"type"),peer);
                        break;
                    case "view":link.Command(cmd);break;
#else
                    case "pick":Pick(J.Get(cmd,"type"));break;
                    case "view":Reveal(link.Location(J.Id(cmd)));break;
#endif
                    case "pref":link.Command(cmd);if(J.Get(cmd,"key")=="color")ThemeFrame(link.Black);break;
                    case "downloads":Directory.CreateDirectory(Files.Inbox);Reveal(null);break;
                    case "wifi":Process.Start(new ProcessStartInfo("ms-settings:network-wifi"){UseShellExecute=true});break;
                    case "copy":{
                        string id=J.Id(cmd),text=J.Need(cmd,"text",5000);
                        if(!Visible||text.Length==0||text.IndexOf('\0')>=0)break;
                        Clipboard.SetText(text,TextDataFormat.UnicodeText);
                        Post(J.Print(J.Obj("k","copied","id",id)));
                        break;
                    }
                    case "open-link":{
                        string url=WebLink(J.Need(cmd,"url",8192));
                        if(Visible&&url!=null)Process.Start(new ProcessStartInfo(url){UseShellExecute=true});
                        break;
                    }
                    default:link.Command(cmd);break;
                }
            }catch{link.Toast("Não consegui abrir esta opção. Confira o acesso no Windows.");}
        }
        internal static string WebLink(string text){
            Uri uri;
            if(text==null||text.Length>8192||text.Any(c=>c=='\\'||Char.IsWhiteSpace(c)||Char.IsControl(c))||
                !(text.StartsWith("https://",StringComparison.Ordinal)||text.StartsWith("http://",StringComparison.Ordinal))||
                !Uri.TryCreate(text,UriKind.Absolute,out uri)||String.IsNullOrEmpty(uri.Host)||uri.UserInfo.Length!=0)return null;
            return uri.AbsoluteUri;
        }
        void Reveal(string file){
            if(String.IsNullOrEmpty(file)||!Files.LocalPath(file)||!File.Exists(file)){
                Directory.CreateDirectory(Files.Inbox);
                Process.Start(new ProcessStartInfo("explorer.exe","\""+Files.Inbox+"\""){UseShellExecute=false});
                return;
            }
            var path=Path.GetFullPath(file);
            Process.Start(new ProcessStartInfo("explorer.exe","/select,\""+path+"\""){UseShellExecute=false});
        }
#if SYNKO_UNIVERSAL
        void Pick(string type,Session peer){
            if(peer==null||!peer.Connected)return;
#else
        void Pick(string type){
            var peer=link.Active;if(peer==null||!peer.Connected)return;
#endif
            if(type=="folder"){
                using(var picker=new FolderBrowserDialog{Description="Escolha uma pasta para enviar como ZIP pelo Synko",ShowNewFolderButton=false}){
                    if(picker.ShowDialog(this)==DialogResult.OK)link.Prepare(new[]{picker.SelectedPath},true,peer);
                }
                return;
            }
            string filter;
            switch(type){
                case "photos":filter="Imagens|*.jpg;*.jpeg;*.png;*.gif;*.heic;*.bmp;*.webp;*.avif|";break;
                case "video":filter="Vídeos|*.mp4;*.mkv;*.webm;*.avi;*.3gp;*.mov;*.m4v|";break;
                case "audio":filter="Áudio|*.mp3;*.m4a;*.wav;*.aac;*.ogg;*.opus;*.flac;*.aiff;*.wma|";break;
                case "document":filter="Documentos|*.pdf;*.txt;*.csv;*.doc;*.docx;*.xls;*.xlsx;*.ppt;*.pptx;*.odt;*.ods;*.rtf;*.md|";break;
                case "apk":filter="Aplicativos Android|*.apk;*.apks;*.xapk|";break;
                default:filter="";break;
            }
            using(var picker=new OpenFileDialog {Title="Enviar pelo Synko",Filter=filter+"Todos os arquivos|*.*",Multiselect=true,CheckFileExists=true,RestoreDirectory=true,DereferenceLinks=false}){
                if(picker.ShowDialog(this)==DialogResult.OK)link.Prepare(picker.FileNames,false,peer);
            }
        }
    }
}
