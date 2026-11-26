using System;
using System.Drawing;
using System.Drawing.Drawing2D;
using System.Windows.Forms;

namespace Z30 {
internal static class Tide {
    internal static readonly Color Paper=C("#F6F7F2"), Ink=C("#153A36"), Muted=C("#48675F"), Edge=C("#D7E0D7"), Green=C("#14735C"), Deep=C("#103B37"), Mint=C("#99DEBD"), Gold=C("#F8BF74"), Sand=C("#FBEBD6");
    internal static Color C(string hex){return ColorTranslator.FromHtml(hex);}
    internal static Font F(float size,bool bold=false,bool latin=false){return new Font(latin?"Segoe UI":"Microsoft YaHei UI",size,bold?FontStyle.Bold:FontStyle.Regular,GraphicsUnit.Point);}
    internal static Label Text(Control parent,string text,int x,int y,int w,int h,float size,Color color,bool bold=false,bool latin=false){
        var l=new Label{Text=text,Bounds=new Rectangle(x,y,w,h),ForeColor=color,BackColor=Color.Transparent,Font=F(size,bold,latin),AutoEllipsis=true,TextAlign=ContentAlignment.MiddleLeft,UseMnemonic=false};parent.Controls.Add(l);return l;
    }
    internal static Button Button(Control parent,string text,int x,int y,int w,int h,bool primary,EventHandler click){
        var b=new Button{Text=text,Bounds=new Rectangle(x,y,w,h),FlatStyle=FlatStyle.Flat,BackColor=primary?Green:Color.White,ForeColor=primary?Color.White:Ink,Font=F(10,true),Cursor=Cursors.Hand,UseVisualStyleBackColor=false};
        b.FlatAppearance.BorderSize=primary?0:1;b.FlatAppearance.BorderColor=Edge;
        b.FlatAppearance.MouseOverBackColor=primary?C("#0B604D"):C("#EAF2E9");
        b.Click+=click;parent.Controls.Add(b);return b;
    }
    internal static Panel Box(Control p,int x,int y,int w,int h,Color color){
        var a=new Panel{Bounds=new Rectangle(x,y,w,h),BackColor=color};p.Controls.Add(a);return a;
    }
    internal static void Line(Control p,int x,int y,int w){Box(p,x,y,w,1,Edge);}
    internal static void Money(Control p,string label,decimal value,int x,int y,Color ink){
        Text(p,label,x,y,175,22,9,Muted);var s="$"+value.ToString("#,##0.00##",System.Globalization.CultureInfo.InvariantCulture);
        Text(p,s,x,y+24,182,40,s.Length>12?14:s.Length>9?17:22,ink,true,true);
    }
}
internal enum ChartMode { Coast,Record }
internal sealed class SignalArt:Control {
    readonly ChartMode mode;
    internal SignalArt(ChartMode m){mode=m;DoubleBuffered=true;TabStop=false;BackColor=Tide.Deep;}
    protected override void OnPaint(PaintEventArgs e){
        base.OnPaint(e);var g=e.Graphics;if(Width<1||Height<1)return;
        g.SmoothingMode=SmoothingMode.AntiAlias;g.ScaleTransform(Width/260f,Height/146f);
        if(mode==ChartMode.Coast){
            using(var beam=new LinearGradientBrush(new Rectangle(0,0,260,146),Color.FromArgb(2,Tide.Gold),Color.FromArgb(54,Tide.Gold),8f))
                g.FillPolygon(beam,new[]{new PointF(189,55),new PointF(0,85),new PointF(0,6)});
            using(var grid=new Pen(Color.FromArgb(27,Tide.Mint),.8f)){
                for(int x=22;x<260;x+=24)g.DrawLine(grid,x,0,x,146);
                for(int y=12;y<146;y+=24)g.DrawLine(grid,0,y,260,y);
            }
            for(int row=0;row<9;row++){
                var pts=new PointF[66];for(int i=0;i<66;i++){float x=i*4;float y=(float)(85+row*6+11*Math.Sin(x/31.0+row*.14)+5*Math.Cos(x/19.0+row*.14));pts[i]=new PointF(x,y);}
                using(var pen=new Pen(Color.FromArgb(80+row*9,Tide.Mint),.9f))g.DrawLines(pen,pts);
            }
            using(var p=new Pen(Tide.Gold,1.5f)){
                g.DrawLine(p,189,39,189,47);g.DrawPolygon(p,new[]{new Point(181,52),new Point(189,46),new Point(197,52)});
                g.DrawRectangle(p,183,53,12,8);g.DrawLine(p,180,63,198,63);
                g.DrawLine(p,184,65,179,89);g.DrawLine(p,194,65,199,91);g.DrawLine(p,181,79,196,79);
            }
            using(var b=new SolidBrush(Tide.Gold))g.FillEllipse(b,186,53,6,6);
        }else{
            g.Clear(Tide.C("#214F47"));
            using(var p=new Pen(Color.FromArgb(120,Tide.Mint),1))for(int i=0;i<12;i++){float r=28+i*5;g.DrawEllipse(p,212-r,73-r,r*2,r*2);}
            using(var b=new SolidBrush(Tide.Gold)){g.FillEllipse(b,200,61,24,24);}
            using(var b=new SolidBrush(Tide.Deep))g.FillEllipse(b,210,71,4,4);
            using(var p=new Pen(Tide.Gold,2)){g.DrawLine(p,18,45,112,45);for(int i=0;i<24;i++){float h=(float)(4+15*Math.Abs(Math.Sin(i*.79)*Math.Cos(i*.24)));g.DrawLine(p,18+i*4,80-h,18+i*4,80+h);}}
        }
    }
}
}
