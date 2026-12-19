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
[assembly: AssemblyVersion("0.5.0.0")]
[assembly: AssemblyFileVersion("0.5.0.0")]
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
            byte[] data=Resource(name);var sum=J.Hash(data);
            string folder=Path.Combine(root,"Runtime",sum.Substring(0,20));
            Directory.CreateDirectory(folder);var path=Path.Combine(folder,name);
            if(File.Exists(path))J.Check(J.Hash(File.ReadAllBytes(path))==sum);
            else {
                using(var f=new FileStream(path,FileMode.CreateNew,FileAccess.Write,FileShare.None))f.Write(data,0,data.Length);
                J.Check(J.Hash(File.ReadAllBytes(path))==sum);
            }
            return folder;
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
            using(var instance=new Mutex(true,Files.MutexPrefix+System.Security.Principal.WindowsIdentity.GetCurrent().User.Value,out created)){
                if(!created){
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
                    Run(ExtractLoader(),first==null?null:first.Substring("--conectar=".Length));
                }catch(Exception e){Error(e);}
            }
        }
        internal static void Error(Exception e) {
            MessageBox.Show("Não consegui iniciar o Synko. Confira se o Microsoft Edge WebView2 Runtime está instalado e se há espaço na pasta do usuário.\n\n"+e.GetType().Name,"Synko",MessageBoxButtons.OK,MessageBoxIcon.Error);
        }
        [MethodImpl(MethodImplOptions.NoInlining)]static void Run(string folder,string first) {
            CoreWebView2Environment.SetLoaderDllFolderPath(folder);
            using(var frame=new Window(first))Application.Run(frame);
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
        public Window(string first){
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
                    bool media=e.PermissionKind==CoreWebView2PermissionKind.Camera||e.PermissionKind==CoreWebView2PermissionKind.Microphone;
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
                        "Content-Type: text/html; charset=utf-8\r\nCache-Control: no-store\r\nPermissions-Policy: camera=(self), microphone=(self), geolocation=()"):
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
                ThemeFrame(link.Black);
                core.Navigate(AppUri);
                link.Start(initial);
            }catch(Exception ex){if(!exiting){Program.Error(ex);Close();}}
        }
        protected override void OnFormClosing(FormClosingEventArgs e){
            base.OnFormClosing(e);if(e.Cancel)return;
            exiting=true;ready=false;if(link!=null)link.Dispose();
        }
        protected override void OnResize(EventArgs e){
            base.OnResize(e);
            if(ready&&WindowState==FormWindowState.Minimized)Post(J.Print(J.Obj("k","suspend")));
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
                if(k=="sync")ready=true;
                if(!ready)return;
                switch(k){
#if SYNKO_UNIVERSAL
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
                    case "copy":Clipboard.SetText(J.Need(cmd,"text",5000));link.Toast("Texto copiado.");break;
                    default:link.Command(cmd);break;
                }
            }catch{link.Toast("Não consegui abrir esta opção. Confira o acesso no Windows.");}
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
