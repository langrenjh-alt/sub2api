using System;
using System.Collections.Generic;
using System.Drawing;
using System.Windows.Forms;

namespace Z30 {
public sealed partial class Reminder {
    Panel overview,connections,tabLineA,tabLineB,statusLight;
    Button overviewTab,connectionTab;
    Label durationCaption;
    ComboBox length;
    readonly Queue<Notice> pending=new Queue<Notice>();
    AlertWindow alert;
    void BuildDashboard(){
        Text="Z30 · 大户余额提醒";Icon=Icon.ExtractAssociatedIcon(Application.ExecutablePath);
        Font=Tide.F(10);AutoScaleDimensions=new SizeF(96,96); AutoScaleMode=AutoScaleMode.Dpi;
        BackColor=Tide.Paper;StartPosition=FormStartPosition.CenterScreen;ClientSize=new Size(650,500);
        FormBorderStyle=FormBorderStyle.Sizable;MinimumSize=new Size(480,390);MaximizeBox=false;
        var scroll=new Panel{Dock=DockStyle.Fill,AutoScroll=true,BackColor=Tide.Paper};Controls.Add(scroll);
        var canvas=Tide.Box(scroll,0,0,650,500,Tide.Paper);
        scroll.Resize+=(o,e)=>{if(scroll.DisplayRectangle.Width>=canvas.Width)canvas.Left=Math.Max(0,(scroll.ClientSize.Width-canvas.Width)/2);};
        var hero=Tide.Box(canvas,0,0,650,126,Tide.Deep);
        hero.Controls.Add(new SignalArt(ChartMode.Coast){Bounds=new Rectangle(390,0,260,126)});
        Tide.Text(hero,"Z30   /   SIGNAL DESK",24,12,338,22,9,Tide.Mint,true,true);
        Tide.Text(hero,"大户余额提醒",22,36,352,48,23,Color.White,true);
        Tide.Text(hero,"当余额跌破阈值，桌面将响起专属提示。",25,86,360,24,10,Tide.C("#C4DFD0"));
        overviewTab=Tide.Button(canvas,"提醒偏好",24,136,100,36,false,(o,e)=>SelectTab(false));
        connectionTab=Tide.Button(canvas,"连接设置",130,136,100,36,false,(o,e)=>SelectTab(true));
        foreach(var b in new[]{overviewTab,connectionTab}){b.FlatAppearance.BorderSize=0;b.BackColor=Tide.Paper;}
        Tide.Line(canvas,24,175,602);tabLineA=Tide.Box(canvas,34,173,80,3,Tide.Green);tabLineB=Tide.Box(canvas,140,173,80,3,Tide.Green);
        overview=Tide.Box(canvas,24,189,602,254,Color.White);
        connections=Tide.Box(canvas,24,189,602,254,Color.White);
        BuildMusic();BuildConnections();
        Tide.Line(canvas,24,452,602);statusLight=Tide.Box(canvas,27,470,8,8,Tide.Muted);
        status.Bounds=new Rectangle(45,457,460,34);status.TextAlign=ContentAlignment.MiddleLeft;status.AutoEllipsis=true;
        status.Font=Tide.F(9);status.ForeColor=Tide.Muted;status.AccessibleName="连接状态";canvas.Controls.Add(status);
        status.TextChanged+=(o,e)=>{statusLight.BackColor=status.Text.Contains("已连接")||status.Text.Contains("监听中")?Tide.Green:Tide.C("#AD7419");};
        Tide.Button(canvas,"收至托盘",522,457,104,32,false,(o,e)=>Hide());
        SelectTab(false);
    }
    void BuildMusic(){
        var o=overview;
        Tide.Text(o,"01    /    原创提醒曲",18,10,340,20,9,Tide.Green,true);
        var record=new SignalArt(ChartMode.Record){Bounds=new Rectangle(18,43,140,91),AccessibleName="雾港来信唱片封面"};o.Controls.Add(record);
        Tide.Text(o,"雾港来信",179,39,380,38,18,Tide.Ink,true);
        Tide.Text(o,"FOG SIGNAL     /     80 BPM",181,79,390,18,9,Tide.Green,true,true);
        Tide.Text(o,"钢片琴领奏，马林巴应答，和弦在下方铺开。",180,105,412,25,10,Tide.Muted);
        Tide.Line(o,18,150,566);
        Tide.Text(o,"播放时长",18,164,145,24,11,Tide.Ink,true);
        length=new ComboBox{Bounds=new Rectangle(18,195,165,30),DropDownStyle=ComboBoxStyle.DropDownList,Font=Tide.F(10),AccessibleName="提醒音乐时长"};
        length.Items.AddRange(new object[]{"24 秒 · 简短","48 秒 · 完整","96 秒 · 两遍"});
        length.SelectedIndex=cfg.SoundSeconds==24?0:cfg.SoundSeconds==96?2:1;o.Controls.Add(length);
        durationCaption=Tide.Text(o,"乐曲结束后，提醒仍会保留至确认。",200,191,249,35,9,Tide.Muted);
        length.SelectedIndexChanged+=(s,e)=>{
            int previous=cfg.SoundSeconds;cfg.SoundSeconds=new[]{24,48,96}[length.SelectedIndex];
            try{Store(cfg);}catch(Exception){cfg.SoundSeconds=previous;status.Text="时长保存失败，请检查本机配置目录。";}
        };
        Tide.Button(o,"试听提醒",465,185,119,44,true,(s,e)=>{
            if(alert!=null){alert.Activate();return;}
            Popup(new Notice{email="示例用户 · 本机试听",balance=8,threshold=10,is_test=true});
        });
    }
    void BuildConnections(){
        var p=connections;
        Tide.Text(p,"02    /    接收通道",18,8,400,20,9,Tide.Green,true);
        Tide.Text(p,"SSE 地址",18,35,320,23,10,Tide.Ink,true);
        Tide.Text(p,"配对令牌",363,35,205,23,10,Tide.Ink,true);
        Field(p,endpoint,"SSE 地址",cfg.Endpoint,18,62,328,false);
        Field(p,token,"专用只读令牌",cfg.Token,363,62,221,true);
        Tide.Text(p,"从管理后台「大户余额提醒」复制配对信息。",18,93,550,22,9,Tide.Muted);
        Tide.Line(p,18,126,566);
        hook.Bounds=new Rectangle(18,144,328,28);hook.Text="同时接收签名 Webhook";hook.Checked=cfg.Webhook;hook.ForeColor=Tide.Ink;hook.Font=Tide.F(10,true);p.Controls.Add(hook);
        Tide.Text(p,"127.0.0.1:18771/balance-alert/",18,174,334,22,9,Tide.Muted,false,true);
        Tide.Text(p,"Webhook 签名密钥",363,143,214,23,10,Tide.Ink,true);Field(p,secret,"Webhook 签名密钥",cfg.Secret,363,171,221,true);
        secret.Enabled=hook.Checked;hook.CheckedChanged+=(s,e)=>secret.Enabled=hook.Checked;
        Tide.Button(p,"保存并连接",459,211,125,34,true,(s,e)=>Save());
    }
    static void Field(Control p,TextBox b,string name,string value,int x,int y,int w,bool password){
        b.AccessibleName=name;b.Bounds=new Rectangle(x,y,w,28);b.Font=Tide.F(10);b.ForeColor=Tide.Ink;b.BorderStyle=BorderStyle.FixedSingle;b.UseSystemPasswordChar=password;b.Text=value;p.Controls.Add(b);
    }
    void SelectTab(bool more){connections.Visible=more;overview.Visible=!more;tabLineA.Visible=!more;tabLineB.Visible=more;overviewTab.ForeColor=more?Tide.Muted:Tide.Green;connectionTab.ForeColor=more?Tide.Green:Tide.Muted;}
    void Popup(Notice n){
        if(exiting)return;
        if(alert!=null){
            pending.Enqueue(n);
            alert.Waiting=pending.Count;return;
        }
        var w=new AlertWindow(n,cfg.SoundSeconds);alert=w;
        w.FormClosed+=(s,e)=>{alert=null;if(pending.Count>0&&!exiting)BeginInvoke(new Action(()=>{if(!exiting&&pending.Count>0)Popup(pending.Dequeue());}));};
        w.Show();
    }
}
internal sealed class AlertWindow:Form {
    readonly Soundtrack tune=new Soundtrack();readonly Timer heartbeat=new Timer{Interval=200};Button mute,ack;Label playing;readonly int seconds;
    internal int Waiting{set{ack.Text=value>0?"确认 · 下一条 ("+value+")":"确认提醒";}}
    internal AlertWindow(Notice n,int duration){
        seconds=duration==24||duration==96?duration:48;Text=n.is_test?"Z30 · 测试提醒":"Z30 · 余额低于阈值";
        AutoScaleDimensions=new SizeF(96,96);AutoScaleMode=AutoScaleMode.Dpi;
        BackColor=Tide.Paper;Font=Tide.F(10);ClientSize=new Size(468,316);TopMost=true;
        Icon=Icon.ExtractAssociatedIcon(Application.ExecutablePath);FormBorderStyle=FormBorderStyle.FixedDialog;MinimizeBox=false;MaximizeBox=false;StartPosition=FormStartPosition.CenterScreen;
        var head=Tide.Box(this,0,0,468,98,Tide.Deep);head.Controls.Add(new SignalArt(ChartMode.Coast){Bounds=new Rectangle(294,0,174,98)});
        Tide.Text(head,n.is_test?"Z30   /   TEST SIGNAL":"Z30   /   BALANCE SIGNAL",22,12,268,20,9,Tide.Gold,true,true);
        Tide.Text(head,n.is_test?"余额提醒 · 测试":"余额低于阈值",20,35,270,48,21,Color.White,true);
        Tide.Text(this,n.email,23,105,420,29,12,Tide.Ink,true);
        var amounts=Tide.Box(this,22,143,424,77,Color.White);Tide.Money(amounts,"当前余额 · USD",n.balance,15,4,Tide.C("#9B511B"));Tide.Box(amounts,212,14,1,49,Tide.Edge);Tide.Money(amounts,"提醒阈值 · USD",n.threshold,230,4,Tide.Ink);
        playing=Tide.Text(this,"",22,226,422,27,10,Tide.Muted);
        mute=Tide.Button(this,"立即静音",22,263,113,38,false,(o,e)=>Silence("已静音 · 提醒将保留至确认"));
        ack=Tide.Button(this,"确认提醒",303,263,143,38,true,(o,e)=>Close());AcceptButton=ack;CancelButton=ack;
        Shown+=(o,e)=>{if(tune.Start(seconds)){UpdateClock();heartbeat.Start();}else Silence("音频设备不可用 · 提醒将保留至确认");};
        heartbeat.Tick+=(o,e)=>{tune.Tick();if(tune.Playing)UpdateClock();else Silence("播放完毕 · 提醒将保留至确认");};
        FormClosed+=(o,e)=>{heartbeat.Stop();heartbeat.Dispose();tune.Dispose();};
    }
    void UpdateClock(){playing.Text="雾港来信  /  正在播放     "+TimeSpan.FromSeconds(tune.Remaining).ToString(@"mm\:ss");}
    void Silence(string s){heartbeat.Stop();tune.Dispose();playing.Text=s;mute.Enabled=false;}
}
}
