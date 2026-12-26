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
            public int Total, First, Selected;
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
            public Text Title, Year, Placeholder;
            public JToken Work;
        }

        void ShowGrid(Catalog shelf)
        {
            Begin(()=>ShowGrid(shelf));
            var cancel=page.Token;
            Rail();
            if (section=="Search")
            {
                panel.Label("Search",38,18,198,80,42,bold:true);
                panel.Area(232,21,926,74,Hex(0x191c23),_=>Back());
                panel.Label(shelf.Name,253,21,884,74,33,Muted);
            }
            else panel.Label(shelf.Name,38,18,770,80,46,bold:true);
            if (history.Count>0) panel.Button("Back",1186,21,214,Back,false,72);
            var counter=panel.Label("",38,83,630,38,24,Muted);
            if (shelf.Choose!=null) panel.Button(shelf.Filter,828,21,330,shelf.Choose,false,72);
            var hint=panel.Label("",38,803,1360,49,27,Muted,TextAnchor.MiddleCenter);
            var cards=new Card[Visible];
            for (int i=0;i<Visible;i++)
            {
                int x=35+i%Columns*190, y=127+i/Columns*338;
                int slot=i;
                var c=cards[i]=new Card();
                c.Border=panel.Area(x,y,179,327,Ink,_=>
                {
                    if (c.Work==null) return;
                    shelf.Selected=slot;
                    var id=(string)c.Work["id"];
                    Push(()=>Detail(id));
                },hover:()=>
                {
                    if (c.Work==null) return;
                    c.Border.color=Accent;
                    c.Title.color=Ink;
                    c.Year.color=Ink;
                    var w=c.Work;
                    long ms=(long?)w["durationMs"]??0;
                    hint.text=string.Join("    ·    ",new[] { Title(w),(string)w["year"],ms>0?$"{ms/60000} min":null,
                        (bool?)w["userState"]?["played"]==true?"Watched":null }.Where(v=>!string.IsNullOrEmpty(v)));
                });
                var fallback=panel.Box(x+4,y+4,171,245,Hex(0x1b1e26));
                c.Placeholder=panel.Label("",x+12,y+9,155,235,31,Muted,TextAnchor.MiddleCenter,true);
                c.Cover=panel.Art(x+4,y+4,171,245);
                c.Track=panel.Box(x+4,y+241,171,8,Ink);
                c.Bar=panel.Box(x+4,y+241,171,8,Accent);
                c.Watched=panel.Box(x+143,y+12,22,22,Accent);
                c.Title=panel.Label("",x+5,y+253,169,38,25,null,TextAnchor.MiddleLeft,true);
                c.Year=panel.Label("",x+5,y+287,169,34,23,Muted);
                c.Title.resizeTextMinSize=19;
                foreach(var child in new Graphic[]{fallback,c.Placeholder,c.Cover,c.Track,c.Bar,c.Watched,c.Title,c.Year})
                    child.rectTransform.SetParent(c.Border.rectTransform,true);
                c.Border.gameObject.SetActive(false);
            }

            Image rail=null;
            var thumb=panel.Box(1379,127,19,660,Accent);
            var loading=new HashSet<int>();
            void Paint()
            {
                int start=shelf.First*Columns;
                int end=Math.Min(shelf.Total,start+Visible);
                counter.text=shelf.Total==0?"":$"{start+1} – {end}   /   {shelf.Total:N0}";
                hint.text=temporaryLogin ? "Secure storage unavailable. This sign-in lasts until you quit." : shelf.Total==0 ? "No videos here" : shelf.LastRow>0 ? "Scroll with the right stick    ·    Point at the bar to jump" : "";
                bool scrollable=shelf.LastRow>0;
                rail.enabled=thumb.enabled=scrollable;
                float length=Mathf.Max(44,660f*Visible/Math.Max(Visible,shelf.Total));
                thumb.rectTransform.sizeDelta=new Vector2(19,length);
                thumb.rectTransform.anchoredPosition=new Vector2(1379,-127-(660-length)*shelf.First/Mathf.Max(1,shelf.LastRow));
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
                    c.Year.text=(string)work?["year"]??"";
                    c.Year.color=Muted;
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
            rail=panel.Area(1369,127,39,660,Tile,f=>MoveTo(Mathf.RoundToInt(shelf.LastRow*f)),vertical:true);
            thumb.transform.SetAsLastSibling();
            resetHover=()=>
            {
                foreach (var c in cards) { c.Title.color=Color.white; c.Year.color=Muted; }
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
            panel.Prefer(cards[shelf.Selected].Border);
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
