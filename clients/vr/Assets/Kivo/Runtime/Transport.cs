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
        JObject movie;
        Selection selection;
        Text status, playLabel, elapsed, remaining, aimed;
        Text skipLabel;
        Image progress, handle;
        JObject drawn; // The play the menu was laid out for.
        RawImage playIcon, pauseIcon;
        GameObject controls, skip, bubble;
        bool transport, finished, preview;
        string sheet; // The list open above the controls: room, tracks, chapters or volume.
        int audioPage, subtitlePage, chapterRow;
        long skipTo, skipFrom;
        float hideAt, skipUntil, volumeShown;
        Action returnTo;
        long? scrub; // Where a drag or a held stick has reached. Nothing loads until it lets go.
        bool skimming;
        float glimpse; // Until when a skip shows the picture it is heading for.
        Previews previews;
        JToken previewsFor;
        RawImage still;
        Image frame;
        readonly UpNext upNext=new();
        JObject upcoming; // The next episode, once it is read.
        GameObject card;
        Text offer, coming, countdown, decline;
        Action preferCard;
        bool hushed; // The controls were put away while the movie was loading.
        Task stopping=Task.CompletedTask;
        string NextId => (string)movie?["episode"]?["nextId"];

        static string Clock(long ms)
        {
            var t = TimeSpan.FromMilliseconds(ms);
            return t.TotalHours >= 1 ? $"{(int)t.TotalHours}:{t.Minutes:00}:{t.Seconds:00}" : $"{t.Minutes}:{t.Seconds:00}";
        }

        static IDecoder CreateDecoder(bool withoutAudio)
        {
#if UNITY_ANDROID && !UNITY_EDITOR
            return new AndroidDecoder(withoutAudio);
#else
            return new MpvDecoder();
#endif
        }

        Action<string> leaveTo; // Shows the page for the movie being left, given its id.

        void Watch(JObject work,Selection choice,Action<string> leave)
        {
            leaveTo = leave;
            movie = work;
            selection = choice;
            sheet = null;
            returnTo = ()=>leave(choice.workId);
            scrub = null;
            changes++;
            upNext.Reset();
            upcoming = null;
            if (NextId != null) ReadNext(work,NextId);
            StartPlayer(choice);
        }

        void StartPlayer(Selection choice,bool paused=false,string saveForSeries=null)
        {
            player = new Playback(api,CreateDecoder,volume);
            _ = player.Start(choice,paused,saveForSeries,stopping);
            Transport();
        }

        async void ReadNext(JObject work,string id)
        {
            try
            {
                var next = await api.Send("GET","works/"+id);
                if (movie==work) upcoming = next;
            }
            catch (Exception e) { Debug.LogWarning("Kivo next episode unavailable: "+e.GetType().Name); }
        }

        bool Controls => controls && controls.activeSelf;

        void Wake()
        {
            if (!transport) return;
            hushed = false;
            if (controls) controls.SetActive(true);
            panel.Visible = true;
            hideAt = Time.unscaledTime+5;
        }

        void HideControls()
        {
            if (controls) controls.SetActive(false);
            hushed = player?.Loading==true;
            panel.Visible = skip && skip.activeSelf || Offered;
        }
        bool Offered => card && card.activeSelf;

        static readonly Color Bar=Hex(0x10131b), Open=Hex(0x303652);
        const int TrackLeft=196, TrackWidth=1048;

        void Transport()
        {
            Begin(Transport,false);
            transport = true;
            finished = false;
            skipFrom = -1;
            drawn = player.Play;
            var chapters=player.Play?["chapters"] as JArray;
            var next=NextId;
            skip=panel.Layer(()=>
            {
                panel.Area(1088,sheet==null?496:24,312,82,Accent,_=>{ player.Seek(skipTo); Wake(); });
                skipLabel=panel.Label("",1096,sheet==null?498:26,296,78,31,Ink,TextAnchor.MiddleCenter,true);
            });
            skip.SetActive(false);
            Image play=null;
            card=panel.Layer(()=>
            {
                panel.Solid(800,402,600,182,Bar);
                offer=panel.Label("",824,412,340,40,25,Muted,bold:true);
                countdown=panel.Label("",1130,412,246,40,25,Muted,TextAnchor.MiddleRight);
                coming=panel.Label("",824,450,552,48,31,bold:true);
                play=panel.Area(824,506,270,64,Accent,_=>PlayNext(next));
                panel.Label("Play now",828,508,262,60,29,Ink,TextAnchor.MiddleCenter,true);
                panel.Area(1106,506,270,64,Tile,_=>upNext.Hide());
                decline=panel.Label("",1110,508,262,60,29,null,TextAnchor.MiddleCenter,true);
            });
            card.SetActive(false);
            controls=panel.Layer(()=>
            {
                panel.Solid(40,596,1360,252,Bar);
                Image Tool(string icon,string label,int x,int w,Action act,bool on=false)
                {
                    var area=panel.Area(x,730,w,106,on?Open:Bar,_=>act());
                    Icon(icon,x+(w-42)/2f,742,42,on?Hex(0xc5ceff):Color.white);
                    panel.Label(label,x+2,790,w-4,38,23,on?Hex(0xc5ceff):Muted,TextAnchor.MiddleCenter);
                    return area;
                }
                // Play comes first, so a controller lands on it.
                panel.Prefer(panel.Area(662,728,116,110,Accent,_=>TogglePlay()));
                playIcon=Icon("Play",698,739,46,Ink); pauseIcon=Icon("Pause",697,739,46,Ink);
                playLabel=panel.Label("",664,792,112,38,23,Ink,TextAnchor.MiddleCenter,true);
                Tool("Rewind","Back 10",558,96,()=>Step(-1)); panel.Label("10",558,744,96,42,17,null,TextAnchor.MiddleCenter,true);
                Tool("Forward","Skip 10",786,96,()=>Step(1)); panel.Label("10",786,744,96,42,17,null,TextAnchor.MiddleCenter,true);
                Tool("Exit","Exit",64,104,ExitMovie);
                Tool("Room","Room",176,104,()=>OpenSheet("room"),sheet=="room");
                int right=1376;
                Image Right(string icon,string label,int w,Action act,string opens=null)
                {
                    right-=w;
                    var area=Tool(icon,label,right,w,act,opens!=null&&sheet==opens);
                    right-=6;
                    return area;
                }
                Right("Volume","Volume",104,()=>OpenSheet("volume"),"volume");
                Right("Tracks","Audio & subtitles",184,()=>OpenSheet("tracks"),"tracks");
                if (chapters?.Count>0) Right("Chapters","Chapters",104,()=>OpenSheet("chapters"),"chapters");
                if (next!=null) Right("Next","Next",84,()=>PlayNext(next));

                string series=(string)movie["episode"]?["seriesTitle"];
                panel.Label((series==null?"":series+"   ·   ")+Title(movie),72,606,900,54,33,bold:true);
                status=panel.Label("",980,606,388,54,26,Muted,TextAnchor.MiddleRight);
                elapsed=panel.Label("",72,664,118,54,27,null,TextAnchor.MiddleLeft,true);
                remaining=panel.Label("",1250,664,118,54,27,Muted,TextAnchor.MiddleRight);
                panel.Area(TrackLeft,664,TrackWidth,54,Bar,null,adjust:Skip,aim:Aim,drag:Scrub);
                panel.Box(TrackLeft,686,TrackWidth,10,Hex(0x474e68));
                progress=panel.Box(TrackLeft,686,1,10,Accent);
                if (chapters!=null && player.Duration>0)
                    foreach (var c in chapters)
                        if ((long)c["startMs"]>0) panel.Box(TrackLeft-1+TrackWidth*(float)(long)c["startMs"]/player.Duration,685,3,12,Bar);
                handle=panel.Box(TrackLeft-13,678,26,26,Color.white);
                if (sheet=="room") RoomSheet();
                if (sheet=="tracks") TracksSheet();
                if (sheet=="chapters" && chapters!=null) ChaptersSheet(chapters);
                if (sheet=="volume") VolumeSheet();
            });
            bubble=panel.Layer(()=>
            {
                frame=panel.Box(0,0,344,1,Bar);
                still=panel.Art(8,0,328,1);
                panel.Box(0,534,344,54,Color.white);
                aimed=panel.Label("",8,535,328,52,27,Ink,TextAnchor.MiddleCenter,true);
            });
            bubble.SetActive(false);
            resetHover=()=>
            {
                if (!bubble) return;
                if (scrub is long to) Glimpse(to);
                else if (Time.unscaledTime<glimpse) Glimpse(player.Position);
                else bubble.SetActive(false);
            };
            preferCard=()=>panel.Prefer(play);
            Wake();
            UpdateTransport();
        }

        // Pointing along the timeline shows the moment before you jump to it.
        void Aim(float at)
        {
            if (player.Duration>0 && scrub==null) Glimpse((long)(at*player.Duration));
        }

        void Glimpse(long time)
        {
            if (!Controls || player==null || player.Duration<=0) return;
            var chapter=(player.Play?["chapters"] as JArray)?.LastOrDefault(c=>(long)c["startMs"]<=time);
            string name=(string)chapter?["title"];
            aimed.text=Clock(time)+(string.IsNullOrEmpty(name)?"":"   "+name);
            bool ready=previews?.Show(time)==true;
            frame.enabled=still.enabled=ready;
            if (ready)
            {
                still.texture=previews.Picture;
                float h=Mathf.Min(300,328f*previews.Picture.height/previews.Picture.width);
                float w=h*previews.Picture.width/previews.Picture.height;
                still.rectTransform.sizeDelta=new Vector2(w,h);
                still.rectTransform.anchoredPosition=new Vector2(172-w/2,h-526);
                frame.rectTransform.sizeDelta=new Vector2(344,h+16);
                frame.rectTransform.anchoredPosition=new Vector2(0,h-518);
            }
            float x=TrackLeft+TrackWidth*Mathf.Clamp01((float)time/player.Duration);
            ((RectTransform)bubble.transform).anchoredPosition=new Vector2(Mathf.Clamp(x-172,44,1052),0);
            bubble.SetActive(true);
            hideAt=Time.unscaledTime+5;
        }

        void Scrub(float at,bool done)
        {
            if (player==null || player.Duration<=0) return;
            scrub=(long)(at*player.Duration);
            if (done) Land(false);
        }

        // A pixel of the timeline is several seconds, so a drag settles for the nearest
        // keyframe and shows sooner. Skips are exact.
        void Land(bool exact)
        {
            if (scrub is long to) player?.Seek(to,exact);
            scrub=null;
            Wake();
        }

        void Skip(int direction)
        {
            player.Seek(player.Position+direction*10000);
            glimpse=Time.unscaledTime+1.2f;
            Wake();
        }

        // The stick held to one side: 10 seconds a step, then 30, then 60.
        public void Skim(int direction,int repeats)
        {
            if (!transport || finished || player==null || player.Duration<=0) return;
            skimming=true;
            long step=repeats>=15?60000:repeats>=5?30000:10000;
            scrub=Math.Max(0,Math.Min(player.Duration,(scrub??player.Position)+direction*step));
            Wake();
        }

        public void EndSkim()
        {
            if (!skimming) return;
            skimming=false;
            if (transport && !finished) Land(true);
            else scrub=null;
        }

        void OpenSheet(string name)
        {
            sheet=sheet==name?null:name;
            audioPage=subtitlePage=0;
            chapterRow=-1;
            Transport();
        }

        // A list row with a check beside the current choice.
        Image Row(string label,int x,int y,int w,bool on,Action act)
        {
            var area=panel.Area(x,y,w,62,on?Open:Bar,_=>act());
            if (on) Icon("Check",x+14,y+16,30,Hex(0xc5ceff));
            panel.Label(label,x+58,y,w-68,62,27,on?Hex(0xc5ceff):Color.white,bold:on);
            return area;
        }

        void UpdateTransport()
        {
            if (!transport || player==null || finished) return;
            if (player.AudioBlocked)
            {
                finished=true;
                sheet=null;
                panel.Visible=true;
                panel.Clear();
                panel.Box(0,245,1440,374,Ink);
                panel.Label("Headset audio stopped responding",52,266,1330,74,43,bold:true);
                panel.Label("Try audio again or keep watching without sound. Restart Lepton if it persists.",
                    52,348,1330,86,30,Muted);
                void Resume(bool muted) { player.RestartAudio(muted); Transport(); }
                panel.Button("Exit",52,468,222,ExitMovie);
                panel.Button("Retry audio",302,468,373,()=>Resume(false),true);
                panel.Button("Watch muted",703,468,412,()=>Resume(true));
                return;
            }
            string nextId=NextId,series=(string)movie["episode"]?["seriesId"];
            if (player.Ended && nextId!=null && upNext.PlaysOn) { PlayOn(nextId); return; }
            if (player.Ended && nextId==null && series!=null)
            {
                returnTo=()=>Detail(series);
                ExitMovie();
                return;
            }
            if (player.Error!=null || player.Ended)
            {
                bool more=player.Ended && nextId!=null;
                finished=true;
                sheet=null;
                panel.Visible=true;
                panel.Clear();
                panel.Box(0,285,1440,298,Ink);
                panel.Label(player.Error ?? (more && upNext.Appears==UpNext.Phase.Asking ? "Still watching?" : Title(movie)),44,315,1335,100,38,bold:true);
                panel.Button("Exit",44,449,230,ExitMovie);
                panel.Button(player.Ended?"Replay":"Retry",300,449,274,()=>
                {
                    selection.positionMs=player.Ended?0:player.Position>0?player.Position:selection.positionMs;
                    stopping=player.Close();
                    StartPlayer(selection);
                },!more);
                if (nextId!=null) panel.Button("Next episode",765,449,382,()=>PlayNext(nextId),more);
                return;
            }
            // Chapters and tracks arrive once the server has started the play.
            if (drawn!=player.Play) { Transport(); return; }
            if (scrub!=null && !skimming && !panel.Dragging) scrub=null;
            if (previewsFor!=player.Play)
            {
                previews?.Dispose();
                previewsFor=player.Play;
                previews=previewsFor==null?null:new Previews(api,previewsFor["previews"]);
            }
            // Have the pictures around here ready before they are asked for.
            if (scrub==null && !player.Loading && bubble && !bubble.activeSelf) previews?.Show(player.Position);
            var markers = player.Play?["markers"];
            if (nextId!=null && player.Play!=null)
                upNext.Follow(player.Position,player.Duration,UpNext.Credits(markers),player.Playing && sheet==null && scrub==null,Time.unscaledDeltaTime);
            if (upNext.Due) { PlayOn(nextId); return; }
            bool offered=upNext.Shows && sheet==null;
            if (offered)
            {
                offer.text=upNext.Now==UpNext.Phase.Asking ? "Still watching?" : "Up next";
                coming.text=upcoming==null ? "Next episode" : Title(upcoming);
                countdown.text=upNext.Now==UpNext.Phase.Counting ? $"Playing in {upNext.Seconds} s" : "";
                decline.text=upNext.AtCredits ? "Watch credits" : "Hide";
            }
            if (offered!=card.activeSelf)
            {
                card.SetActive(offered);
                if (offered && !Controls) preferCard();
            }
            var marker = markers?.FirstOrDefault(m=>(string)m["kind"] is "intro" or "recap" or "credits" &&
                (long)m["endMs"]-(long)m["startMs"]>=3000 && (long)m["startMs"]<=player.Position && player.Position<(long)m["endMs"]);
            if (marker!=null)
            {
                skipLabel.text="Skip "+marker["kind"];
                skipTo=(long)marker["endMs"];
                // Offer it for a while on its own, then only alongside the controls.
                if (skipFrom!=(long)marker["startMs"]) { skipFrom=(long)marker["startMs"]; skipUntil=Time.unscaledTime+10; }
            }
            skip.SetActive(marker!=null && !offered && (Controls || Time.unscaledTime<skipUntil));
            if (!player.Loading) hushed=false;
            else if (!hushed) Wake();
            if (sheet!=null || panel.Stirred || panel.Dragging || (player.Paused && Controls)) hideAt=Time.unscaledTime+5;
            if (Time.unscaledTime>hideAt && Controls) HideControls();
            panel.Visible=Controls || skip.activeSelf || offered;
            if (!Controls) return;
            playLabel.text = player.Paused?"Play":"Pause";
            playIcon.enabled=player.Paused; pauseIcon.enabled=!player.Paused;
            long at=scrub??player.Position;
            long left=Math.Max(0,player.Duration-at);
            status.text=player.Paused ? "Paused" : player.RetryingAudio ? "Restarting audio…" :
                player.Loading ? "Buffering…" : player.WithoutAudio ? "Muted" : Time.unscaledTime<volumeShown ? $"Volume {volume}%" :
                left>0 ? "Ends at "+DateTime.Now.AddMilliseconds(left).ToString("h:mm tt") : "";
            elapsed.text=Clock(at);
            remaining.text="−"+Clock(left);
            float fill=TrackWidth*Mathf.Clamp01((float)at/Math.Max(1,player.Duration));
            progress.rectTransform.sizeDelta=new Vector2(fill,10);
            handle.rectTransform.anchoredPosition=new Vector2(TrackLeft-13+fill,-678);
        }

        void ExitMovie()
        {
            LeaveMovie();
            returnTo();
        }

        void LeaveMovie()
        {
            if (player!=null) stopping=player.Close();
            player=null;
            sheet=null;
            scrub=null;
            skimming=false;
            previews?.Dispose();
            previews=null;
            previewsFor=null;
        }

        void PlayOn(string id)
        {
            upNext.PlayedOn();
            PlayNext(id);
        }

        void PlayNext(string id)
        {
            var known=(string)upcoming?["id"]==id ? upcoming : null;
            LeaveMovie();
            void Start(JObject work) => Watch(work,new Selection { workId=id },leaveTo);
            if (known!=null) { Start(known); return; }
            history.Push(returnTo);
            void Load() => Read(Load,"works/"+id,work=>{ history.Pop(); Start(work); });
            Load();
        }

        // Audio on the left, subtitles on the right, over the lower corner of the picture.
        void TracksSheet()
        {
            const int x=620,y=150,wide=376,rows=5;
            panel.Solid(x,y,780,434,Bar);
            panel.Label("Audio",x+24,y+12,300,54,28,Muted,bold:true);
            panel.Label("Subtitles",x+24+wide,y+12,300,54,28,Muted,bold:true);
            var play=player.Play;
            var version=movie["versions"].FirstOrDefault(v=>(string)v["id"]==(string)play?["versionId"]);
            bool Chosen(string id) => play?["tracks"]?.Any(t=>(string)t["trackId"]==id && (bool?)t["selected"]==true)==true;
            void Column(string type,int left,int first,Action<int> page)
            {
                var items=new List<(string label,bool on,Action act)>();
                var tracks=version?["tracks"]?.Where(t=>(string)t["type"]==type).ToList()??new List<JToken>();
                if (type=="audio" && player.WithoutAudio) items.Add(("Turn sound back on",false,()=>{ player.RestartAudio(false); OpenSheet(null); }));
                if (type=="subtitle") items.Add(("Off",!tracks.Any(t=>Chosen((string)t["id"])),()=>SwitchTrack(type,"off")));
                foreach (var track in tracks)
                {
                    string id=(string)track["id"];
                    items.Add(((string)track["fullName"]??(string)track["name"],Chosen(id),()=>SwitchTrack(type,id)));
                }
                if (items.Count==0) { panel.Label("None",left+58,y+70,300,62,27,Muted); return; }
                bool more=items.Count>rows;
                int shown=more?rows-1:rows;
                for (int i=0;i<shown && first*shown+i<items.Count;i++)
                {
                    var item=items[first*shown+i];
                    var row=Row(item.label,left,y+70+i*70,wide-12,item.on,()=>{ if (item.on) OpenSheet(null); else item.act(); });
                    if (item.on || i==0) panel.Prefer(row);
                }
                int pages=(items.Count+shown-1)/shown;
                if (more) panel.Button($"More   {first+1} of {pages}",left,y+70+shown*70,wide-12,()=>page((first+1)%pages),false,62);
            }
            Column("subtitle",x+12+wide,subtitlePage,n=>{ subtitlePage=n; Transport(); });
            Column("audio",x+12,audioPage,n=>{ audioPage=n; Transport(); });
        }

        void ChaptersSheet(JArray chapters)
        {
            const int x=780,y=150,rows=6;
            int current=chapters.ToList().FindLastIndex(c=>(long)c["startMs"]<=player.Position);
            int last=Math.Max(0,chapters.Count-rows);
            chapterRow=Mathf.Clamp(chapterRow<0?current-1:chapterRow,0,last);
            void Show(int row)
            {
                row=Mathf.Clamp(row,0,last);
                if (row==chapterRow) return;
                chapterRow=row;
                Transport();
            }
            panel.Solid(x,y,620,434,Bar);
            for (int i=0;i<Math.Min(rows,chapters.Count);i++)
            {
                int index=chapterRow+i;
                long start=(long)chapters[index]["startMs"];
                var row=Row($"{Clock(start)}    {chapters[index]["title"]}",x+12,y+10+i*69,last>0?556:596,index==current,()=>{ player.Seek(start); OpenSheet(null); });
                if (index==current) panel.Prefer(row);
            }
            if (last==0) return;
            panel.Area(x+576,y+10,34,414,Bar,null,vertical:true,drag:(f,_)=>Show(Mathf.RoundToInt(last*f)));
            float height=414f*rows/chapters.Count;
            panel.Box(x+588,y+10+(414-height)*chapterRow/last,10,height,Hex(0x6a7186));
            scroll=amount=>Show(chapterRow+amount);
        }

        void VolumeSheet()
        {
            const int x=880,y=464,w=520;
            panel.Solid(x,y,w,120,Bar);
            var number=panel.Label(volume+"%",x+w-112,y+20,92,80,30,null,TextAnchor.MiddleRight,true);
            Image fill=null,knob=null;
            void Set(float f)
            {
                volume=Mathf.Clamp(Mathf.RoundToInt(f*20)*5,0,100);
                PlayerPrefs.SetInt("volume",volume);
                player.SetVolume(volume);
                number.text=volume+"%";
                fill.rectTransform.sizeDelta=new Vector2(3.4f*volume,10);
                knob.rectTransform.anchoredPosition=new Vector2(x+27+3.4f*volume,-(y+47));
            }
            var slider=panel.Area(x+20,y+20,380,80,Bar,null,adjust:d=>Set(volume/100f+d*.05f),drag:(f,_)=>Set((f*380-20)/340));
            panel.Box(x+40,y+55,340,10,Hex(0x474e68));
            fill=panel.Box(x+40,y+55,3.4f*volume,10,Accent);
            knob=panel.Box(x+27+3.4f*volume,y+47,26,26,Color.white);
            panel.Prefer(slider);
        }

        void SwitchTrack(string type,string id)
        {
            var last=player;
            var choice=new Selection { workId=selection.workId, versionId=(string)last.Play?["versionId"]??selection.versionId,
                audioTrackId=selection.audioTrackId, subtitleTrackId=selection.subtitleTrackId, positionMs=last.Position };
            if (type=="audio") choice.audioTrackId=id;
            else choice.subtitleTrackId=id;
            selection=choice;
            sheet=null;
            stopping=last.Close();
            // An episode's choice also holds for the rest of its series.
            StartPlayer(choice,last.Paused,type);
        }
    }
}
