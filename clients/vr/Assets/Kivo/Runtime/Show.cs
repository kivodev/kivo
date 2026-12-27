using System;
using System.Collections.Generic;
using System.Linq;
using Newtonsoft.Json.Linq;
using UnityEngine;
using UnityEngine.UI;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    // A show's page: Play for the next episode, then its seasons as tabs over the open one's episodes.
    public sealed partial class Cinema
    {
        const int Across=4;

        sealed class Show
        {
            public JObject Work;
            public string Id, Season;
            public string At; // The episode to open on, when it isn't the next one up.
            public List<JToken> Seasons;
            public readonly Dictionary<string,List<JToken>> Episodes=new();
            public int First, Tab;
            public int Read; // The count of changes when it was read.
        }

        // Moves the row along when the stick reaches its end.
        Func<int,bool> along;

        void OpenShow(string id,string season=null,string at=null) => Read(()=>OpenShow(id,season,at),"works/"+id,work=>
            ShowPage(new Show { Work=work,Id=id,Season=season,At=at,Read=changes }));

        void ShowPage(Show show)
        {
            var work=show.Work;
            List<JToken> Listed() => show.Season!=null && show.Episodes.TryGetValue(show.Season,out var list) ? list : null;
            Begin(()=>
            {
                if (show.Read==changes) ShowPage(show);
                else OpenShow(show.Id,show.Season,(string)Listed()?.ElementAtOrDefault(show.First)?["id"]);
            });
            var cancel=page.Token;
            Rail();
            Backdrop(work,520);
            Top(null);
            panel.Label(Title(work),46,104,879,84,54,bold:true);
            var info=work["series"];
            string year=(string)work["year"],until=(string)info?["lastAirYear"];
            int? seasons=(int?)info?["seasonCount"];
            panel.Label(string.Join("   ·   ",new[] { until==null || until==year ? year : year+"–"+until,
                seasons==null ? null : seasons==1 ? "1 season" : seasons+" seasons",(string)work["contentRating"],
                string.Join(", ",work["genres"]?.Take(2) ?? Array.Empty<JToken>()) }.Where(m=>!string.IsNullOrEmpty(m))),46,188,826,46,29,Muted);
            var about=panel.Label("",46,240,795,112,28,null,TextAnchor.UpperLeft);
            about.resizeTextForBestFit=false;
            string story=(string)work["overview"]??"",fits=TwoLines(about,story);
            about.text=fits==story ? story : fits.Substring(0,Math.Max(1,fits.LastIndexOf(' ')))+"…";

            var up=info?["nextUp"] as JObject;
            long resume=(long?)up?["userState"]?["positionMs"]??0;
            int x=46;
            if (up!=null && (bool?)up["available"]!=false)
            {
                PlayButton((resume>0?"Resume ":"Play ")+$"S{up["episode"]?["seasonNumber"]} E{up["episode"]?["number"]}",364,
                    resume,(long?)up["durationMs"]??1,()=>PlayEpisode((string)up["id"]));
                x+=PlayWidth+11;
            }
            WatchlistButton(work,show.Id,ref x,364);
            var rows=new List<(string,bool,Action)>();
            if (resume>0) rows.Add(("Start over",false,()=>PlayEpisode((string)up["id"],true)));
            rows.Add(("Add to a list",false,()=>Push(()=>EditLists(work,new Selection { workId=show.Id }))));
            MoreButton(ref x,364,rows.ToArray());

            GameObject shelf=null;
            Image tab=null;
            Seasons();
            if (show.Seasons==null) Load();
            else if (Listed()==null) LoadEpisodes(show.Season);

            void PlayEpisode(string id,bool restart=false)
            {
                history.Push(redraw);
                void Go() => Read(Go,"works/"+id,episode=>
                {
                    history.Pop();
                    Watch(episode,new Selection { workId=id,positionMs=restart?0L:null },
                        _=>OpenShow(show.Id,(string)movie["episode"]?["seasonId"],(string)movie["id"]));
                });
                Go();
            }

            async void Load()
            {
                try
                {
                    var data=await api.Send("GET",$"works/{show.Id}/children",null,cancel);
                    if (cancel.IsCancellationRequested) return;
                    show.Seasons=data["items"].ToList();
                    // The one asked for, else the one holding the next episode, else the first that isn't Specials.
                    var next=up?["episode"];
                    var open=show.Seasons.FirstOrDefault(s=>(string)s["id"]==show.Season)
                        ?? show.Seasons.FirstOrDefault(s=>next!=null && (string)s["id"]==(string)next["seasonId"])
                        ?? show.Seasons.FirstOrDefault(s=>next!=null && Number(s)==(int?)next["seasonNumber"])
                        ?? show.Seasons.FirstOrDefault(s=>Number(s)!=0) ?? show.Seasons.FirstOrDefault();
                    show.Season=(string)open?["id"];
                    show.Tab=show.Seasons.IndexOf(open);
                    Seasons();
                    if (open!=null) LoadEpisodes(show.Season);
                }
                catch (UnauthorizedAccessException) { if (!cancel.IsCancellationRequested) ForgetSession(); }
                catch (Exception e) { Failed(e,Load); }
            }

            async void LoadEpisodes(string season)
            {
                try
                {
                    var data=await api.Send("GET",$"works/{season}/children",null,cancel);
                    if (cancel.IsCancellationRequested) return;
                    var list=show.Episodes[season]=data["items"].ToList();
                    if (show.Season!=season) return;
                    int at=list.FindIndex(e=>(string)e["id"]==show.At);
                    if (at<0) at=list.FindIndex(e=>(string)e["id"]==(string)up?["id"]);
                    show.First=Mathf.Clamp(at,0,Math.Max(0,list.Count-Across));
                    Seasons();
                }
                catch (UnauthorizedAccessException) { if (!cancel.IsCancellationRequested) ForgetSession(); }
                catch (Exception e) { if (show.Season==season) Failed(e,()=>LoadEpisodes(season)); }
            }

            void Failed(Exception e,Action again)
            {
                if (cancel.IsCancellationRequested) return;
                Debug.LogWarning("Kivo episodes unavailable: "+e.GetType().Name);
                Seasons(again);
            }

            // Only the lower part is drawn again, so the rest of the page stays put.
            void Seasons(Action again=null,bool chosen=false)
            {
                panel.Dismiss?.Invoke();
                bool onTab=chosen || panel.Focused(tab);
                panel.Discard(shelf);
                along=null;
                prev=next=null;
                resetHover=null;
                shelf=panel.Layer(()=>
                {
                    if (show.Seasons?.Count>0) tab=SeasonTabs(show,onTab,season=>
                    {
                        if (season!=null) { show.Season=season; show.At=null; show.First=0; }
                        Seasons(null,true);
                        if (season!=null && Listed()==null) LoadEpisodes(season);
                    });
                    var list=Listed();
                    if (again!=null)
                    {
                        panel.Label("Couldn’t load the episodes.",46,600,620,80,33,Muted);
                        panel.Button("Try again",680,601,250,()=>{ Seasons(); again(); });
                    }
                    else if (list==null && show.Seasons?.Count!=0) panel.Label("Loading…",46,600,900,80,33,Muted);
                    else if (list==null || list.Count==0) panel.Label("No episodes yet",46,600,900,80,33,Muted);
                    else EpisodeRow(show,list,id=>PlayEpisode(id));
                });
            }
        }

        static int? Number(JToken season) => (int?)season["season"]?["number"];

        // Every season in full where they fit, else short names around the open one.
        Image SeasonTabs(Show show,bool focus,Action<string> pick)
        {
            var seasons=show.Seasons;
            Image current=null;
            const int y=474,h=60,gap=10,most=11;
            string Name(JToken s,bool brief) => Number(s) switch { null=>(string)s["title"],0=>"Specials",int n=>brief?"S"+n:"Season "+n };
            int? count=(int?)seasons.FirstOrDefault(s=>(string)s["id"]==show.Season)?["season"]?["episodeCount"];
            string total=count==null?"":count==1?"1 episode":count+" episodes";
            if (seasons.Count==1)
            {
                panel.Label(Name(seasons[0],false),46,y,700,h,33,bold:true);
                panel.Label(total,1156,y,240,h,27,Muted,TextAnchor.MiddleRight);
                return null;
            }
            bool full=seasons.Count<=7,all=seasons.Count<=most;
            int x=40,from=all?0:Mathf.Clamp(show.Tab-most/2,0,seasons.Count-most),to=all?seasons.Count:from+most;
            void Arrow(string sign,int by)
            {
                panel.Button(sign,x,y,56,()=>{ show.Tab=from+most/2+by*most; pick(null); },false,h);
                x+=56+gap;
            }
            if (from>0) Arrow("‹",-1);
            for (int i=from;i<to;i++)
            {
                var season=seasons[i];
                string id=(string)season["id"];
                bool open=id==show.Season;
                int number=i,w=full||open||Number(season)==0?164:Number(season)==null?220:84;
                var tab=panel.Area(x,y,w,h,Ink,_=>{ if (!open) { show.Tab=number; pick(id); } });
                panel.Label(Name(season,!full&&!open),x+4,y,w-8,h-4,29,open?Color.white:Muted,TextAnchor.MiddleCenter,open);
                panel.Box(x+8,y+h-3,w-16,4,open?Accent:Tile);
                if (open || current==null) current=tab;
                x+=w+gap;
            }
            if (to<seasons.Count) Arrow("›",1);
            if (x<1150) panel.Label(total,1156,y,240,h,27,Muted,TextAnchor.MiddleRight);
            if (focus) panel.Prefer(current);
            return current;
        }

        sealed class EpisodeCard
        {
            public Image Picture, Words, Track, Bar, Watched;
            public RawImage Still, Check, Play;
            public Text Title, Note, Placeholder;
            public JToken Work;
        }

        // The picture plays the episode. Its title opens the episode's page.
        void EpisodeRow(Show show,List<JToken> list,Action<string> play)
        {
            const int w=334,pitch=344,top=546;
            int last=Math.Max(0,list.Count-Across);
            var cards=new EpisodeCard[Math.Min(Across,list.Count)];
            for (int i=0;i<cards.Length;i++)
            {
                int x=40+i*pitch;
                var c=cards[i]=new EpisodeCard();
                c.Picture=panel.Area(x,top,w,190,Tile,_=>
                {
                    if (Missing(c.Work)) OpenEpisode(c);
                    else play((string)c.Work["id"]);
                },hover:()=>c.Play.enabled=!Missing(c.Work));
                c.Placeholder=panel.Label("",x+14,top+10,w-28,170,27,Muted,TextAnchor.MiddleCenter);
                c.Still=panel.Art(x+4,top+4,w-8,182);
                c.Track=panel.Box(x+14,top+170,w-28,7,Ink);
                c.Bar=panel.Box(x+14,top+170,w-28,7,Accent);
                c.Watched=panel.Box(x+w-46,top+12,34,34,Accent);
                c.Check=Icon("Check",x+w-41,top+17,24,Ink);
                c.Play=Icon("Play",x+w/2-32,top+63,64,Color.white);
                c.Words=panel.Area(x,top+196,w,82,Ink,_=>OpenEpisode(c));
                c.Title=panel.Label("",x+10,top+200,w-20,40,26,null,TextAnchor.MiddleLeft,true);
                c.Note=panel.Label("",x+10,top+238,w-20,34,24,Muted);
            }
            static bool Missing(JToken work) => (bool?)work["available"]==false;
            void OpenEpisode(EpisodeCard c)
            {
                string id=(string)c.Work["id"];
                Push(()=>Detail(id,true));
            }
            Image thumb=null;
            int track=Across*pitch-10;
            float length=Mathf.Max(90,track*(float)Across/Math.Max(Across,list.Count));
            void Paint(bool passing=false)
            {
                for (int i=0;i<cards.Length;i++)
                {
                    var c=cards[i];
                    var work=c.Work=list[show.First+i];
                    var number=work["episode"];
                    string to=(string)number?["endNumber"];
                    c.Title.text=ShortTitle(c.Title,(number==null?"":(string)number["number"]+(to==null?"":"–"+to)+".  ")+(string)work["title"],26,60);
                    long at=(long?)work["userState"]?["positionMs"]??0,total=(long?)work["durationMs"]??0;
                    bool seen=(bool?)work["userState"]?["played"]==true;
                    c.Note.text=Missing(work)?"Unavailable":seen?"Watched":at>0 && total>at?$"{Math.Ceiling((total-at)/60000d)} min left":total>0?$"{total/60000} min":"";
                    c.Track.enabled=c.Bar.enabled=at>0 && total>0;
                    c.Bar.rectTransform.sizeDelta=new Vector2((w-28)*Mathf.Clamp01((float)at/Math.Max(1,total)),7);
                    c.Watched.enabled=c.Check.enabled=seen;
                    c.Play.enabled=false;
                    c.Still.enabled=false;
                    c.Still.texture=null;
                    c.Placeholder.text=(string)work["title"];
                    c.Placeholder.enabled=true;
                    if (!passing) Fill(c.Still,c.Placeholder,work,()=>c.Work==work,true);
                }
                if (thumb) thumb.rectTransform.anchoredPosition=new Vector2(40+(track-length)*show.First/Math.Max(1,last),-836);
            }
            bool Shift(int by,bool passing=false)
            {
                int to=Mathf.Clamp(show.First+by,0,last);
                if (to==show.First) return false;
                show.First=to;
                Paint(passing);
                return true;
            }
            if (last>0)
            {
                panel.Area(40,832,track,22,Tile,null,adjust:by=>Shift(by),drag:(f,done)=>
                {
                    Shift(Mathf.RoundToInt(last*f)-show.First,true);
                    if (done) Paint();
                });
                thumb=panel.Box(40,836,length,14,Accent);
            }
            Paint();
            resetHover=()=>{ foreach (var c in cards) c.Play.enabled=false; };
            prev=()=>Shift(-Across);
            next=()=>Shift(Across);
            along=by=>
            {
                var edge=cards[by>0?cards.Length-1:0];
                return (panel.Focused(edge.Picture) || panel.Focused(edge.Words)) && Shift(by);
            };
        }
    }
}
