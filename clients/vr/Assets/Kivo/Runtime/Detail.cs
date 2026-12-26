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
        void Detail(string id) => Read(()=>Detail(id),"works/"+id,work=>TitlePage(work,new Selection {workId=id}));

        void TitlePage(JObject work,Selection choice)
        {
            string id=choice.workId;
            Begin(()=>TitlePage(work,choice));
            Rail();
            var art=panel.Art(464,0,976,Height);
            var fallback=panel.Label("",500,0,900,Height);
            Fill(art,fallback,work,()=>true,true,true);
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
            var fade=panel.Art(464,0,976,Height);
            fade.texture=gradient;
            fade.enabled=true;
            panel.Button("Back",46,37,150,Back,false,72);
            if (work["episode"]?["seriesTitle"]!=null)
                panel.Label((string)work["episode"]["seriesTitle"],224,36,747,72,31,Muted);
            panel.Label(Title(work),46,125,879,118,58,bold:true);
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
            bool series=(string)work["kind"] is "series" or "season";
            void Play(bool restart)
            {
                Watch(work,new Selection { workId=id,versionId=choice.versionId,audioTrackId=choice.audioTrackId,
                    subtitleTrackId=choice.subtitleTrackId,positionMs=restart?0L:null });
            }
            if (series) panel.Button((string)work["kind"]=="series"?"Seasons":"Episodes",46,320,276,()=>Push(()=>Children(id,Title(work),0)),true,82);
            else if ((bool)work["available"] && version!=null)
                panel.Button(resume>0?"Resume "+Clock(resume):"Play",46,320,276,()=>Play(false),true,82);
            else panel.Label("Unavailable",46,320,276,82,31,Muted);
            panel.Button("Lists",337,320,156,()=>Push(()=>EditLists(work,choice)),false,82);
            bool played=(bool?)work["userState"]?["played"]==true;
            if (!series) panel.Button(played?"Mark unwatched":"Mark watched",508,320,263,()=>
                Read(()=>Detail(id),$"works/{id}/user-state",_=>Detail(id),new { played=!played },"PATCH"),false,82);
            if (resume>0 && version!=null)
            {
                panel.Button("Start over",786,320,205,()=>Play(true),false,82);
                panel.Box(46,415,276,6,Tile);
                panel.Box(46,415,276*Mathf.Clamp01((float)resume/Math.Max(1,duration)),6,Accent);
            }
            string about=(string)work["overview"]??"";
            if (about.Length>204) about=about.Substring(0,204).TrimEnd()+"…";
            panel.Label(about,46,444,795,157,31,null,TextAnchor.UpperLeft);
            var directors=work["credits"]?.Where(c=>(string)c["role"]=="director").Select(c=>(string)c["name"]).Take(2);
            if (directors?.Any()==true) panel.Label("Directed by "+string.Join(", ",directors),46,603,790,49,28,Muted);
            if (work["episode"]?["nextId"] is JToken nextId)
                panel.Button("Next episode",1100,38,290,()=>Push(()=>Detail((string)nextId)));
            if (version==null) return;
            panel.Label("Audio and subtitles",46,676,780,54,32,bold:true);
            void Pick(string type,int x,int width,string selected)
            {
                bool audio=type=="audio";
                var tracks=version["tracks"].Where(t=>(string)t["type"]==type).ToArray();
                var current=tracks.FirstOrDefault(t=>(string)t["id"]==selected);
                string label=audio?"Audio":"Subtitles";
                string name=(string)current?["name"]??(audio?"Default":"Off");
                if (tracks.Length==0) { panel.Label(label+"   "+(audio?"None":"Off"),x,743,width,75,28,Muted); return; }
                void Select(string key)
                {
                    if (audio) choice.audioTrackId=key;
                    else choice.subtitleTrackId=key;
                    Back();
                }
                panel.Button(label+"   "+name,x,743,width,()=>Push(()=>
                {
                    var options=new List<(string,Action)>();
                    if (!audio) options.Add(("Off",()=>Select("off")));
                    foreach (var track in tracks) options.Add(((string)track["fullName"]??(string)track["name"],()=>Select((string)track["id"])));
                    Options(label,options);
                }));
            }
            Pick("audio",46,332,choice.audioTrackId??(string)version["audioTrackId"]);
            Pick("subtitle",394,363,choice.subtitleTrackId??(string)version["subtitleTrackId"]);
            if(versions.Count>1) panel.Button((string)version["name"]??"Versions",774,743,320,()=>Push(()=>
            {
                var options=new List<(string,Action)>();
                foreach(var v in versions)
                    options.Add(((string)v["name"],()=>{ choice.versionId=(string)v["id"]; choice.audioTrackId=choice.subtitleTrackId=null; Back(); }));
                Options("Versions",options);
            }));
        }

        void EditLists(JObject work,Selection choice)
        {
            Read(()=>EditLists(work,choice),"lists",data=>
            {
                var ids=work["listIds"] as JArray ?? new JArray();
                work["listIds"]=ids;
                var options=new List<(string,Action)>();
                foreach(var list in data["items"].Where(l=>(string)l["kind"]=="manual"))
                {
                    string key=(string)list["id"];
                    bool member=ids.Any(v=>(string)v==key);
                    options.Add(((member?"Remove from ":"Add to ")+(string)list["name"],()=>
                        Read(()=>EditLists(work,choice),"lists/"+key+"/works"+(member?"/"+choice.workId:""),_=>
                        {
                            if(member) ids.First(v=>(string)v==key).Remove();
                            else ids.Add(key);
                            Back();
                        },member?null:new{workId=choice.workId},member?"DELETE":"POST")));
                }
                Options("Lists",options);
            });
        }
    }
}
