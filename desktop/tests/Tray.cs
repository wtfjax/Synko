// Isolated WinForms test. Does not use the Synko mutex, profile, ports or clipboard.
using System;
using System.Drawing;
using System.IO;
using System.Reflection;
using System.Threading;
using System.Windows.Forms;
namespace Synko {
    internal static class TrayTest {
        // With --banner the Windows shell gets one local test notification.
        // The default test uses a spy instead and never posts a banner.
        static bool NativeBanner(Form form,string dir,EventWaitHandle wait){
            using(var tray=new Tray(form,dir,SystemIcons.Application,wait,delegate{})){
                tray.Set(false);
                var field=typeof(Tray).GetField("icon",BindingFlags.Instance|BindingFlags.NonPublic);
                var icon=(NotifyIcon)field.GetValue(tray);
                bool shown=false;
                icon.BalloonTipShown+=delegate{shown=true;};
                form.ShowInTaskbar=false;
                form.Opacity=0;
                J.Check(tray.Alert("Synko","Teste local de notificações do Synko.",""));
                var elapsed=System.Diagnostics.Stopwatch.StartNew();
                while(!shown&&elapsed.ElapsedMilliseconds<12000){
                    Application.DoEvents();
                    Thread.Sleep(25);
                }
                return shown;
            }
        }
        [STAThread] static void Main(string[] args){
            var dir=Path.Combine(Path.GetTempPath(),"synko-tray-test-"+J.Random(10));
            var wait=new EventWaitHandle(false,EventResetMode.AutoReset);
            int suspends=0;
            int notices=0;
            using(var form=new Form())
            using(wait){
                using(var tray=new Tray(form,dir,SystemIcons.Application,wait,delegate{suspends++;},(title,body)=>{
                    J.Check(title=="Synko · POCO"&&body=="Nova mensagem");
                    notices++;
                })){
                    tray.ArrivalOpened=contact=>{throw new InvalidOperationException("Unexpected user action in simulated test");};
                    J.Check(tray.Alert("POCO","Nova mensagem","a")&&notices==1);
                    J.Check(!tray.Enabled&&!tray.TryHide(CloseReason.UserClosing));
                    tray.Set(true);
                    J.Check(tray.Alert("POCO","Nova mensagem","a")&&notices==2);
                    J.Check(tray.Enabled&&tray.TryHide(CloseReason.UserClosing)&&suspends==1);
                    J.Check(tray.Alert("POCO","Nova mensagem","a")&&notices==3);
                    J.Check(!tray.TryHide(CloseReason.WindowsShutDown));
                    J.Check(!tray.TryHide(CloseReason.ApplicationExitCall));
                }
                using(var tray=new Tray(form,dir,SystemIcons.Application,wait,delegate{suspends++;})){
                    J.Check(tray.Enabled);
                    tray.Set(false);
                    J.Check(!tray.TryHide(CloseReason.UserClosing)&&suspends==1);
                }
                using(var tray=new Tray(form,dir,SystemIcons.Application,wait,delegate{suspends++;})){
                    J.Check(!tray.Enabled);tray.Set(true);tray.Quit();
                    J.Check(!tray.TryHide(CloseReason.UserClosing));
                    J.Check(!tray.Alert("POCO","Nova mensagem","a"));
                }
                if(args.Length==1 && args[0]=="--banner"){
                    using(var host=new Form()){
                        bool shown=NativeBanner(host,dir,wait);
                        Console.WriteLine(shown?"Windows confirmed BalloonTipShown.":"No display acknowledgement from Windows.");
                        if(!shown)Environment.ExitCode=2;
                    }
                }
            }
            File.Delete(Path.Combine(dir,"bandeja.dat"));Directory.Delete(dir);
            Console.WriteLine("OK • avisos com e sem a bandeja, minimizar, fechar, persistência e sair.");
        }
    }
}
