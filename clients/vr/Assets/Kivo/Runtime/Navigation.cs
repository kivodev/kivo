using System;
using System.Collections.Generic;
using System.Linq;
using Newtonsoft.Json.Linq;
using UnityEngine;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    public sealed partial class Cinema
    {
        string section="Home";
        readonly Dictionary<string,Texture2D> symbols=new();

        // Draw the Kivo mark from shared/brand/mark.svg and a matching set of line icons.
        void Icon(string name,float x,float y,float size,Color color)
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
                switch (name)
                {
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
                    case "Continue": Circle(12,12,9); Path(12,6,12,12,16,14); break;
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
        }

        void Rail()
        {
            panel.Sidebar(()=>
            {
                panel.Box(0,20,RailWidth,820,Hex(0x15171d));
                Icon("Kivo",24,42,76,Color.white);
                panel.Label("Kivo",109,44,168,68,42,bold:true);
                void Link(string label,int y,Action action)
                {
                    bool on=label==section;
                    panel.Area(15,y,272,84,on?Hex(0x303652):Hex(0x15171d),_=>action());
                    var color=on?Hex(0xc5ceff):Hex(0xd0d4de);
                    Icon(label,35,y+24,36,color);
                    panel.Label(label,91,y,185,84,30,color,bold:on);
                }
                void Go(string name,Action page)
                {
                    history.Clear();
                    history.Push(Home);
                    section=name;
                    page();
                }
                Link("Search",148,()=>Go("Search",()=>KeyboardPage("Search",()=>
                {
                    if (query.Trim().Length>0) Push(Search);
                })));
                Link("Home",240,Home);
                Link("Continue",332,()=>Go("Continue",ContinueWatching));
                Link("Libraries",424,()=>Go("Libraries",()=>Sources(false)));
                Link("Lists",516,()=>Go("Lists",()=>Sources(true)));
                panel.Box(32,626,238,2,Hex(0x343843));
                Link("Room",644,()=>Push(Settings));
                Link("Account",736,()=>Push(Account));
            });
        }

        void Account()
        {
            Begin(Account);
            Header("Account");
            panel.Label(api.Server,54,194,1330,90,44,bold:true);
            panel.Label(temporaryLogin?"Sign-in lasts until you quit.":"Signed in to Kivo",54,290,1310,68,32,Muted);
            panel.Button("Recenter",54,510,310,Center);
            panel.Button("Sign out",386,510,310,Logout);
        }

        void ContinueWatching() => Read(ContinueWatching,"home",ContinueGrid);
        void ContinueGrid(JObject data) => ShowGrid(new Catalog("Continue watching",
            data["rows"].Where(r=>(string)r["kind"]=="continueWatching").SelectMany(r=>Videos(r["items"]))));
    }
}
