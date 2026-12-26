using System;
using System.Collections.Generic;
using System.Linq;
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
        Text status, pauseLabel, skipLabel, elapsed, remaining;
        Image progress, handle, skipButton;
        bool transport, finished, preview;
        long skipTo;
        float hideAt;
        Action returnTo;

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

        void Watch(JObject work,Selection choice)
        {
            movie = work;
            selection = choice;
            returnTo = redraw;
            player = new Playback(api,CreateDecoder,volume);
            _ = player.Start(choice);
            Transport();
        }

        void Wake()
        {
            if (!transport) return;
            panel.Visible = true;
            hideAt = Time.unscaledTime+5;
        }

        void Transport()
        {
            Begin(Transport,false);
            transport = true;
            finished = false;
            Wake();
            panel.Box(34,506,1372,342,Hex(0x0b1020));
            panel.Label(Title(movie),72,516,902,70,37,bold:true);
            status=panel.Label("",980,516,386,70,26,Muted,TextAnchor.MiddleRight);
            elapsed=panel.Label("",72,588,148,70,27,null,TextAnchor.MiddleLeft,true);
            remaining=panel.Label("",1218,588,148,70,27,Muted,TextAnchor.MiddleRight);
            panel.Area(220,587,998,72,Hex(0x11172a),f=>
            {
                if (player.Duration>0) player.Seek((long)(f*player.Duration));
                Wake();
            });
            panel.Box(220,618,998,10,Hex(0x474e68));
            progress=panel.Box(220,618,1,10,Accent);
            handle=panel.Box(207,610,26,26,Color.white);
            panel.Button("Stop",70,703,145,ExitMovie,false,92);
            panel.Button("Room",229,703,164,()=>Push(Settings),false,92);
            panel.Button("−10 s",442,703,146,()=>Step(-1),false,92);
            pauseLabel=panel.Button("Pause",602,683,236,TogglePlay,true,130);
            pauseLabel.resizeTextMaxSize=40;
            panel.Button("+10 s",852,703,146,()=>Step(1),false,92);
            panel.Button("Tracks",1046,703,151,()=>Push(Tracks),false,92);
            panel.Button("Chapters",1211,703,162,()=>Push(Chapters),false,92);
            skipLabel = panel.Button("",1056,407,312,()=>{ player.Seek(skipTo); Wake(); },true);
            skipButton = panel.Root.GetChild(panel.Root.childCount-2).GetComponent<Image>();
        }

        void UpdateTransport()
        {
            if (!transport || player==null || finished) return;
            if (player.AudioBlocked)
            {
                finished=true;
                panel.Visible=true;
                panel.Clear();
                panel.Box(0,245,1440,374,Ink);
                panel.Label("Headset audio stopped responding",52,266,1330,74,43,bold:true);
                panel.Label("Try audio again or keep watching without sound. Restart Lepton if it persists.",
                    52,348,1330,86,30,Muted);
                void Resume(bool muted) { player.RestartAudio(muted); Transport(); }
                panel.Button("Stop",52,468,222,ExitMovie);
                panel.Button("Retry audio",302,468,373,()=>Resume(false),true);
                panel.Button("Watch muted",703,468,412,()=>Resume(true));
                return;
            }
            if (player.Error!=null || player.Ended)
            {
                finished=true;
                panel.Visible=true;
                panel.Clear();
                panel.Box(0,285,1440,298,Ink);
                panel.Label(player.Error ?? Title(movie),44,315,1335,100,38,bold:true);
                panel.Button("Back",44,449,230,ExitMovie);
                panel.Button(player.Ended?"Replay":"Retry",300,449,274,()=>
                {
                    selection.positionMs=player.Ended?0:player.Position>0?player.Position:selection.positionMs;
                    player = new Playback(api,CreateDecoder,volume);
                    _=player.Start(selection);
                    Transport();
                },true);
                if (movie["episode"]?["nextId"] is JToken id)
                    panel.Button("Next episode",765,449,382,()=>{ ExitMovie(); Push(()=>Detail((string)id)); });
                return;
            }
            var marker = player.Play?["markers"]?.FirstOrDefault(m=>(long)m["startMs"]<=player.Position && player.Position<(long)m["endMs"]);
            skipLabel.enabled = skipButton.enabled = marker!=null;
            if (marker!=null)
            {
                skipLabel.text="Skip "+marker["kind"];
                skipTo=(long)marker["endMs"];
            }
            if (player.Loading || marker!=null) Wake();
            if (player.Paused && panel.Visible) hideAt=Time.unscaledTime+5;
            if (Time.unscaledTime>hideAt) panel.Visible=false;
            if (!panel.Visible) return;
            pauseLabel.text = player.Paused?"Play":"Pause";
            status.text=player.Paused ? "Paused" : player.RetryingAudio ? "Restarting audio…" :
                player.Loading ? "Buffering…" : player.WithoutAudio ? "Muted  ·  Tracks" : $"Volume  {volume}%";
            elapsed.text=Clock(player.Position);
            remaining.text="−"+Clock(Math.Max(0,player.Duration-player.Position));
            float fill=998f*Mathf.Clamp01((float)player.Position/Math.Max(1,player.Duration));
            progress.rectTransform.sizeDelta=new Vector2(fill,10);
            handle.rectTransform.anchoredPosition=new Vector2(207+fill,-610);
        }

        void ExitMovie()
        {
            _=player.Close();
            player=null;
            returnTo();
        }

        void Tracks()
        {
            var options=new List<(string,Action)>();
            if (player.WithoutAudio)
                options.Add(("Retry headset audio",()=>{ player.RestartAudio(false); Back(); }));
            var play=player.Play;
            var version=movie["versions"].FirstOrDefault(v=>(string)v["id"]==(string)play?["versionId"]);
            if (version!=null)
            {
                options.Add(("Subtitles off",()=>SwitchTrack("subtitle","off")));
                foreach (var track in version["tracks"])
                {
                    var type=(string)track["type"];
                    if (type!="audio" && type!="subtitle") continue;
                    string id=(string)track["id"];
                    bool selected=play["tracks"].Any(t=>(string)t["trackId"]==id && (bool?)t["selected"]==true);
                    options.Add(($"{(selected?"• ":"")}{(type=="audio"?"Audio":"Sub")}   {track["name"]}   {track["title"]}",
                        ()=>SwitchTrack(type,id)));
                }
            }
            Options("Audio & subtitles",options);
        }

        async void SwitchTrack(string type,string id)
        {
            var current=player;
            var choice = new Selection { workId=selection.workId, versionId=(string)current.Play["versionId"],
                audioTrackId=selection.audioTrackId, subtitleTrackId=selection.subtitleTrackId, positionMs=current.Position };
            if (type=="audio") choice.audioTrackId=id;
            else choice.subtitleTrackId=id;
            Begin(Transport);
            panel.Label("Switching tracks…",50,300,1250,120);
            var cancel=page.Token;
            await current.Close();
            if (cancel.IsCancellationRequested) return;
            selection=choice;
            player=new Playback(api,CreateDecoder,volume);
            _=player.Start(choice,current.Paused);
            Back();
        }

        void Chapters()
        {
            var options = new List<(string,Action)>();
            if (player.Play?["chapters"] is JArray chapters)
                foreach (var c in chapters)
                {
                    long start=(long)c["startMs"];
                    options.Add(($"{Clock(start)}    {c["title"]}",()=>{ player.Seek(start); Back(); }));
                }
            Options("Chapters",options);
        }

        void Settings()
        {
            Begin(Settings);
            panel.Label("Screen & environment",50,31,1000,89,51,bold:true);
            panel.Button("Done",1130,34,240,Back,true);
            string[] names = { "Hearth", "Moon", "Grand theater" };
            for (int i=0;i<names.Length;i++)
            {
                int index=i;
                panel.Button(names[i],50+i*450,163,428,()=>Move(index),scene==i,112);
            }
            void Adjust(int y,string name,string value,Action<int> change)
            {
                panel.Label(name,58,y,550,77);
                panel.Button("−",725,y,162,()=>{change(-1); Settings();});
                panel.Label(value,903,y,278,78,34,Accent,TextAnchor.MiddleCenter);
                panel.Button("+",1200,y,168,()=>{change(1); Settings();});
            }
            Adjust(321,"Screen size",$"{scale:P0}",d=>PlayerPrefs.SetFloat("scale",scale=Mathf.Clamp(scale+d*.05f,.65f,1.25f)));
            Adjust(420,"Screen height",$"{lift:+0.00;-0.00;0} m",d=>PlayerPrefs.SetFloat("lift",lift=Mathf.Clamp(lift+d*.1f,-.3f,1.2f)));
            Adjust(519,"Room light",$"{lights:P0}",d=>PlayerPrefs.SetFloat("lights",lights=Mathf.Clamp01(lights+d*.1f)));
            Adjust(618,"Volume",$"{volume}%",d=>
            {
                PlayerPrefs.SetInt("volume",volume=Mathf.Clamp(volume+d*5,0,100));
                player?.SetVolume(volume);
            });
            panel.Button("Recenter",50,740,325,Center);
            panel.Button("Look around",398,740,401,()=>{ preview=true; panel.Visible=false; });
            panel.Button("Seat    /    "+Rooms.Seats[scene][SeatIndex].Name,827,740,535,()=>Push(ChooseSeat),true);
        }
    }
}
