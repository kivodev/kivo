using System;
using System.Collections.Generic;
using System.Linq;
using Newtonsoft.Json.Linq;
using UnityEngine;
using UnityEngine.UI;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    public sealed partial class Cinema
    {
        string section="Home";
        readonly Dictionary<string,Texture2D> symbols=new();

        // Draw the Kivo mark from shared/brand/mark.svg and a matching set of line icons.
        RawImage Icon(string name,float x,float y,float size,Color color)
        {
            if (!symbols.TryGetValue(name,out var icon))
            {
                const int n=128;
                icon=new Texture2D(n,n,TextureFormat.RGBA32,true) { wrapMode=TextureWrapMode.Clamp };
                var pixels=new Color32[n*n];
                void Path(params float[] points)
                {
                    for (int k=2;k<points.Length;k+=2)
                    {
                        var a=new Vector2(points[k-2],points[k-1]);
                        var d=new Vector2(points[k],points[k+1])-a;
                        for (int j=0;j<n;j++)
                            for (int i=0;i<n;i++)
                            {
                                var p=new Vector2(i,j)*(24f/n)-a;
                                float u=Mathf.Clamp01(Vector2.Dot(p,d)/Mathf.Max(.01f,d.sqrMagnitude));
                                if ((p-u*d).sqrMagnitude<.94f) pixels[(n-1-j)*n+i]=Color.white;
                            }
                    }
                }
                void Circle(float cx,float cy,float radius)
                {
                    for (int j=0;j<n;j++)
                        for (int i=0;i<n;i++)
                            if (Mathf.Abs(Vector2.Distance(new Vector2(i,j)*(24f/n),new Vector2(cx,cy))-radius)<.98f)
                                pixels[(n-1-j)*n+i]=Color.white;
                }
                void Arc(float from,float to)
                {
                    for (int j=0;j<n;j++)
                        for (int i=0;i<n;i++)
                        {
                            var p=new Vector2(i,j)*(24f/n)-new Vector2(12,13);
                            float a=Mathf.Repeat(Mathf.Atan2(-p.y,p.x)*Mathf.Rad2Deg-from,360);
                            if (Mathf.Abs(p.magnitude-9)<.85f && a<to-from) pixels[(n-1-j)*n+i]=Color.white;
                        }
                }
                void Wedge(float x0,float x1)
                {
                    for (int j=0;j<n;j++)
                        for (int i=0;i<n;i++)
                        {
                            float u=(i*(24f/n)-x0)/(x1-x0);
                            if (u>=0 && Mathf.Abs(j*(24f/n)-12)<=9*(1-u)) pixels[(n-1-j)*n+i]=Color.white;
                        }
                }
                switch (name)
                {
                    case "Play": Wedge(6,21); break;
                    case "Pause": for(int k=0;k<3;k++) { Path(7+k*.8f,5,7+k*.8f,19); Path(15.4f+k*.8f,5,15.4f+k*.8f,19); } break;
                    case "Rewind": Arc(-215,85); Path(12.8f,4,15.6f,1.2f); Path(12.8f,4,15.6f,6.8f); break;
                    case "Forward": Arc(95,395); Path(11.2f,4,8.4f,1.2f); Path(11.2f,4,8.4f,6.8f); break;
                    case "Next": Wedge(4,16); Path(19,4,19,20); break;
                    case "Tracks": Path(2,5,22,5,22,19,2,19,2,5); Path(6,11,10,11); Path(14,11,18,11); Path(6,15,13,15); Path(17,15,18,15); break;
                    case "Chapters": Path(3,5,21,5); Path(3,12,21,12); Path(3,19,12,19); break;
                    case "Volume": Path(3,9,7,9,12,4,12,20,7,15,3,15,3,9); Path(16,9,17,12,16,15); Path(19,6,21,12,19,18); break;
                    case "Exit": Path(5,5,19,19); Path(19,5,5,19); break;
                    case "Check": Path(4,13,9,18,20,6); break;
                    case "Back": Path(15,5,8,12,15,19); break;
                    case "Forth": Path(9,5,16,12,9,19); break;
                    case "Down": Path(5,9,12,16,19,9); break;
                    case "Sort": Path(7,4,7,20); Path(3,16,7,20,11,16); Path(14,6,22,6); Path(14,12,20,12); Path(14,18,17,18); break;
                    case "More": for(int k=5;k<=19;k+=7) Circle(k,12,1); break;
                    case "Movies": Path(3,4,21,4,21,20,3,20,3,4); Path(8,4,8,20); Path(16,4,16,20); Path(3,12,8,12); Path(16,12,21,12); break;
                    case "TV": Path(2,7,22,7,22,20,2,20,2,7); Path(8,2,12,7,16,2); break;
                    case "Watchlist": Path(6,3,18,3,18,21,12,16,6,21,6,3); break;
                    case "Plus": Path(12,4,12,20); Path(4,12,20,12); break;
                    case "Kivo":
                        for(int j=0;j<n;j++)
                            for(int i=0;i<n;i++)
                            {
                                float u=i*.5f+1.5f,v=j*.5f;
                                if (v<10 || v>54) continue;
                                if (u>=12 && u<=23) pixels[(n-1-j)*n+i]=Accent;
                                if (u>=27 && u+v<=58) pixels[(n-1-j)*n+i]=Hex(0xc5ceff);
                                if (u+v>=65 && u-v>=-11 && u-v<=7) pixels[(n-1-j)*n+i]=Hex(0x5b6cf0);
                            }
                        break;
                    case "Search": Circle(10,10,7); Path(15,15,21,21); break;
                    case "Home": Path(2,11,12,3,22,11,20,11,20,21,15,21,15,14,9,14,9,21,4,21,4,11,2,11); break;
                    case "Libraries": Path(3,4,3,20); Path(8,4,8,20); Path(13,4,13,20); Path(17,4,21,20); break;
                    case "Lists": for(int k=5;k<=19;k+=7){ Path(3,k,4,k); Path(9,k,21,k); } break;
                    case "Room": Path(2,4,22,4,22,17,2,17,2,4); Path(9,21,15,21); break;
                    case "Account": Circle(12,8,4); Path(4,21,4,19,6,16,9,15,15,15,18,16,20,19,20,21); break;
                }
                icon.SetPixels32(pixels);
                icon.Apply(true,true);
                symbols[name]=icon;
            }
            var art=panel.Art(x,y,size,size);
            art.texture=icon;
            art.color=color;
            art.enabled=true;
            return art;
        }

        readonly List<JToken> libraries=new();
        string user;

        static string LibraryIcon(JToken library) => (string)library["kind"] switch { "movies"=>"Movies","shows"=>"TV",_=>"Libraries" };

        // The rail lists the libraries themselves. It fills in when they arrive.
        async void LoadLibraries()
        {
            var cancel=artSession.Token;
            try
            {
                var data=await api.Send("GET","libraries",null,cancel);
                if (cancel.IsCancellationRequested) return;
                libraries.Clear();
                libraries.AddRange(data["items"].Where(l=>(string)l["kind"]!="audiobooks"));
                if (panel.HasRail && panel.Dismiss==null) Rail();
            }
            catch (Exception e) { Debug.LogWarning("Kivo libraries unavailable: "+e.GetType().Name); }
        }

        void Rail()
        {
            panel.Sidebar(()=>
            {
                panel.Box(0,20,RailWidth,820,Hex(0x15171d));
                Icon("Kivo",24,42,76,Color.white);
                panel.Label("Kivo",109,44,168,68,42,bold:true);
                int y=138;
                void Link(string key,string label,string icon,Action action)
                {
                    bool on=key==section;
                    panel.Area(15,y,272,70,on?Hex(0x303652):Hex(0x15171d),_=>action());
                    var color=on?Hex(0xc5ceff):Hex(0xd0d4de);
                    Icon(icon,33,y+18,34,color);
                    panel.Label(label,82,y,201,70,29,color,bold:on);
                    y+=76;
                }
                void Go(string name,Action page)
                {
                    history.Clear();
                    history.Push(Home);
                    section=name;
                    page();
                }
                Link("Search","Search","Search",()=>Go("Search",()=>KeyboardPage("Search",()=>
                {
                    if (query.Trim().Length>0) Push(Search);
                })));
                Link("Home","Home","Home",Home);
                var pinned=libraries.Where(l=>(bool?)l["pinned"]!=false).Take(3).ToList();
                foreach (var library in pinned)
                {
                    string id=(string)library["id"];
                    Link(id,(string)library["name"],LibraryIcon(library),()=>Go(id,()=>Shelf(library,false,0)));
                }
                if (pinned.Count==0 || pinned.Count<libraries.Count)
                    Link("Libraries",pinned.Count==0?"Libraries":"All libraries","Libraries",()=>Go("Libraries",()=>Sources(false)));
                Link("Lists","Lists","Lists",()=>Go("Lists",()=>Sources(true)));
                panel.Box(28,y+4,246,2,Hex(0x3a3f4d));
                y+=16;
                Link("Room","Room","Room",()=>Go("Room",Settings));
                Link("Account","Account","Account",()=>Go("Account",Account));
            });
        }

        // Back always sits at the top left, with the page's name beside it.
        int Top(string title,int width=900)
        {
            int x=44;
            if (history.Count>0)
            {
                panel.Last(panel.Area(40,24,146,72,Tile,_=>Back()));
                Icon("Back",52,43,34,Color.white);
                panel.Label("Back",94,26,86,68,30,bold:true);
                x=214;
            }
            if (title!=null) panel.Label(title,x,20,width,80,46,bold:true);
            return x;
        }

        // A short list of choices that opens over the page.
        void Menu(int x,int y,int w,params (string label,bool on,Action act)[] rows) => panel.Popup(()=>
        {
            panel.Solid(x-3,y-3,w+6,rows.Length*68+22,Hex(0x4a5168));
            panel.Solid(x,y,w,rows.Length*68+16,Bar);
            for (int i=0;i<rows.Length;i++)
            {
                var act=rows[i].act;
                Row(rows[i].label,x+8,y+11+i*68,w-16,rows[i].on,()=>{ panel.Dismiss?.Invoke(); act(); });
            }
        });

        void Account()
        {
            Begin(Account);
            Header("Account");
            panel.Box(54,176,132,132,Tile);
            Icon("Account",84,206,72,Hex(0xc5ceff));
            var name=panel.Label(user??"",214,176,1160,72,44,bold:true);
            panel.Label(api.Server,214,244,1160,58,31,Muted);
            if (temporaryLogin) panel.Label("This sign-in lasts until you quit.",54,344,1310,60,30,Muted);
            panel.Button("Sign out",54,430,300,()=>panel.Popup(()=>
            {
                panel.Solid(367,267,706,306,Hex(0x4a5168));
                panel.Solid(370,270,700,300,Bar);
                panel.Label("Sign out of Kivo on this headset?",410,300,620,100,36,null,TextAnchor.MiddleCenter,true);
                panel.Button("Cancel",410,446,300,()=>panel.Dismiss?.Invoke());
                panel.Button("Sign out",730,446,300,Logout,true);
            }));
            if (user==null) Who(name);
        }

        // Read again with Home, as autoplay can be changed in another app.
        async void Who(Text name=null)
        {
            var cancel=artSession.Token;
            try
            {
                var me=await api.Send("GET","users/me",null,cancel);
                if (cancel.IsCancellationRequested) return;
                user=(string)me["username"];
                upNext.Enabled=(bool?)me["playback"]?["autoplayNext"]!=false;
                if (name) name.text=user;
            }
            catch (UnauthorizedAccessException) { if (!cancel.IsCancellationRequested) ForgetSession(); }
            catch (Exception e) { Debug.LogWarning("Kivo account unavailable: "+e.GetType().Name); }
        }
    }
}
