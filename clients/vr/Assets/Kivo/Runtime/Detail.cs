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
        // An episode reached from its show's page goes back there for the others.
        void Detail(string id,bool fromShow=false) => Read(()=>Detail(id,fromShow),"works/"+id,work=>
        {
            if ((string)work["kind"]=="series") ShowPage(new Show { Work=work,Id=id,Read=changes });
            else if (work["season"]?["seriesId"] is JToken show) OpenShow((string)show,id);
            else TitlePage(work,new Selection {workId=id},fromShow);
        });

        // The title's picture, fading into the page on the left, and below when it stops short.
        void Backdrop(JObject work,int height)
        {
            var art=panel.Art(464,0,976,height);
            Fill(art,panel.Label("",500,0,900,height),work,()=>true,true,true);
            if (!symbols.TryGetValue("Fade",out var gradient))
            {
                gradient=new Texture2D(256,1,TextureFormat.RGBA32,false) {wrapMode=TextureWrapMode.Clamp};
                for(int x=0;x<256;x++)
                {
                    var c=Ink;
                    c.a=1-.94f*Mathf.SmoothStep(0,1,(x-60)/184f);
                    gradient.SetPixel(x,0,c);
                }
                gradient.Apply(false,true);
                symbols["Fade"]=gradient;
            }
            void Fade(float x,float y,float w,float h,float turn)
            {
                var fade=panel.Art(x,y,w,h);
                fade.texture=gradient;
                fade.enabled=true;
                fade.rectTransform.localRotation=Quaternion.Euler(0,0,turn);
            }
            Fade(464,0,976,height,0);
            // Turned a quarter, the same fade runs up from the lower edge.
            if (height<Height) Fade(464,height,height,976,90);
        }

        // A page's actions sit in one row: Play, then these, each an icon over its name.
        const int PlayWidth=300, ActionWidth=126, ActionPitch=137;

        sealed class PageAction
        {
            public Image Lit;
            public RawImage Off, On;
            public Text Label;

            public void Show(string label,bool on)
            {
                Lit.enabled=On.enabled=on;
                Off.enabled=!on;
                Label.text=label;
                Label.color=on?Hex(0xc5ceff):Muted;
            }
        }

        PageAction ActionButton(string name,string off,string on,ref int x,int y,Action hit)
        {
            panel.Area(x,y,ActionWidth,82,Tile,_=>hit());
            var light=Accent;
            light.a=.2f;
            var button=new PageAction
            {
                Lit=panel.Box(x,y,ActionWidth,82,light),
                Off=Icon(off,x+47,y+12,32,Color.white),
                On=Icon(on,x+47,y+12,32,Hex(0xc5ceff)),
                Label=panel.Label("",x+2,y+45,ActionWidth-4,32,23,null,TextAnchor.MiddleCenter),
            };
            button.Show(name,false);
            x+=ActionPitch;
            return button;
        }

        void MoreButton(ref int x,int y,params (string,bool,Action)[] rows)
        {
            int left=x;
            ActionButton("More","More","More",ref x,y,()=>Menu(left,y+90,320,rows));
        }

        // Play, with how far in it is underneath.
        void PlayButton(string label,int y,long at,long total,Action play)
        {
            panel.Button(label,46,y,PlayWidth,play,true,82);
            if (at<=0) return;
            panel.Box(46,y+88,PlayWidth,6,Tile);
            panel.Box(46,y+88,PlayWidth*Mathf.Clamp01((float)at/Math.Max(1,total)),6,Accent);
        }

        void TitlePage(JObject work,Selection choice,bool fromShow=false)
        {
            string id=choice.workId;
            Begin(()=>TitlePage(work,choice,fromShow));
            Rail();
            Backdrop(work,Height);
            Top(null);
            if (work["episode"]?["seriesId"] is JToken show)
            {
                // The show's name leads to its page.
                var name=panel.Label("",46,104,600,54,31,Hex(0xc5ceff),bold:true);
                name.text=ShortTitle(name,(string)work["episode"]["seriesTitle"]??"All episodes",31,60);
                float w=Mathf.Min(600,name.preferredWidth);
                Icon("Forth",50+w,120,24,Hex(0xc5ceff));
                var link=panel.Area(36,104,w+48,54,Ink,_=>
                {
                    if (fromShow) Back();
                    else Push(()=>OpenShow((string)show,(string)work["episode"]["seasonId"],id));
                });
                link.transform.SetSiblingIndex(name.transform.GetSiblingIndex());
                panel.Label(Title(work),46,158,879,85,50,bold:true);
            }
            else panel.Label(Title(work),46,125,879,118,58,bold:true);
            var versions=work["versions"].Where(v=>(bool)v["available"]).ToList();
            var last=versions.FirstOrDefault(v=>(string)v["id"]==(string)work["userState"]?["versionId"]);
            var version=versions.FirstOrDefault(v=>(string)v["id"]==choice.versionId) ?? last ?? versions.FirstOrDefault();
            long duration=(long?)version?["durationMs"]??(long?)work["durationMs"]??0;
            long resume=(long?)work["userState"]?["positionMs"]??0;
            if (last!=null && (string)last["edition"]!=(string)version?["edition"]) resume=0;
            int minutes=(int)(duration/60000);
            var meta=new[]{(string)work["year"],(string)work["contentRating"],
                minutes==0?null:minutes<60?$"{minutes} min":$"{minutes/60} h {minutes%60} min",
                string.Join(", ",work["genres"].Take(2))};
            panel.Label(string.Join("   ·   ",meta.Where(m=>!string.IsNullOrEmpty(m))),46,243,826,57,30,Muted);
            void Play(bool restart)
            {
                Watch(work,new Selection { workId=id,versionId=choice.versionId,audioTrackId=choice.audioTrackId,
                    subtitleTrackId=choice.subtitleTrackId,positionMs=restart?0L:null },now=>Detail(now,fromShow));
            }
            if ((bool)work["available"] && version!=null)
                PlayButton(resume>0?"Resume "+Clock(resume):"Play",320,resume,duration,()=>Play(false));
            else panel.Label("Unavailable",46,320,PlayWidth,82,31,Muted);
            int next=46+PlayWidth+11;
            WatchlistButton(work,id,ref next,320);
            WatchedButton(work,choice,ref next,320,fromShow);
            var rows=new List<(string,bool,Action)>();
            if (resume>0 && version!=null) rows.Add(("Start over",false,()=>Play(true)));
            rows.Add(("Add to a list",false,()=>Push(()=>EditLists(work,choice))));
            MoreButton(ref next,320,rows.ToArray());
            string about=(string)work["overview"]??"";
            if (about.Length>204) about=about.Substring(0,204).TrimEnd()+"…";
            var story=panel.Label(about,46,444,795,157,31,null,TextAnchor.UpperLeft);
            float below=about==""?444:456+Mathf.Min(157,story.preferredHeight);
            var directors=work["credits"]?.Where(c=>(string)c["role"]=="director").Select(c=>(string)c["name"]).Take(2);
            if (directors?.Any()==true) panel.Label("Directed by "+string.Join(", ",directors),46,below,790,49,28,Muted);
            if (version==null) return;
            // What will play, as wide together as the row above.
            int count=versions.Count>1?3:2,wide=(711-11*(count-1))/count,left=46;
            void Choose(string label,string value,Action open)
            {
                if (open!=null) panel.Area(left,725,wide,92,Tile,_=>open());
                panel.Label(label,left+20,733,wide-40,34,23,Muted);
                var shown=panel.Label("",left+20,765,wide-40,42,28,open==null?Muted:Color.white,bold:true);
                shown.text=ShortTitle(shown,value,28,60);
                left+=wide+11;
            }
            void Pick(string type,string selected)
            {
                bool audio=type=="audio";
                var tracks=version["tracks"].Where(t=>(string)t["type"]==type).ToArray();
                var current=tracks.FirstOrDefault(t=>(string)t["id"]==selected);
                string playing=(string)current?["id"];
                string label=audio?"Audio":"Subtitles";
                if (tracks.Length==0) { Choose(label,"None",null); return; }
                void Select(string key)
                {
                    if (audio) choice.audioTrackId=key;
                    else choice.subtitleTrackId=key;
                    Back();
                }
                Choose(label,(string)current?["name"]??(audio?"Default":"Off"),()=>Push(()=>
                {
                    var options=new List<(string,bool,Action)>();
                    if (!audio) options.Add(("Off",playing==null,()=>Select("off")));
                    foreach (var track in tracks)
                        options.Add(((string)track["fullName"]??(string)track["name"],(string)track["id"]==playing,()=>Select((string)track["id"])));
                    Options(label,options);
                }));
            }
            Pick("audio",choice.audioTrackId??(string)version["audioTrackId"]);
            Pick("subtitle",choice.subtitleTrackId??(string)version["subtitleTrackId"]);
            if (versions.Count>1) Choose("Version",(string)version["name"]??"Default",()=>Push(()=>
            {
                var options=new List<(string,bool,Action)>();
                foreach (var v in versions)
                    options.Add(((string)v["name"],v==version,()=>{ choice.versionId=(string)v["id"]; choice.audioTrackId=choice.subtitleTrackId=null; Back(); }));
                Options("Version",options);
            }));
        }

        string watchlist; // Its id, once the server has named it.
        readonly HashSet<string> saving=new();

        static JArray ListIds(JObject work)
        {
            // Setting the array again would store a copy and leave the page editing a stray one.
            if (work["listIds"] is not JArray) work["listIds"]=new JArray();
            return (JArray)work["listIds"];
        }
        static bool InList(JObject work,string list) => ListIds(work).Any(v=>(string)v==list);

        // Shows the change at once and takes it back if the server refuses.
        async void ToggleList(JObject work,string workId,string list,Action<bool> show)
        {
            if (!saving.Add(workId+list)) return;
            var ids=ListIds(work);
            bool add=!InList(work,list);
            void Put(bool member)
            {
                var entry=ids.FirstOrDefault(v=>(string)v==list);
                if (member && entry==null) ids.Add(list);
                else if (!member) entry?.Remove();
            }
            Put(add);
            show(false);
            var cancel=page.Token;
            try
            {
                await api.Send(add?"POST":"DELETE","lists/"+list+"/works"+(add?"":"/"+workId),add?new { workId }:null);
                changes++;
            }
            catch (UnauthorizedAccessException) { Put(!add); if (!cancel.IsCancellationRequested) ForgetSession(); }
            catch
            {
                Put(!add);
                show(true);
            }
            finally { saving.Remove(workId+list); }
        }

        void WatchlistButton(JObject work,string id,ref int x,int y)
        {
            PageAction button=null;
            button=ActionButton("Watchlist","Plus","Watchlist",ref x,y,async ()=>
            {
                if (watchlist==null) await Find();
                if (!button.Label) return;
                if (watchlist==null) Show(true);
                else ToggleList(work,id,watchlist,Show);
            });
            void Show(bool failed)
            {
                if (!button.Label) return; // The page has gone.
                button.Show(failed?"Try again":"Watchlist",watchlist!=null && InList(work,watchlist));
            }
            var cancel=page.Token;
            async Task Find()
            {
                try
                {
                    var lists=await api.Send("GET","lists",null,cancel);
                    watchlist=(string)lists["items"].FirstOrDefault(l=>(bool?)l["builtIn"]==true)?["id"];
                }
                catch (Exception e) { if (!cancel.IsCancellationRequested) Debug.LogWarning("Kivo watchlist unavailable: "+e.GetType().Name); }
            }
            async void Learn()
            {
                await Find();
                Show(false);
            }
            Show(false);
            if (watchlist==null) Learn();
        }

        // Checked at once, like Watchlist. Either way the server forgets the resume point.
        void WatchedButton(JObject work,Selection choice,ref int x,int y,bool fromShow)
        {
            string id=choice.workId;
            bool played=(bool?)work["userState"]?["played"]==true;
            PageAction button=null;
            button=ActionButton("Watched","Check","Check",ref x,y,()=>Toggle());
            void Show(bool failed) => button.Show(failed?"Try again":"Watched",played);
            Show(false);
            async void Toggle()
            {
                if (!saving.Add(id)) return;
                played=!played;
                Show(false);
                var cancel=page.Token;
                try
                {
                    var state=await api.Send("PATCH",$"works/{id}/user-state",new { played });
                    changes++;
                    bool resumed=((long?)work["userState"]?["positionMs"]??0)>0;
                    work["userState"]=state;
                    if (resumed && !cancel.IsCancellationRequested) TitlePage(work,choice,fromShow);
                }
                catch (UnauthorizedAccessException) { if (!cancel.IsCancellationRequested) ForgetSession(); }
                catch
                {
                    played=!played;
                    if (!cancel.IsCancellationRequested) Show(true);
                }
                finally { saving.Remove(id); }
            }
        }

        void EditLists(JObject work,Selection choice) => Read(()=>EditLists(work,choice),"lists",data=>
        {
            var lists=data["items"].Where(l=>(string)l["kind"]=="manual").ToList();
            Action shown=null;
            void Show(int offset,string refused=null)
            {
                var options=new List<(string,bool,Action)>();
                for (int i=0;i<lists.Count;i++)
                {
                    string key=(string)lists[i]["id"],name=(string)lists[i]["name"];
                    int first=i/10*10;
                    options.Add(((key==refused?"Try again   ":"")+name,InList(work,key),()=>ToggleList(work,choice.workId,key,failed=>
                    {
                        if (redraw==shown) Show(first,failed?key:null);
                    })));
                }
                Options("Add to a list",options,offset);
                shown=redraw;
            }
            Show(0);
        });
    }
}
