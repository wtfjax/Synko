using System;
using System.Collections.Generic;
using System.IO;
using System.IO.Compression;
using System.Runtime.InteropServices;
using System.Drawing;
using System.Drawing.Imaging;
using System.Drawing.Drawing2D;
using System.Text;
using System.Text.RegularExpressions;

namespace Synko {
    internal static class Files {
        [DllImport("shell32.dll")] static extern int SHGetKnownFolderPath(ref Guid folder,uint flags,IntPtr token,out IntPtr location);
        static string Downloads(){
            var folder=new Guid("374DE290-123F-4565-9164-39C4925E467B");
            IntPtr address;
            if(SHGetKnownFolderPath(ref folder,0,IntPtr.Zero,out address)==0) {
                try{return Marshal.PtrToStringUni(address);}finally{Marshal.FreeCoTaskMem(address);}
            }
            return Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.UserProfile),"Downloads");
        }
#if SYNKO_UNIVERSAL
        public static readonly bool IphoneProfile=false;
        public const string AppTitle="Synko · Universal";
        public const string MutexPrefix=@"Local\Synko.Conexao.Universal.";
        public static readonly string Root=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Synko","Universal");
        public static readonly string Inbox=Path.Combine(Downloads(),"Synko");
#elif SYNKO_IPHONE
        // A second, portable PC window keeps the user's Android pairing intact.
        public static readonly bool IphoneProfile=true;
        public const string AppTitle="Synko · iPhone";
        public const string MutexPrefix=@"Local\Synko.Conexao.iPhone.";
        public static readonly string Root=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Synko","iPhone");
        public static readonly string Inbox=Path.Combine(Downloads(),"Synko-iPhone");
#else
        public static readonly bool IphoneProfile=false;
        public const string AppTitle="Synko";
        public const string MutexPrefix=@"Local\Synko.Conexao.";
        public static readonly string Root=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Synko","Local");
        public static readonly string Inbox=Path.Combine(Downloads(),"Synko");
