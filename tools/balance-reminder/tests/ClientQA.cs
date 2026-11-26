using System;
using System.IO;
using System.Diagnostics;
using System.Reflection;
using System.Drawing;
using System.Windows.Forms;
using System.Threading.Tasks;
using Z30;
class ClientQA {
 static BindingFlags priv=BindingFlags.NonPublic|BindingFlags.Instance;
 static T Get<T>(object o,string s){return (T)o.GetType().GetField(s,priv).GetValue(o);}
 static void Call(object o,string s,params object[] args){o.GetType().GetMethod(s,priv).Invoke(o,args);}
 static void Check(bool b,string msg){if(!b)throw new Exception(msg);Console.WriteLine("PASS "+msg);}
 static void Screenshot(Form f,string path){using(var bm=new Bitmap(f.ClientSize.Width,f.ClientSize.Height)){using(var entire=new Bitmap(f.Width,f.Height)){f.DrawToBitmap(entire,new Rectangle(Point.Empty,f.Size));var offset=f.PointToScreen(Point.Empty);var r=new Rectangle(offset.X-f.Left,offset.Y-f.Top,bm.Width,bm.Height);using(var g=Graphics.FromImage(bm))g.DrawImage(entire,new Rectangle(Point.Empty,bm.Size),r,GraphicsUnit.Pixel);}bm.Save(path);}}
 [STAThread] static int Main(){
 Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);
 var tmp=Path.Combine(Path.GetTempPath(),"z30-music-qa-"+Guid.NewGuid().ToString("N"));Directory.CreateDirectory(tmp);
 var t=typeof(Reminder);var flags=BindingFlags.NonPublic|BindingFlags.Static;t.GetField("dir",flags).SetValue(null,tmp);t.GetField("file",flags).SetValue(null,Path.Combine(tmp,"qa.dat"));
 var w=new Reminder();int code=1;
 w.Shown+=async(o,e)=>{try{
 var cfg=Get<Config>(w,"cfg");Check(cfg.SoundSeconds==48,"default=48s");
 var status=Get<Label>(w,"status");status.Text="SSE 已连接，等待提醒。";Screenshot(w,"desk-preview.png");Call(w,"SelectTab",true);Screenshot(w,"connection-preview.png");Call(w,"SelectTab",false);
 var n=new Notice{id=101,email="harbor@example.invalid",balance=48.36m,threshold=100,is_test=true};
 Call(w,"Accept",n,true);Call(w,"Accept",n,true);var alert=Get<Form>(w,"alert");Check(alert!=null && Application.OpenForms.Count==2,"single popup and duplicate suppressed");await Task.Delay(1100);
 var tune=Get<object>(alert,"tune");var st=tune.GetType();Console.WriteLine("ENGINE="+st.GetProperty("Engine").GetValue(tune,null));
 Check((bool)st.GetProperty("Playing").GetValue(tune,null),"audio session open");await Task.Delay(1300);var remaining=(int)st.GetProperty("Remaining").GetValue(tune,null);Console.WriteLine("remaining="+remaining);Check(remaining>=40 && remaining<48,"48s playback clock advancing");
 Screenshot(alert,"alert-preview.png");var mute=Get<Button>(alert,"mute");mute.PerformClick();Check(!((bool)st.GetProperty("Playing").GetValue(tune,null)) && alert.Visible,"mute stops music; keeps window");
 var next=new Notice{id=102,email="second@example.invalid",balance=2,threshold=5,is_test=true};Call(w,"Accept",next,true);Check(Application.OpenForms.Count==2,"next distinct event queued");Get<Button>(alert,"ack").PerformClick();await Task.Delay(350);var second=Get<Form>(w,"alert");Check(second!=null && second!=alert,"ack advances to second event");second.Close();await Task.Delay(80);
 var len=Get<ComboBox>(w,"length");len.SelectedIndex=2;Check(cfg.SoundSeconds==96,"extended=96s");len.SelectedIndex=0;Check(cfg.SoundSeconds==24,"short=24s");Check(cfg.Cursor==102 && cfg.Recent.Count==2,"event cursor preserved");
 Call(w,"Popup",n);var shortAlert=Get<Form>(w,"alert");var shortTune=Get<object>(shortAlert,"tune");await Task.Delay(150);var timer=Stopwatch.StartNew();while((bool)st.GetProperty("Playing").GetValue(shortTune,null)&&timer.Elapsed.TotalSeconds<29)await Task.Delay(150);
 Check(timer.Elapsed.TotalSeconds>23 && timer.Elapsed.TotalSeconds<27 && shortAlert.Visible,"music ends at 24s; popup still visible");shortAlert.Close();
 var reload=new Reminder();Check(Get<Config>(reload,"cfg").SoundSeconds==24,"duration persisted using DPAPI");reload.Dispose();code=0;
 }catch(Exception ex){Console.WriteLine(ex.GetBaseException().ToString());}finally{typeof(Reminder).GetField("exiting",priv).SetValue(w,true);w.Close();Application.Exit();}};
 Application.Run(w);return code;
 }}
