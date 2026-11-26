using System;
using System.Diagnostics;
using System.IO;
using System.Reflection;
using System.Runtime.InteropServices;
using System.Text;

namespace Z30 {
// One audio session per process. The alert window owns its bounded lifetime.
internal sealed class Soundtrack : IDisposable {
    [DllImport("winmm.dll", CharSet=CharSet.Unicode, EntryPoint="mciSendStringW")]
    static extern int Send(string command, StringBuilder result, int capacity, IntPtr callback);
    readonly string alias="z30tone"+Guid.NewGuid().ToString("N");
    string extracted;
    bool open;
    readonly Stopwatch clock=new Stopwatch();
    int duration,cycle;
    public string Engine {get; private set;}
    public bool Playing {get {return open;}}
    public int Remaining {get {return Math.Max(0, duration-(int)clock.Elapsed.TotalSeconds);}}
    static int Run(string s){return Send(s,null,0,IntPtr.Zero);}
    bool Open(string ext,string device){
        extracted=Path.Combine(Path.GetTempPath(),"z30-"+Guid.NewGuid().ToString("N")+ext);
        using(var src=typeof(Soundtrack).Assembly.GetManifestResourceStream("Z30.FogSignal"+ext))
        using(var dst=new FileStream(extracted,FileMode.CreateNew,FileAccess.Write,FileShare.None)){
            if(src==null)throw new FileNotFoundException("Missing score");src.CopyTo(dst);
        }
        open=Run("open \""+extracted+"\" type "+device+" alias "+alias)==0;
        if(open && Run("play "+alias)==0)return true;
        Release();return false;
    }
    void Release(){if(open){Run("stop "+alias);Run("close "+alias);open=false;}
        if(extracted!=null){try{File.Delete(extracted);}catch(IOException){}catch(UnauthorizedAccessException){}extracted=null;}}
    public bool Start(int seconds){
        Dispose();duration=seconds==24||seconds==96?seconds:48;cycle=0;
        foreach(var item in new[]{new[]{"MIDI",".mid","sequencer"},new[]{"PCM",".wav","waveaudio"}}){
            try{if(Open(item[1],item[2])){Engine=item[0];clock.Restart();return true;}}catch(IOException){Release();}catch(UnauthorizedAccessException){Release();}
        }
        Engine="不可用";return false;
    }
    public void Tick(){
        if(!open)return;
        if(clock.Elapsed.TotalSeconds>=duration){Dispose();return;}
        if(duration==96 && cycle==0 && clock.Elapsed.TotalSeconds>=48){
            cycle=1;if(Run("play "+alias+" from 0")!=0)Dispose();
        }
    }
    public void Dispose(){Release();clock.Stop();}
}
}
