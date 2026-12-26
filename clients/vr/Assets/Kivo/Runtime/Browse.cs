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
            section="Home";
            Read(Home,"home",data=>
            {
                var rows=data["rows"].Where(r=>Videos(r["items"]).Any()).ToList();
                HomeRows(rows,0);
            });
        }

        void HomeRows(List<JToken> rows,int first)
        {
            Begin(()=>HomeRows(rows,first));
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
                panel.Button("View all",1180,y,212,()=>Push(()=>ShowGrid(new Catalog(name,items))),false,65);
                int count=wide?4:7;
                for (int i=0;i<Math.Min(items.Count,count);i++)
                {
                    var work=items[i];
                    int x=40+i*(wide?343:195),w=wide?327:178,h=wide?184:234,top=y+78;
                    panel.Area(x,top,w,h+8,Tile,_=>Push(()=>Detail((string)work["id"])));
                    var missing=panel.Label(Title(work),x+10,top+6,w-20,h-12,27,Muted,TextAnchor.MiddleCenter);
                    var image=panel.Art(x+4,top+4,w-8,h);
                    Fill(image,missing,work,()=>true,wide);
                    var label=panel.Label("",x+1,top+h+13,w-2,39,26,null,TextAnchor.MiddleLeft,true);
                    label.text=ShortTitle(label,Title(work));
                    long pos=(long?)work["userState"]?["positionMs"]??0,total=(long?)work["durationMs"]??0;
                    if (pos>0 && total>0)
                    {
                        panel.Box(x+12,top+h-15,w-24,7,Ink);
                        panel.Box(x+12,top+h-15,(w-24)*Mathf.Clamp01((float)pos/total),7,Accent);
                    }
                    if (wide) panel.Label(total>pos?$"{Math.Ceiling((total-pos)/60000d)} min left":"Resume",x,top+h+54,w,38,25,Muted);
                }
            }
            void Shift(int delta)
            {
                int n=Mathf.Clamp(first+delta,0,Math.Max(0,rows.Count-2));
                if (first!=n) HomeRows(rows,n);
            }
            scroll=Shift;
            prev=()=>Shift(-1);
            next=()=>Shift(1);
            if (rows.Count>2)
            {
                panel.Button("Up",1085,792,143,prev,false,58);
                panel.Button("Down",1241,792,151,next,false,58);
            }
            if (temporaryLogin) panel.Label("This sign-in lasts until you quit.",40,791,970,56,27,Muted);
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

        void Children(string id,string title,int offset)
        {
            Read(()=>Children(id,title,offset),$"works/{id}/children",data=>
            {
                ShowGrid(new Catalog(title,data["items"]));
            });
        }
    }
}
