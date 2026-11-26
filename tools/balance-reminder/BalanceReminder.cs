using System;
using System.Collections.Generic;
using System.Drawing;
using System.IO;
using System.Media;
using System.Net;
using System.Security.Cryptography;
using System.Text;
using System.Threading;
using System.Windows.Forms;
using System.Web.Script.Serialization;

namespace Z30 {
public sealed class Notice { public long id {get;set;} public string email {get;set;} public decimal balance {get;set;} public decimal threshold {get;set;} public bool is_test {get;set;} }
public sealed class Config {
 public string Endpoint {get;set;} public string Token {get;set;} public string Secret {get;set;} public bool Webhook {get;set;}
 public long Cursor {get;set;} public List<long> Recent {get;set;}
 public Config(){Endpoint="https://z30.top/api/v1/balance-alerts/events";Token="";Secret="";Recent=new List<long>();}
}
public sealed class Reminder : Form {
 static readonly string dir=Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData),"Z30BalanceReminder");
 static readonly string file=Path.Combine(dir,"settings.dat");
 Config cfg=new Config(); TextBox endpoint=new TextBox(),token=new TextBox(),secret=new TextBox(); CheckBox hook=new CheckBox(); Label status=new Label(); NotifyIcon tray; System.Windows.Forms.Timer retry;
 HttpWebRequest request; HttpListener listener; volatile int generation; bool exiting;
 static T Decode<T>(string s){return new JavaScriptSerializer().Deserialize<T>(s);}
 static byte[] Sign(string secret,byte[] data){using(var h=new HMACSHA256(Encoding.UTF8.GetBytes(secret)))return h.ComputeHash(data);}
 static bool Signed(string key,byte[] data,string header){if(String.IsNullOrEmpty(key)||header==null)return false;var expect="sha256="+BitConverter.ToString(Sign(key,data)).Replace("-","").ToLowerInvariant();if(header.Length!=expect.Length)return false;int diff=0;for(int i=0;i<header.Length;i++)diff|=header[i]^expect[i];return diff==0;}
 static void Store(Config c){Directory.CreateDirectory(dir);var bytes=ProtectedData.Protect(Encoding.UTF8.GetBytes(new JavaScriptSerializer().Serialize(c)),null,DataProtectionScope.CurrentUser);var tmp=file+".tmp";File.WriteAllBytes(tmp,bytes);if(File.Exists(file))File.Replace(tmp,file,null);else File.Move(tmp,file);}
 public Reminder(){
 Text="Z30 · 大户余额提醒";Size=new Size(575,425);StartPosition=FormStartPosition.CenterScreen;Font=new Font("Microsoft YaHei UI",10);FormBorderStyle=FormBorderStyle.FixedDialog;MaximizeBox=false;
 try{if(File.Exists(file))cfg=Decode<Config>(Encoding.UTF8.GetString(ProtectedData.Unprotect(File.ReadAllBytes(file),null,DataProtectionScope.CurrentUser)));}catch{Text+=" · 配置读取失败";}
 var panel=new FlowLayoutPanel{Dock=DockStyle.Fill,FlowDirection=FlowDirection.TopDown,WrapContents=false,Padding=new Padding(16),AutoScroll=true};Controls.Add(panel);
 Action<string,TextBox,string,bool> field=(label,box,value,password)=>{panel.Controls.Add(new Label{Text=label,AutoSize=true});box.Width=510;box.UseSystemPasswordChar=password;box.Text=value;panel.Controls.Add(box);};
 field("SSE 地址（从管理员页面配对）",endpoint,cfg.Endpoint,false);field("专用只读令牌（不使用管理员密码）",token,cfg.Token,true);
 hook.Text="同时接收签名 Webhook：127.0.0.1:18771/balance-alert/";hook.AutoSize=true;hook.Checked=cfg.Webhook;panel.Controls.Add(hook);field("Webhook HMAC 密钥（与服务端规则一致）",secret,cfg.Secret,true);
 var buttons=new FlowLayoutPanel{AutoSize=true};var save=new Button{Text="保存并连接",AutoSize=true};save.Click+=(o,e)=>Save();var demo=new Button{Text="测试声光提醒",AutoSize=true};demo.Click+=(o,e)=>Popup(new Notice{email="本机提醒测试",balance=8,threshold=10,is_test=true});var hide=new Button{Text="收至托盘",AutoSize=true};hide.Click+=(o,e)=>Hide();buttons.Controls.AddRange(new Control[]{save,demo,hide});panel.Controls.Add(buttons);status.AutoSize=true;panel.Controls.Add(status);
 var menu=new ContextMenuStrip();menu.Items.Add("打开设置",null,(o,e)=>{Show();Activate();});menu.Items.Add("退出",null,(o,e)=>{exiting=true;Close();});
 tray=new NotifyIcon{Icon=SystemIcons.Information,Visible=true,Text="Z30 大户余额提醒",ContextMenuStrip=menu};tray.DoubleClick+=(o,e)=>{Show();Activate();};
 FormClosing+=(o,e)=>{if(!exiting && e.CloseReason==CloseReason.UserClosing){e.Cancel=true;Hide();}else{Stop();tray.Visible=false;tray.Dispose();}};
 Shown+=(o,e)=>{Connect();if(cfg.Token.Length>0)Hide();};}
 void Ui(Action a){try{if(IsHandleCreated && !IsDisposed)BeginInvoke(a);}catch(InvalidOperationException){}}
 void Save(){var addr=endpoint.Text.Trim();Uri u;if(token.Text.Trim()!="" && (!Uri.TryCreate(addr,UriKind.Absolute,out u)||u.Scheme!="https"||u.UserInfo!="")){status.Text="SSE 地址须为 HTTPS。";return;}if(hook.Checked && secret.Text.Length<1){status.Text="请填写 Webhook 签名密钥。";return;}
 if(cfg.Endpoint!=addr){cfg.Cursor=0;cfg.Recent.Clear();}cfg.Endpoint=addr;cfg.Token=token.Text.Trim();cfg.Webhook=hook.Checked;cfg.Secret=secret.Text;try{Store(cfg);Connect();}catch(Exception ex){status.Text="保存失败："+ex.Message;}}
 void Stop(){generation++;if(retry!=null){retry.Stop();retry.Dispose();retry=null;}if(request!=null){request.Abort();request=null;}if(listener!=null){listener.Close();listener=null;}}
 void Connect(){Stop();int gen=generation;status.Text="待配对：在管理页面生成令牌，粘贴后保存。";
 if(cfg.Webhook){try{listener=new HttpListener();listener.Prefixes.Add("http://127.0.0.1:18771/balance-alert/");listener.Start();var l=listener;string k=cfg.Secret;ThreadPool.QueueUserWorkItem(_=>Listen(l,k,gen));status.Text="Webhook 本机监听中。";}catch(Exception ex){status.Text="Webhook 启动失败："+ex.Message;}}
 if(!String.IsNullOrEmpty(cfg.Token))Stream(gen);}
 void Stream(int gen){if(gen!=generation)return;var addr=cfg.Endpoint;var key=cfg.Token;long after=cfg.Cursor;
 try{var req=(HttpWebRequest)WebRequest.Create(addr);if(req.RequestUri.Scheme!="https")throw new Exception("需要 HTTPS");request=req;req.AllowAutoRedirect=false;req.Timeout=20000;req.ReadWriteTimeout=30000;req.Accept="text/event-stream";req.Headers["Authorization"]="Bearer "+key;req.Headers["Last-Event-ID"]=after.ToString();
 ThreadPool.QueueUserWorkItem(_=>{string msg="SSE 连接中断";try{using(var res=(HttpWebResponse)req.GetResponse())using(var reader=new StreamReader(res.GetResponseStream(),Encoding.UTF8)){if(!res.ContentType.StartsWith("text/event-stream"))throw new IOException("unexpected response");Ui(()=>{if(gen==generation)status.Text="SSE 已连接，等待提醒。";});string line,data=null;while(gen==generation && (line=reader.ReadLine())!=null){if(line.StartsWith("data:"))data=line.Substring(5).TrimStart();else if(line=="" && data!=null){var n=Decode<Notice>(data);data=null;Invoke(new Action(()=>{if(gen==generation)Accept(n,true);}));}}}}catch(WebException ex){var r=ex.Response as HttpWebResponse;if(r!=null){msg="SSE HTTP "+(int)r.StatusCode;r.Dispose();}}catch(Exception){msg="SSE 接收失败";}Ui(()=>{if(gen!=generation)return;status.Text=msg+"，5 秒后重连。";retry=new System.Windows.Forms.Timer{Interval=5000};retry.Tick+=(o,e)=>{retry.Stop();retry.Dispose();retry=null;Stream(gen);};retry.Start();});});}catch(Exception ex){status.Text="地址无效："+ex.Message;}}
 void Listen(HttpListener l,string key,int gen){while(gen==generation){HttpListenerContext c=null;try{c=l.GetContext();if(c.Request.HttpMethod!="POST"){c.Response.StatusCode=405;continue;}if(c.Request.ContentLength64<1||c.Request.ContentLength64>16384){c.Response.StatusCode=413;continue;}var buf=new byte[(int)c.Request.ContentLength64];int p=0;while(p<buf.Length){int n=c.Request.InputStream.Read(buf,p,buf.Length-p);if(n==0)throw new IOException();p+=n;}if(!Signed(key,buf,c.Request.Headers["X-Sub2API-Signature"])){c.Response.StatusCode=401;continue;}var notice=Decode<Notice>(Encoding.UTF8.GetString(buf));if(notice==null||notice.id<=0||String.IsNullOrEmpty(notice.email)){c.Response.StatusCode=400;continue;}Invoke(new Action(()=>{if(gen!=generation)throw new IOException();Accept(notice,false);}));c.Response.StatusCode=204;}catch{if(gen!=generation)return;if(c!=null)c.Response.StatusCode=500;}finally{if(c!=null)try{c.Response.Close();}catch{}}}}
 void Accept(Notice n,bool stream){if(n==null||n.id<=0)throw new IOException("invalid event");if(!cfg.Recent.Contains(n.id) && !(stream && n.id<=cfg.Cursor)){Popup(n);cfg.Recent.Add(n.id);if(cfg.Recent.Count>4096)cfg.Recent.RemoveAt(0);}if(stream)cfg.Cursor=Math.Max(cfg.Cursor,n.id);Store(cfg);}
 void Popup(Notice n){SystemSounds.Exclamation.Play();var f=new Form{Text=n.is_test?"Z30 · 测试提醒":"Z30 · 大户余额低于阈值",TopMost=true,Size=new Size(395,175),StartPosition=FormStartPosition.CenterScreen,Font=Font};var body=new Label{Dock=DockStyle.Fill,Padding=new Padding(16),Text=String.Format("{0}\n当前余额：{1:C4} USD\n提醒阈值：{2:C4} USD",n.email,n.balance,n.threshold)};var ok=new Button{Dock=DockStyle.Bottom,Text="知道了"};ok.Click+=(o,e)=>f.Close();f.Controls.Add(body);f.Controls.Add(ok);f.Show();}
 [STAThread] static int Main(string[] args){ServicePointManager.SecurityProtocol=SecurityProtocolType.Tls12;
 if(args.Length==1 && args[0]=="--self-test"){var b=Encoding.UTF8.GetBytes("{\"id\":1,\"email\":\"fixture\",\"balance\":8,\"threshold\":10}");var h="sha256="+BitConverter.ToString(Sign("test",b)).Replace("-","").ToLowerInvariant();return Signed("test",b,h)&&!Signed("other",b,h)&&Decode<Notice>(Encoding.UTF8.GetString(b)).balance==8?0:1;}
 using(var mutex=new Mutex(false,@"Local\Z30BalanceReminder")){if(!mutex.WaitOne(0))return 2;
 if(args.Length==1 && args[0]=="--pair-stdin"){string t=Console.ReadLine();if(t==null||!System.Text.RegularExpressions.Regex.IsMatch(t,"^[a-f0-9]{64}$")||File.Exists(file))return 3;Store(new Config{Token=t});return 0;}
 Application.EnableVisualStyles();Application.SetCompatibleTextRenderingDefault(false);Application.Run(new Reminder());return 0;}}
}}