#endif
        public static readonly string Cache=Path.Combine(Root,"Envios");
        public static string Clean(string input) {
            var name=Regex.Replace(input,"[\\p{Cc}\\\\/:*?\"<>|\u200b-\u200f\u202a-\u202e\u2066-\u2069\ufeff]","_").Trim().TrimEnd(' ','.');
            if(name.Length==0)return "Arquivo";
            if(name.StartsWith(".")||Regex.IsMatch(name,@"\A(CON|PRN|AUX|NUL|COM[0-9¹²³]|LPT[0-9¹²³])\s*(\.|$)",RegexOptions.CultureInvariant|RegexOptions.IgnoreCase))name="_"+name;
            string extension=Path.GetExtension(name);
            if(extension.Length>20)extension="";
            string original=name.Substring(0,name.Length-extension.Length);
            while(original.Length+extension.Length>155||Encoding.UTF8.GetByteCount(original+extension)>195) {
                int length=original.Length-1;
                if(length>0&&Char.IsLowSurrogate(original[length]))length--;
                original=original.Substring(0,length);
            }
            return original+extension;
        }
        public static bool LocalPath(string path) {
            if(String.IsNullOrWhiteSpace(path)||!Path.IsPathRooted(path)||path.StartsWith(@"\\")||path.IndexOf(':',2)>=0)return false;
            var drive=new DriveInfo(Path.GetPathRoot(path));
            return drive.DriveType==DriveType.Fixed||drive.DriveType==DriveType.Removable||drive.DriveType==DriveType.Ram;
        }
        static void Space(string path,long length) {
            var drive=new DriveInfo(Path.GetPathRoot(path));
            J.Check(length>=0&&length<=Wire.MaxSize&&drive.AvailableFreeSpace>length+48L*1024*1024);
        }
        public static string ImageData(string path,int max) {
            J.Check(LocalPath(path)&&File.Exists(path)&&new FileInfo(path).Length<=80L*1024*1024);
            J.Check(Regex.IsMatch(path,@"\.(jpg|jpeg|png|gif|bmp)$",RegexOptions.IgnoreCase));
            using(var source=File.OpenRead(path))
            using(var image=Image.FromStream(source,false,false)) {
                J.Check(image.Width>0&&image.Height>0&&(long)image.Width*image.Height<=80000000L);
                if(Array.IndexOf(image.PropertyIdList,0x112)>=0) {
                    var orientation=image.GetPropertyItem(0x112).Value[0];
                    if(orientation==6)image.RotateFlip(RotateFlipType.Rotate90FlipNone);
                    else if(orientation==8)image.RotateFlip(RotateFlipType.Rotate270FlipNone);
                    else if(orientation==3)image.RotateFlip(RotateFlipType.Rotate180FlipNone);
                }
                double scale=Math.Min(1,max/(double)Math.Max(image.Width,image.Height));
                using(var bitmap=new Bitmap(Math.Max(1,(int)(image.Width*scale)),Math.Max(1,(int)(image.Height*scale)),PixelFormat.Format24bppRgb))
                using(var g=Graphics.FromImage(bitmap))
                using(var output=new MemoryStream()) {
                    g.Clear(Color.FromArgb(25,27,46));g.InterpolationMode=InterpolationMode.HighQualityBicubic;
                    g.DrawImage(image,0,0,bitmap.Width,bitmap.Height);
                    bitmap.Save(output,ImageFormat.Jpeg);
                    return Convert.ToBase64String(output.ToArray());
                }
            }
        }
        public sealed class Source : IDisposable {
            public string Name,Location;
            public long Size;
            byte[] sample;
            bool temporary;
            public Stream Open() {
                if(sample!=null)return new MemoryStream(sample,false);
                return new FileStream(Location,FileMode.Open,FileAccess.Read,FileShare.Read,Wire.BlockSize,FileOptions.SequentialScan);
            }
            public string PublicLocation {get{return temporary?null:Location;}}
            public void Dispose() {if(temporary&&Location!=null)try{File.Delete(Location);}catch{}}
            public static Source Test() {
                var contents=J.Utf8.GetBytes("Synko\nArquivo de teste enviado pelo Windows.\n\nAcentos: ação, coração e café.\nIdentificador: "+J.Random(24)+"\n");
                return new Source {Name="Synko-Windows-"+J.Random(3)+".txt",sample=contents,Size=contents.Length};
            }
            public static Source Document(string path) {
                J.Check(LocalPath(path));
                var file=new FileInfo(path);
                J.Check(file.Exists&&file.Length<=Wire.MaxSize&&(file.Attributes&FileAttributes.ReparsePoint)==0);
                return new Source { Name=Clean(file.Name),Size=file.Length,Location=file.FullName };
            }
            public static Source Folder(string path,Func<bool> stop) {
                J.Check(LocalPath(path));
                var dir=new DirectoryInfo(path);
                J.Check(dir.Parent!=null&&dir.Exists&&(dir.Attributes&FileAttributes.ReparsePoint)==0);
                Directory.CreateDirectory(Cache);
                var item=new Source {temporary=true,Location=Path.Combine(Cache,J.Random(16)+".zip"),Name=Clean(dir.Name+".zip")};
                try {
                    Space(Cache,0);
                    using(var stream=new FileStream(item.Location,FileMode.CreateNew,FileAccess.Write,FileShare.None))
                    using(var archive=new ZipArchive(stream,ZipArchiveMode.Create,false,Encoding.UTF8)) {
                        var tree=new Tree{Stop=stop,Archive=archive};tree.Add(dir,"",0);
                    }
                    item.Size=new FileInfo(item.Location).Length;
                    J.Check(item.Size<=Wire.MaxSize);return item;
                }catch{item.Dispose();throw;}
            }
        }
        sealed class Tree {
            public ZipArchive Archive;
            public Func<bool> Stop;
            long total;
            int count;
            readonly byte[] buffer=new byte[Wire.BlockSize];
            public void Add(DirectoryInfo directory,string path,int depth) {
                J.Check(depth<=32);
                var used=new HashSet<string>(StringComparer.OrdinalIgnoreCase);
                foreach(var f in directory.EnumerateFileSystemInfos()) {
                    J.Check(++count<=10000&&!Stop());
                    if((f.Attributes&(FileAttributes.ReparsePoint|FileAttributes.System))!=0||String.Equals(f.FullName,Root,StringComparison.OrdinalIgnoreCase))continue;
                    string original=Clean(f.Name),name=original;
                    for(int i=2;!used.Add(name);i++)name=i+"_"+original;
                    string entry=path+name;J.Check(entry.Length<=1800);
                    if(f is DirectoryInfo) {
                        Archive.CreateEntry(entry+"/");Add((DirectoryInfo)f,entry+"/",depth+1);continue;
                    }
                    var file=(FileInfo)f;
                    J.Check(file.Length<=Wire.MaxSize-total);
                    using(var read=file.OpenRead())
                    using(var write=Archive.CreateEntry(entry,CompressionLevel.Fastest).Open()) {
                        int n;long next=total;
                        while((n=read.Read(buffer,0,buffer.Length))!=0) {
                            J.Check(!Stop()&&total+n<=Wire.MaxSize);
                            if(total>=next){Space(Cache,Wire.BlockSize);next=total+4*1024*1024;}
                            write.Write(buffer,0,n);total+=n;
                        }
                    }
                }
            }
        }
        public sealed class Sink : IDisposable {
            readonly string partial,name;
            FileStream stream;
            public string Location;
            public Sink(string filename,long size) {
                J.Check(LocalPath(Inbox));
                Directory.CreateDirectory(Inbox);
                J.Check((File.GetAttributes(Inbox)&FileAttributes.ReparsePoint)==0);
                Space(Inbox,size);name=Clean(filename);
                partial=Path.Combine(Inbox,".synko-"+J.Random(16)+".part");
                stream=new FileStream(partial,FileMode.CreateNew,FileAccess.Write,FileShare.None,2*Wire.BlockSize,FileOptions.SequentialScan);
                try{File.SetAttributes(partial,FileAttributes.Hidden|FileAttributes.Temporary);}catch{}
            }
            public void Write(byte[] bytes,int count){stream.Write(bytes,0,count);}
            public void Publish(){
                stream.Flush(true);stream.Close();stream=null;
                File.SetAttributes(partial,FileAttributes.Normal);
                try{File.WriteAllText(partial+":Zone.Identifier","[ZoneTransfer]\r\nZoneId=3\r\n",Encoding.ASCII);}catch{}
                string extension=Path.GetExtension(name),stem=Path.GetFileNameWithoutExtension(name);
                for(int index=1;index<10000;index++) {
                    var candidate=Path.Combine(Inbox,index==1?name:stem+" ("+index+")"+extension);
                    if(File.Exists(candidate)||Directory.Exists(candidate))continue;
                    try{File.Move(partial,candidate);Location=candidate;return;}
                    catch(IOException){if(!File.Exists(candidate))throw;}
                }
                throw new IOException();
            }
            public void Dispose() {
                if(stream!=null)try{stream.Dispose();}catch{}
                if(Location==null)try{File.Delete(partial);}catch{}
            }
        }
    }
}
