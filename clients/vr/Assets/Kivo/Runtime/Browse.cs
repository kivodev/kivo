using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using UnityEngine;
using UnityEngine.UI;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    public sealed partial class Cinema
    {
        const int Batch = 70;
        static string Escape(string text) => Uri.EscapeDataString(text);
        static IEnumerable<JToken> Videos(JToken works) =>
            works.Where(w => (string)w["kind"] != "book");

        async void Read(Action reload, string path, Action<JObject> render, object body = null, string method = "GET")
        {
            Begin(reload);
            var cancel = page.Token;
            panel.Label("Loading…",64,350,1300,88,40,Muted);
            Top(null);
            try
            {
                // Leaving a movie saves the place first, so the page that follows shows it.
                if (!stopping.IsCompleted) await Task.WhenAny(stopping,Task.Delay(2000));
                var data = await api.Send(method,path,body,cancel);
                if (cancel.IsCancellationRequested) return;
                panel.Clear();
                panel.Box(0,0,Width,Height,Ink);
                render(data);
            }
            catch (UnauthorizedAccessException) { if (!cancel.IsCancellationRequested) ForgetSession(); }
            catch (Exception e)
            {
                if (cancel.IsCancellationRequested) return;
                Debug.LogWarning("Kivo page failed: "+e.GetType().Name);
                Message("Couldn’t load this page.",reload);
                if (history.Count==0) panel.Button("Sign out",385,454,250,Logout);
            }
        }

        void Home() => Home(0);
        void Home(int first)
        {
            history.Clear();
            section="Home";
            LoadLibraries();
            Who();
            Read(Home,"home",data=>
            {
                homeRead=changes;
                var rows=data["rows"].Where(r=>Videos(r["items"]).Any()).ToList();
                HomeRows(rows,Math.Min(first,Math.Max(0,rows.Count-2)));
            });
        }
        int homeRead;

        void HomeRows(List<JToken> rows,int first)
        {
            Begin(()=>{ if (homeRead==changes) HomeRows(rows,first); else Home(first); });
            Rail();
            if (rows.Count==0) { Empty(); return; }
            for (int rowIndex=first;rowIndex<Math.Min(first+2,rows.Count);rowIndex++)
            {
                var row=rows[rowIndex];
                bool wide=(string)row["kind"]=="continueWatching";
                string name=(string)row["list"]?["name"] ?? (wide?"Continue watching":"New in "+row["library"]?["name"]);
                int y=17+(rowIndex-first)*394;
                var items=Videos(row["items"]).ToList();
                panel.Label(name,42,y,1080,65,39,bold:true);
                int count=wide?4:7;
                for (int i=0;i<Math.Min(items.Count,count);i++)
                {
                    var work=items[i];
                    int x=40+i*(wide?340:194),w=wide?324:178,h=wide?182:234,top=y+78;
                    if (!wide) { Poster(work,x,top,w,h); continue; }
                    panel.Area(x,top,w,h+8,Tile,_=>Push(()=>Detail((string)work["id"])));
                    var missing=panel.Label(Title(work),x+10,top+6,w-20,h-12,27,Muted,TextAnchor.MiddleCenter);
                    Fill(panel.Art(x+4,top+4,w-8,h),missing,work,()=>true,true);
                    var label=panel.Label("",x+1,top+h+13,w-2,39,26,null,TextAnchor.MiddleLeft,true);
                    label.text=ShortTitle(label,Title(work));
                    Progress(work,x,top,w,h);
                    long pos=(long?)work["userState"]?["positionMs"]??0,total=(long?)work["durationMs"]??0;
                    panel.Label(total>pos?$"{Math.Ceiling((total-pos)/60000d)} min left":"Resume",x,top+h+54,w,38,25,Muted);
                }
                panel.Button("View all",1180,y,212,()=>Push(()=>
                {
                    if (row["library"]!=null) Shelf(row["library"],false,1);
                    else if (row["list"]!=null) Shelf(row["list"],true,0);
                    else ShowGrid(new Catalog(name,items));
                }),false,65);
            }
            void Shift(int delta)
            {
                int n=Mathf.Clamp(first+delta,0,Math.Max(0,rows.Count-2));
                if (first!=n) HomeRows(rows,n);
            }
            scroll=Shift;
            prev=()=>Shift(-1);
            next=()=>Shift(1);
            if (rows.Count>2) ScrollBar(1404,17,826,first,rows.Count-2,2f/rows.Count,to=>Shift(to-first));
            if (temporaryLogin) panel.Label("This sign-in lasts until you quit.",40,814,970,40,25,Muted);
        }

        // A cover with its name under it, on two lines when it needs them.
        void Poster(JToken work,int x,int y,int w,int h)
        {
            panel.Area(x,y,w,h+8,Tile,_=>Push(()=>Detail((string)work["id"])));
            var missing=panel.Label(Title(work),x+10,y+6,w-20,h-12,27,Muted,TextAnchor.MiddleCenter);
            Fill(panel.Art(x+4,y+4,w-8,h),missing,work,()=>true);
            Progress(work,x,y,w,h);
            var label=panel.Label("",x+1,y+h+12,w-2,64,24,null,TextAnchor.UpperLeft,true);
            label.resizeTextForBestFit=false;
            label.text=TwoLines(label,Title(work));
        }

        void Progress(JToken work,int x,int y,int w,int h)
        {
            long pos=(long?)work["userState"]?["positionMs"]??0,total=(long?)work["durationMs"]??0;
            if (pos<=0 || total<=0) return;
            panel.Box(x+12,y+h-15,w-24,7,Ink);
            panel.Box(x+12,y+h-15,(w-24)*Mathf.Clamp01((float)pos/total),7,Accent);
        }

        static string TwoLines(Text label,string title)
        {
            var settings=label.GetGenerationSettings(new Vector2(label.rectTransform.sizeDelta.x,0));
            var layout=label.cachedTextGeneratorForLayout;
            float max=label.rectTransform.sizeDelta.y*label.pixelsPerUnit;
            if (layout.GetPreferredHeight(title,settings)<=max) return title;
            int end=title.Length;
            while (end>1 && layout.GetPreferredHeight(title.Substring(0,end).TrimEnd()+"…",settings)>max) end--;
            if (char.IsHighSurrogate(title[end-1])) end--;
            return title.Substring(0,end).TrimEnd()+"…";
        }

        // Drag it, or point and press. The stick scrolls too.
        void ScrollBar(int x,int y,int h,int at,int last,float share,Action<int> go)
        {
            panel.Area(x,y,30,h,Tile,null,vertical:true,drag:(f,_)=>go(Mathf.RoundToInt(last*f)));
            float length=Mathf.Max(60,h*share);
            panel.Box(x+7,y+(h-length)*at/last,16,length,Accent);
        }

        void Sources(bool lists) => Read(()=>Sources(lists),lists?"lists?previews=true":"libraries",data=>
        {
            var tiles=new List<(JToken,string,string)>();
            foreach (var source in data["items"].OrderByDescending(s=>(bool?)s["builtIn"]==true))
            {
                string kind=(string)source["kind"];
                if (kind=="audiobooks") continue;
                int? count=(int?)source["workCount"];
                string noun=kind=="movies"?"movie":kind=="shows"?"show":kind=="videos"?"video":"title";
                tiles.Add((source,lists?(bool?)source["builtIn"]==true?"Watchlist":"Lists":LibraryIcon(source),
                    count==null?"":$"{count:N0} {noun}{(count==1?"":"s")}"));
            }
            SourceTiles(lists,tiles,0);
        });

        void SourceTiles(bool lists,List<(JToken source,string icon,string count)> tiles,int row)
        {
            Begin(()=>SourceTiles(lists,tiles,row));
            Header(lists?"Lists":"Libraries");
            if (tiles.Count==0) { Empty(lists?"No lists yet":"No libraries"); return; }
            int last=Math.Max(0,(tiles.Count+2)/3-2);
            for (int i=row*3;i<Math.Min(tiles.Count,row*3+6);i++)
            {
                var (source,icon,count)=tiles[i];
                int x=40+i%3*452,y=126+(i/3-row)*362;
                panel.Area(x,y,436,342,Tile,_=>Push(()=>Shelf(source,lists,0)));
                panel.Box(x+8,y+8,420,212,Hex(0x1b1e26));
                var empty=Icon(icon,x+182,y+78,72,Hex(0x4a5168));
                Icon(icon,x+22,y+252,44,Hex(0xc5ceff));
                panel.Label((string)source["name"],x+84,y+232,340,50,32,bold:true);
                panel.Label(count,x+84,y+282,340,42,26,Muted);
                Covers(source,lists,x+8,y+8,empty);
            }
            if (last==0) return;
            void Show(int to)
            {
                to=Mathf.Clamp(to,0,last);
                if (to!=row) SourceTiles(lists,tiles,to);
            }
            scroll=by=>Show(row+by);
            ScrollBar(1404,126,704,row,last,2f/(last+2),Show);
        }

        // Three covers from inside. A library's are its newest.
        async void Covers(JToken source,bool list,int x,int y,RawImage empty)
        {
            var cancel=page.Token;
            try
            {
                var works=source["previewWorks"];
                if (!list && works==null)
                {
                    var data=await api.Send("POST","works/query",new { libraryId=(string)source["id"], query=new {
                        kinds=new[] { TopKind(source) }, sort=new[] { new { field="addedAt", direction="desc" } } },offset=0,limit=3 },cancel);
                    if (cancel.IsCancellationRequested) return;
                    source["previewWorks"]=works=data["items"];
                }
                if (works==null) return;
                int i=0;
                foreach (var work in Videos(works).Take(3))
                {
                    empty.enabled=false;
                    var none=panel.Label(Title(work),x+i*141+6,y+6,126,200,22,Muted,TextAnchor.MiddleCenter);
                    Fill(panel.Art(x+i*141,y,138,212),none,work,()=>true);
                    i++;
                }
            }
            catch (Exception e) { if (!cancel.IsCancellationRequested) Debug.LogWarning("Kivo covers unavailable: "+e.GetType().Name); }
        }

        static string TopKind(JToken library) => (string)library["kind"] switch { "shows"=>"series","movies"=>"movie",_=>"video" };

        void Shelf(JToken source,bool list,int order)
        {
            string id=(string)source["id"];
            var fields=new[] { "title","addedAt","rating" };
            var shelf=new Catalog((string)source["name"],Array.Empty<JToken>());
            shelf.Fetch=(offset,cancel)=>list
                ? api.Send("GET",$"lists/{id}/works?kind=movie&kind=series&kind=episode&kind=season&kind=video&limit={Batch}&offset={offset}",null,cancel)
                : api.Send("POST","works/query",new { libraryId=id, query=new {
                    kinds=new[] { TopKind(source) }, sort=new[] { new { field=fields[order], direction=order==0?"asc":"desc" } }
                },offset,limit=Batch },cancel);
            if (!list)
            {
                shelf.Order=order;
                shelf.Reorder=to=>Shelf(source,false,to);
            }
            ShowGrid(shelf);
        }

        void Search()
        {
            var term=query.Trim();
            Read(()=>Search(),"search?limit=100&q="+Escape(term),data=>
                ShowGrid(new Catalog(term,Videos(data["works"])) {Search=true}));
        }

        void Empty(string say="No videos here") => panel.Label(say,42,371,1200,96,39,Muted);

        static string Title(JToken work)
        {
            var e = work["episode"];
            return e == null ? (string)work["title"] : $"S{e["seasonNumber"]} E{e["number"]}   {work["title"]}";
        }

        void Paging(int start,int size,bool more,Action<int> go)
        {
            if (start>0)
            {
                prev=()=>go(start-size);
                panel.Button("Previous",42,750,238,prev);
            }
            if (more)
            {
                next=()=>go(start+size);
                panel.Button("Next",1160,750,238,next);
            }
            if (start>0 || more) panel.Label($"Page {start/size+1}",460,750,520,78,30,Muted,TextAnchor.MiddleCenter);
        }

        void Options(string title,List<(string label,bool on,Action action)> items,int offset=0)
        {
            Begin(()=>Options(title,items,offset));
            Header(title);
            int i=0;
            foreach (var option in items.Skip(offset).Take(10))
            {
                int x=42+(i%2)*690,y=150+i/2*115;
                panel.Area(x,y,665,97,option.on?Open:Tile,_=>option.action());
                if (option.on) Icon("Check",x+24,y+32,34,Hex(0xc5ceff));
                panel.Label(option.label,x+78,y+2,565,93,31,option.on?Hex(0xc5ceff):Color.white,bold:true);
                i++;
            }
            if (i==0) Empty("No lists yet");
            Paging(offset,10,offset+10<items.Count,n=>Options(title,items,n));
        }
    }
}
