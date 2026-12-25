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
        const int Batch = 70;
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
            catch (UnauthorizedAccessException) { if (!cancel.IsCancellationRequested) ForgetSession(); }
            catch
            {
                if (cancel.IsCancellationRequested) return;
                Message("Couldn’t load this page.",reload);
                if (history.Count==0) panel.Button("Sign out",385,454,250,Logout);
            }
        }

        void Home()
        {
            history.Clear();
            Read(Home,"home",data=>
            {
                var rows = data["rows"].Where(r=>Videos(r["items"]).Any()).ToList();
                string RowName(JToken row) => (string)row["list"]?["name"] ??
                    ((string)row["kind"]=="continueWatching" ? "Continue watching" : "New in "+row["library"]?["name"]);
                void Show(JToken row)
                {
                    history.Clear();
                    var works=row==null ? rows.SelectMany(r=>Videos(r["items"])).GroupBy(w=>(string)w["id"]).Select(g=>g.First())
                        : Videos(row["items"]);
                    var shelf=new Catalog(row==null?"For you":RowName(row),works);
                    shelf.Filter="Collections";
                    shelf.Choose=()=>Push(()=>
                    {
                        var sections=new List<(string,Action)> { ("For you",()=>Show(null)) };
                        foreach (var option in rows) sections.Add((RowName(option),()=>Show(option)));
                        Options("Home collections",sections);
                    });
                    ShowGrid(shelf);
                }
                Show(null);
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

        void Shelf(JToken source,bool list,int order)
        {
            string id=(string)source["id"];
            string kind=(string)source["kind"] switch { "shows"=>"series","movies"=>"movie",_=>"video" };
            var fields=new[] { "title","addedAt","rating" };
            var labels=new[] { "Title A–Z","Recently added","Top rated" };
            var shelf=new Catalog((string)source["name"],Array.Empty<JToken>());
            shelf.Fetch=(offset,cancel)=>list
                ? api.Send("GET",$"lists/{id}/works?kind=movie&kind=series&kind=episode&kind=season&kind=video&limit={Batch}&offset={offset}",null,cancel)
                : api.Send("POST","works/query",new { libraryId=id, query=new {
                    kinds=new[] {kind}, sort=new[] { new { field=fields[order], direction=order==0?"asc":"desc" } }
                },offset,limit=Batch },cancel);
            if (!list)
            {
                shelf.Filter=labels[order];
                shelf.Choose=()=>Shelf(source,false,(order+1)%fields.Length);
            }
            ShowGrid(shelf);
        }

        void Search()
        {
            var term=query.Trim();
            Read(()=>Search(),"search?limit=100&q="+Escape(term),data=>
                ShowGrid(new Catalog(term,Videos(data["works"]))));
        }

        void Empty() => panel.Label("No videos here",42,371,1200,96,39,Muted);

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
                ShowGrid(new Catalog(title,data["items"]));
            });
        }
    }
}
