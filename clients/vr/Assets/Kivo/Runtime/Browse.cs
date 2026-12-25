using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using UnityEngine;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    public sealed partial class Cinema
    {
        const int PageSize = 5;
        static string Escape(string text) => Uri.EscapeDataString(text);
        static IEnumerable<JToken> Videos(JToken works) =>
            works.Where(w => (string)w["kind"] != "book");

        async void Read(Action reload, string path, Action<JObject> render, object body = null, string method = "GET")
        {
            Begin(reload);
            var cancel = page.Token;
            panel.Label("Loading…",64,350,1300,88,40,Muted);
            if (history.Count > 0) panel.Button("Back",64,474,220,Back);
            try
            {
                var data = await api.Send(method,path,body,cancel);
                if (cancel.IsCancellationRequested) return;
                panel.Clear();
                panel.Box(0,0,Width,Height,Ink);
                render(data);
            }
            catch (UnauthorizedAccessException) { if (!cancel.IsCancellationRequested) Login(); }
            catch { if (!cancel.IsCancellationRequested) Message("Couldn’t load this page.",reload); }
        }

        void Home() => Home(0,0);
        void Home(int row, int offset)
        {
            history.Clear();
            Read(()=>Home(row,offset),"home",data=>
            {
                Header("Home");
                panel.Button("Libraries",42,130,300,()=>Push(()=>Sources(false)));
                panel.Button("Lists",360,130,260,()=>Push(()=>Sources(true)));
                panel.Button("Search",638,130,287,()=>Push(()=>KeyboardPage("Search",()=>
                {
                    if (query.Trim().Length > 0) Push(()=>Search(0));
                })));
                panel.Button("Sign out",1130,130,268,Logout);
                var rows = data["rows"].Where(r=>Videos(r["items"]).Any()).ToList();
                if (rows.Count == 0) { Empty(); return; }
                int i = Mathf.Clamp(row,0,rows.Count-1);
                var current = rows[i];
                string name = (string)current["list"]?["name"] ?? ((string)current["kind"] == "continueWatching"
                    ? "Continue Watching" : "Recently added in " + current["library"]?["name"]);
                panel.Label(name,42,219,870,64,36,bold:true);
                if (rows.Count > 1)
                {
                    panel.Button("Previous row",943,220,230,()=>Home((i+rows.Count-1)%rows.Count,0),false,62);
                    panel.Button("Next row",1188,220,210,()=>Home((i+1)%rows.Count,0),false,62);
                }
                LocalGrid(Videos(current["items"]),offset,n=>Home(i,n));
            });
        }

        void Sources(bool lists)
        {
            Read(()=>Sources(lists),lists?"lists":"libraries",data=>
            {
                var options = new List<(string,Action)>();
                foreach (var source in data["items"])
                {
                    var kind = (string)source["kind"];
                    if (kind=="audiobooks") continue;
                    options.Add(((string)source["name"],()=>Push(()=>Shelf(source,lists,0))));
                }
                Options(lists?"Lists":"Libraries",options);
            });
        }

        void Shelf(JToken source,bool list,int offset)
        {
            var id = (string)source["id"];
            var kind = (string)source["kind"] switch { "shows"=>"series","movies"=>"movie",_=>"video" };
            var path = list ? $"lists/{id}/works?limit={PageSize}&offset={offset}" : "works/query";
            Action<int> go = n=>Shelf(source,list,n);
            Read(()=>go(offset),path,data=>
            {
                Header((string)source["name"]);
                var count = data["items"].Count();
                var total = (int?)data["total"];
                Grid(Videos(data["items"]),offset,total.HasValue ? offset+count<total : count==PageSize,go);
            },list ? null : new { libraryId = id, query = new { kinds = new[] { kind } }, offset, limit = PageSize },list?"GET":"POST");
        }

        void Search(int offset)
        {
            Read(()=>Search(offset),"search?limit=100&q="+Escape(query.Trim()),data=>
            {
                Header(query);
                LocalGrid(Videos(data["works"]),offset,Search);
            });
        }

        void LocalGrid(IEnumerable<JToken> source,int offset,Action<int> go)
        {
            var works = source.ToList();
            int start = Mathf.Min(offset,Math.Max(0,works.Count-1)/PageSize*PageSize);
            Grid(works.Skip(start).Take(PageSize),start,start+PageSize<works.Count,go);
        }

        void Empty() => panel.Label("No videos here",42,371,1200,96,39,Muted);

        static string Title(JToken work)
        {
            var e = work["episode"];
            return e == null ? (string)work["title"] : $"S{e["seasonNumber"]} E{e["number"]}   {work["title"]}";
        }

        void Grid(IEnumerable<JToken> works,int offset,bool more,Action<int> go)
        {
            int i=0;
            foreach (var work in works)
            {
                int x=42+i++*275;
                panel.Area(x,300,255,414,Tile,_=>Push(()=>Detail((string)work["id"])));
                Poster(work,x+10,311,235,295);
                panel.Label(Title(work),x+11,608,233,75,28,bold:true);
                var resume = (long?)work["userState"]?["positionMs"] ?? 0;
                var duration = (long?)work["durationMs"] ?? 0;
                if (resume>0 && duration>0) panel.Box(x+11,689,233*Mathf.Clamp01((float)resume/duration),9,Accent);
                else if ((bool?)work["userState"]?["played"]==true) panel.Label("Watched",x+11,675,230,35,24,Accent);
            }
            if (i==0) Empty();
            Paging(offset,PageSize,more,go);
        }

        async void Poster(JToken work,int x,int y,int w,int h)
        {
            var images=work["images"];
            var image=images?["poster"] ?? images?["still"] ?? images?["backdrop"];
            if (image==null)
            {
                panel.Label((string)work["kind"],x,y,w,h,32,Muted,TextAnchor.MiddleCenter);
                return;
            }
            var art=panel.Art(x,y,w,h);
            var cancel=page.Token;
            try
            {
                var bytes=await api.Artwork((string)image["id"],cancel);
                if (cancel.IsCancellationRequested) return;
                var tex=new Texture2D(2,2);
                posters.Add(tex);
                if (!tex.LoadImage(bytes,true)) return;
                float fit=Mathf.Min((float)w/tex.width,(float)h/tex.height);
                var size = new Vector2(tex.width,tex.height)*fit;
                art.rectTransform.sizeDelta=size;
                art.rectTransform.anchoredPosition+=new Vector2((w-size.x)/2,(size.y-h)/2);
                art.texture=tex;
                art.enabled=true;
            }
            catch { /* The title remains selectable without its artwork. */ }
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

        void Options(string title,List<(string label,Action action)> items,int offset=0)
        {
            Begin(()=>Options(title,items,offset));
            Header(title);
            int i=0;
            foreach (var option in items.Skip(offset).Take(10))
            {
                panel.Button(option.label,42+(i%2)*690,150+i/2*115,665,option.action,false,97);
                i++;
            }
            if (i==0) Empty();
            Paging(offset,10,offset+10<items.Count,n=>Options(title,items,n));
        }

        void Detail(string id)
        {
            Read(()=>Detail(id),"works/"+id,work=>
            {
                if ((string)work["kind"] is "series" or "season")
                {
                    Children(id,(string)work["title"],0);
                    return;
                }
                Header((string)work["episode"]?["seriesTitle"] ?? "Details");
                Poster(work,42,160,382,585);
                panel.Label(Title(work),465,141,920,124,52,bold:true);
                long duration=(long?)work["durationMs"]??0;
                var info = new[] { (string)work["year"],(string)work["contentRating"], duration>0 ? $"{duration/60000} min" : null,
                    string.Join(", ",work["genres"].Take(3)) };
                panel.Label(string.Join("   ·   ",info.Where(s=>!string.IsNullOrEmpty(s))),465,274,905,65,30,Accent);
                panel.Label((string)work["overview"],465,356,905,209,32,Muted,TextAnchor.UpperLeft);
                long resume=(long?)work["userState"]?["positionMs"]??0;
                if ((bool)work["available"])
                {
                    panel.Button(resume>0?"Resume "+Clock(resume):"Play",465,590,356,()=>Watch(work,new Selection { workId=id }),true);
                    if (resume>0) panel.Button("Start over",839,590,230,()=>Watch(work,new Selection { workId=id,positionMs=0 }));
                    if (work["versions"].Count()>1)
                        panel.Button("Versions",1086,590,270,()=>Push(()=>Versions(work)));
                }
                else panel.Label("Unavailable",465,590,660,78);
                bool played = (bool?)work["userState"]?["played"]==true;
                panel.Button(played?"Mark unwatched":"Mark watched",465,702,346,()=>
                    Read(()=>Detail(id),$"works/{id}/user-state",_=>Detail(id),new { played=!played },"PATCH"));
                if (work["episode"]?["nextId"]!=null)
                    panel.Button("Next episode",832,702,310,()=>Push(()=>Detail((string)work["episode"]["nextId"])));
            });
        }

        void Versions(JObject work)
        {
            var options = new List<(string,Action)>();
            foreach (var v in work["versions"].Where(v=>(bool)v["available"]))
                options.Add(($"{v["edition"]}   {v["resolution"]}   {v["hdr"]}   {v["container"]}",
                    ()=>Watch(work,new Selection {workId=(string)work["id"],versionId=(string)v["id"]})));
            Options("Versions",options);
        }

        void Children(string id,string title,int offset)
        {
            Read(()=>Children(id,title,offset),$"works/{id}/children",data=>
            {
                Header(title);
                LocalGrid(data["items"],offset,n=>Children(id,title,n));
            });
        }
    }
}
