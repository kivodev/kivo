using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using UnityEngine;
using UnityEngine.UI;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    public sealed partial class Cinema
    {
        const int Columns=7, Rows=2, Visible=Columns*Rows;
        sealed class Catalog
        {
            public readonly string Name;
            public readonly Dictionary<int,JToken> Items=new();
            public int Total, First;
            public string Filter;
            public Action Choose;
            public Func<int,CancellationToken,Task<JObject>> Fetch;

            public Catalog(string name,IEnumerable<JToken> works)
            {
                Name=name;
                foreach(var work in works) Items[Total++]=work;
            }
            public int LastRow => Math.Max(0,(Total+Columns-1)/Columns-Rows);
        }

        sealed class Card
        {
            public Image Border, Bar, Track, Watched;
            public RawImage Cover;
            public Text Title, Placeholder;
            public JToken Work;
        }

        void ShowGrid(Catalog shelf)
        {
            Begin(()=>ShowGrid(shelf));
            var cancel=page.Token;
            panel.Label("Kivo",34,10,150,78,48,Accent,bold:true);
            if (history.Count==0)
            {
                panel.Button("Libraries",190,18,200,()=>Push(()=>Sources(false)),false,65);
                panel.Button("Lists",405,18,155,()=>Push(()=>Sources(true)),false,65);
                panel.Button("Sign out",1215,18,190,Logout,false,65);
            }
            else
            {
                panel.Button("Back",190,18,174,Back,false,65);
                panel.Button("Home",378,18,182,Home,false,65);
                panel.Button("Center",1215,18,190,Center,false,65);
            }
            panel.Button("Search",575,18,175,()=>Push(()=>KeyboardPage("Search",()=>
            {
                if (query.Trim().Length>0) Push(Search);
            })),false,65);
            panel.Button("Room",1030,18,170,()=>Push(Settings),false,65);
            panel.Box(36,98,1368,2,Tile);
            panel.Label(shelf.Name,38,103,710,66,38,bold:true);
            var counter=panel.Label("",750,103,352,66,27,Muted,TextAnchor.MiddleRight);
            if (shelf.Choose!=null) panel.Button(shelf.Filter,1120,106,285,shelf.Choose,false,58);
            var hint=panel.Label("",38,803,1360,49,27,Muted,TextAnchor.MiddleCenter);
            var cards=new Card[Visible];
            for (int i=0;i<Visible;i++)
            {
                int x=35+i%Columns*190, y=175+i/Columns*314;
                var c=cards[i]=new Card();
                c.Border=panel.Area(x,y,179,305,Tile,_=>
                {
                    if (c.Work==null) return;
                    var id=(string)c.Work["id"];
                    Push(()=>Detail(id));
                },hover:()=>
                {
                    if (c.Work==null) return;
                    c.Border.color=Accent;
                    c.Title.color=Ink;
                    var w=c.Work;
                    long ms=(long?)w["durationMs"]??0;
                    hint.text=string.Join("    ·    ",new[] { Title(w),(string)w["year"],ms>0?$"{ms/60000} min":null,
                        (bool?)w["userState"]?["played"]==true?"Watched":null }.Where(v=>!string.IsNullOrEmpty(v)));
                });
                var fallback=panel.Box(x+4,y+4,171,245,Hex(0x1b2236));
                c.Placeholder=panel.Label("",x+12,y+9,155,235,31,Muted,TextAnchor.MiddleCenter,true);
                c.Cover=panel.Art(x+4,y+4,171,245);
                c.Track=panel.Box(x+4,y+241,171,8,Ink);
                c.Bar=panel.Box(x+4,y+241,171,8,Accent);
                c.Watched=panel.Box(x+143,y+12,22,22,Accent);
                c.Title=panel.Label("",x+6,y+250,167,52,25,null,TextAnchor.MiddleCenter,true);
                c.Title.resizeTextMinSize=19;
                foreach(var child in new Graphic[]{fallback,c.Placeholder,c.Cover,c.Track,c.Bar,c.Watched,c.Title})
                    child.rectTransform.SetParent(c.Border.rectTransform,true);
                c.Border.gameObject.SetActive(false);
            }

            Image rail=null;
            var thumb=panel.Box(1379,175,19,619,Accent);
            var loading=new HashSet<int>();
            void Paint()
            {
                int start=shelf.First*Columns;
                int end=Math.Min(shelf.Total,start+Visible);
                counter.text=shelf.Total==0?"":$"{start+1} – {end}   /   {shelf.Total:N0}";
                hint.text=temporaryLogin ? "Secure storage unavailable. This sign-in lasts until you quit." : shelf.Total==0 ? "No videos here" : shelf.LastRow>0 ? "Scroll with either stick    ·    Point at the bar to jump" : "";
                bool scrollable=shelf.LastRow>0;
                rail.enabled=thumb.enabled=scrollable;
                float length=Mathf.Max(44,619f*Visible/Math.Max(Visible,shelf.Total));
                thumb.rectTransform.sizeDelta=new Vector2(19,length);
                thumb.rectTransform.anchoredPosition=new Vector2(1379,-175-(619-length)*shelf.First/Mathf.Max(1,shelf.LastRow));
                for (int i=0;i<Visible;i++)
                {
                    var c=cards[i];
                    bool show=start+i<end;
                    c.Border.gameObject.SetActive(show);
                    if (!show) continue;
                    shelf.Items.TryGetValue(start+i,out var work);
                    c.Work=work;
                    c.Title.text=work==null?"":ShortTitle(c.Title,Title(work));
                    c.Title.color=Color.white;
                    c.Cover.enabled=false;
                    c.Cover.texture=null;
                    c.Placeholder.text=work==null?"…":Title(work);
                    c.Placeholder.enabled=true;
                    long at=(long?)work?["userState"]?["positionMs"]??0;
                    long total=(long?)work?["durationMs"]??0;
                    c.Track.enabled=c.Bar.enabled=at>0 && total>0;
                    c.Bar.rectTransform.sizeDelta=new Vector2(171*Mathf.Clamp01((float)at/Math.Max(1,total)),8);
                    c.Watched.enabled=(bool?)work?["userState"]?["played"]==true;
                    if (work!=null) Fill(c.Cover,c.Placeholder,work,()=>c.Work==work);
                }
                if (shelf.Fetch==null) return;
                for(int n=start/Batch*Batch;n<end+Columns*2 && n<shelf.Total;n+=Batch)
                    if (!shelf.Items.ContainsKey(n) && loading.Add(n)) _=Fetch(n);
            }

            async Task Fetch(int offset)
            {
                try
                {
                    var data=await shelf.Fetch(offset,cancel);
                    if (cancel.IsCancellationRequested) return;
                    var items=(JArray)data["items"];
                    if (offset==0) shelf.Total=(int?)data["total"]??items.Count;
                    int i=offset;
                    foreach (var work in items) shelf.Items[i++]=work;
                    if (items.Count<Batch) shelf.Total=Math.Min(i,shelf.Total);
                    shelf.First=Math.Min(shelf.LastRow,shelf.First);
                    Paint();
                }
                catch (UnauthorizedAccessException) { if (!cancel.IsCancellationRequested) ForgetSession(); }
                catch { if (!cancel.IsCancellationRequested) Message("Couldn’t load this library.",()=>ShowGrid(shelf)); }
                finally { loading.Remove(offset); }
            }
            void MoveTo(int row)
            {
                int target=Mathf.Clamp(row,0,shelf.LastRow);
                if (target==shelf.First) return;
                shelf.First=target;
                Paint();
            }
            rail=panel.Area(1369,175,39,619,Tile,f=>MoveTo(Mathf.RoundToInt(shelf.LastRow*f)),vertical:true);
            thumb.transform.SetAsLastSibling();
            resetHover=()=>
            {
                foreach (var c in cards) if (c.Title.color!=Color.white) c.Title.color=Color.white;
            };
            scroll=amount=>MoveTo(shelf.First+amount);
            prev=()=>scroll(-Rows);
            next=()=>scroll(Rows);
            if (shelf.Fetch!=null && shelf.Total==0)
            {
                hint.text="Loading library…";
                loading.Add(0);
                _=Fetch(0);
            }
            else Paint();
        }

        Action resetHover;
        static string ShortTitle(Text label,string title)
        {
            var settings=label.GetGenerationSettings(Vector2.zero);
            settings.resizeTextForBestFit=false;
            settings.fontSize=21;
            float max=label.rectTransform.rect.width*label.pixelsPerUnit;
            var layout=label.cachedTextGeneratorForLayout;
            if (layout.GetPreferredWidth(title,settings)<=max) return title;
            int end=Math.Min(title.Length,24);
            while (end>1 && layout.GetPreferredWidth(title.Substring(0,end)+"…",settings)>max) end--;
            if (char.IsHighSurrogate(title[end-1])) end--;
            return title.Substring(0,end).TrimEnd()+"…";
        }
    }
}
