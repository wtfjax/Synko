using System;
using System.Drawing;
using System.Threading;
using System.Windows.Forms;

namespace Synko {
    // Keep the preference separate from conversation data and color preferences.
    // Only the X (or Alt+F4) hides the window. System shutdown must go through.
    internal sealed class Tray : IDisposable {
        readonly Vault vault;
        readonly Form owner;
        readonly Action suspend;
        readonly ContextMenuStrip menu;
        readonly NotifyIcon icon;
        readonly System.Windows.Forms.Timer temporary=new System.Windows.Forms.Timer{Interval=30000};
        readonly Action<string,string> display;
        internal Action<string> ArrivalOpened;
        string lastContact;
        readonly RegisteredWaitHandle restoreWait;
        bool quitting,disposed;
        public bool Enabled {get;private set;}
        public Tray(Form form,string root,Icon picture,EventWaitHandle restore,Action onSuspend,Action<string,string> show=null) {
            owner=form;suspend=onSuspend;
            vault=new Vault(root);
            menu=new ContextMenuStrip();
            menu.Items.Add("Abrir o Synko",null,delegate{Open();});
            menu.Items.Add(new ToolStripSeparator());
            menu.Items.Add("Sair do Synko",null,delegate{Quit();});
            icon=new NotifyIcon{Text="Synko",Icon=picture,ContextMenuStrip=menu};
            icon.MouseClick+=(sender,e)=>{if(e.Button==MouseButtons.Left)Open();};
            display=show??new Action<string,string>((title,body)=>icon.ShowBalloonTip(6000,title,body,ToolTipIcon.None));
            icon.BalloonTipClicked+=delegate{
                Open();
                if(!String.IsNullOrEmpty(lastContact)&&ArrivalOpened!=null)ArrivalOpened(lastContact);
            };
            temporary.Tick+=delegate{temporary.Stop();if(!Enabled&&!disposed)icon.Visible=false;};
            try{Apply(J.Bool(vault.Load("bandeja"),"enabled"));}catch{Apply(false);}
            restoreWait=ThreadPool.RegisterWaitForSingleObject(restore,delegate {
                try{if(!disposed&&owner.IsHandleCreated)owner.BeginInvoke(new Action(Open));}
                catch(InvalidOperationException){}
            },null,Timeout.Infinite,false);
        }
        void Apply(bool enabled){
            temporary.Stop();
            icon.Visible=enabled;
            Enabled=enabled;
        }
        // A temporary icon allows native notifications without changing what
        // the window's X button does or persisting the background option.
        internal bool Alert(string title,string body,string contact){
            if(disposed||quitting||String.IsNullOrEmpty(body))return false;
            try{
                lastContact=contact;
                if(!Enabled){
                    temporary.Stop();
                    icon.Visible=true;
                    temporary.Start();
                }
                display(String.IsNullOrEmpty(title)||title=="Synko"?"Synko":"Synko · "+title,body);
                return true;
            }catch(Exception){return false;}
        }
        public void Set(bool enabled) {
            if(disposed||quitting||enabled==Enabled)return;
            vault.Save("bandeja",J.Obj("enabled",enabled));
            Apply(enabled);
        }
        public void Open(){
            if(disposed||quitting||owner.IsDisposed)return;
            if(!owner.Visible)owner.Show();
            if(owner.WindowState==FormWindowState.Minimized)owner.WindowState=FormWindowState.Normal;
            owner.Activate();
        }
        public bool TryHide(CloseReason reason) {
            if(disposed||quitting||!Enabled||reason!=CloseReason.UserClosing)return false;
            suspend();
            owner.Hide();
            return true;
        }
        public void Quit(){
            if(disposed||quitting)return;
            quitting=true;
            owner.Close();
        }
        public void Dispose(){
            if(disposed)return;
            disposed=true;
            temporary.Dispose();
            restoreWait.Unregister(null);
            icon.Visible=false;
            icon.Dispose();
            menu.Dispose();
        }
    }
}
