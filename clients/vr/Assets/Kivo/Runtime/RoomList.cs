using System;
using System.Collections.Generic;
using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        // Everything the app needs to know about a room apart from its geometry.
        internal sealed class Place
        {
            // Saved settings use this number. Never change it or give it to another room.
            public int Id;
            public string Name;
            public string Tab;
            public Action<Rooms> Build;
            public Seat[] Seats;
            // Metres from the first seat: picture distance, width at 100%, resting height, lowest bottom edge.
            public float Distance=6, Width=8.1f, Centre=1, Floor=-.85f;
            // Architecture around the picture may limit its width and its top edge. Zero means no limit.
            public float Widest, Top;
            // House lights while a film plays, as a share of the chosen level.
            public float Watching=.46f;
            public bool FilmLight, FrameWhenIdle;
            // Only the picture, so there is nothing to light.
            public bool Dark;
            // Camera angle for the preview picture.
            public float Yaw, Pitch;
            // What can be changed about this room. The first choice of each is how it normally looks.
            public Option[] Options=Array.Empty<Option>();
            // A whole number of the size slider's steps, so that 100% is always one of them.
            public float LargestScale => Widest>0 ? Mathf.Floor(Widest/Width*20+.01f)/20 : 1.25f;
        }

        internal sealed class Option
        {
            public readonly string Key, Name;
            public readonly string[] Choices;
            public Option(string key,string name,params string[] choices) { Key=key; Name=name; Choices=choices; }
        }
        static readonly Option Fire=new("fire","Fire","Lit","Out"), Snow=new("snow","Snow","Falling","Clear"),
            Aurora=new("aurora","Aurora","Bright","Faint","Off");
        static Option TimeOfDay(params string[] choices) => new("time","Time of day",choices);
        int Pick(string key) => PlayerPrefs.GetInt(key+"."+place.Id,0);

        // To add a room, add an entry with the next unused Id. Order here is the order in the picker.
        // Ids of removed rooms: 3, 8, 11, 12, 15.
        internal static readonly List<Place> All=new()
        {
            new() { Id=0, Name="Hearth", Tab="Indoors", Build=r=>r.Hearth(), Distance=4.75f, Width=5.82f, Top=3.48f, FrameWhenIdle=true, Yaw=-29, Options=new[] { new Option("time","Outside","Sunset","Night","Snow"), Fire },
                Seats=new[] { new Seat("Sofa",0,0,0), new Seat("Fireside",-2.45f,0,.72f),
                    new Seat("Reading side",2.45f,0,.72f), new Seat("Daybed",0,.24f,-2.28f) } },
            new() { Id=10, Name="Snowed In", Tab="Indoors", Build=r=>r.SnowedIn(), Distance=5.6f, Width=6.4f, Centre=.9f, Floor=-.75f,
                Widest=7.4f, Top=3.4f, FilmLight=true, Yaw=-33, Pitch=-1, Options=new[] { Snow, Fire },
                Seats=new[] { new Seat("Sofa",0,0,0,0,30), new Seat("Fireside",-2.3f,0,.9f,-400,-60),
                    new Seat("Reading chair",2.3f,0,.9f,400,-60), new Seat("Loft",0,2.95f,-2.7f,0,230) } },
            new() { Id=4, Name="Lakeside", Tab="Outdoors", Build=r=>r.Lakeside(), Yaw=-28, Pitch=3, Options=new[] { TimeOfDay("Sunset","Night") },
                Seats=new[] { new Seat("Pier",0,0,.2f), new Seat("Lantern",-1.945f,0,-1.158f), new Seat("Shore",1.945f,0,-1.158f) } },
            new() { Id=18, Name="Still Lake", Tab="Outdoors", Build=r=>r.StillLake(), Distance=7, Width=8.6f, Centre=1.3f, Watching=.44f,
                FilmLight=true, Yaw=180, Pitch=-9, Options=new[] { Aurora },
                Seats=new[] { new Seat("Dock",0,0,0,0,30), new Seat("Closer",0,0,1.2f,0,-120), new Seat("Farther",0,0,-2.6f,0,200) } },
            new() { Id=13, Name="Northern Lights", Tab="Outdoors", Build=r=>r.NorthernLights(), Distance=7, Width=8.4f, Centre=1.3f,
                FilmLight=true, Yaw=-42, Pitch=-6, Options=new[] { Aurora, Fire },
                Seats=new[] { new Seat("Dock",0,0,0), new Seat("By the fire",-1.75f,0,-1), new Seat("Boat side",1.75f,0,-1) } },
            new() { Id=5, Name="Campfire", Tab="Outdoors", Build=r=>r.Campfire(), Distance=7.7f, Width=9.55f, FilmLight=true, Yaw=8, Pitch=4, Options=new[] { TimeOfDay("Night","Dusk"), Fire },
                Seats=new[] { new Seat("Log",0,0,0), new Seat("Pines",-2,0,-1.35f), new Seat("Embers",2,0,-1.35f) } },
            new() { Id=14, Name="Canyon Camp", Tab="Outdoors", Build=r=>r.CanyonCamp(), Distance=7.7f, Width=9, Centre=1.4f,
                FilmLight=true, Yaw=46, Pitch=-2, Options=new[] { TimeOfDay("Night","Dusk"), Fire },
                Seats=new[] { new Seat("Campfire",0,0,0), new Seat("Tent side",-2.1f,0,-1), new Seat("Van side",2.1f,0,-1) } },
            new() { Id=19, Name="Dunes", Tab="Outdoors", Build=r=>r.Dunes(), Distance=7.7f, Width=9.4f, Centre=1.3f, Watching=.42f,
                FilmLight=true, Yaw=84, Pitch=1, Options=new[] { TimeOfDay("Dusk","Night") },
                Seats=new[] { new Seat("On the sand",0,0,0,0,30), new Seat("Closer",0,0,1.6f,0,-120), new Seat("Farther",0,.3f,-2.6f,0,200) } },
            new() { Id=1, Name="Moon", Tab="Space", Build=r=>r.Moon(), Floor=-1.06f, Pitch=6,
                Seats=new[] { new Seat("Landing",0,0,0), new Seat("Crater rim",-2.5f,.32f,-1.8f), new Seat("Overlook",2.5f,.22f,-1.8f) } },
            new() { Id=16, Name="Long Shadow", Tab="Space", Build=r=>r.LongShadow(), Distance=7, Width=8.8f, Centre=1.2f, Watching=.38f,
                FilmLight=true, Yaw=62, Pitch=6,
                Seats=new[] { new Seat("Valley floor",0,0,0,0,30), new Seat("Closer",0,0,1.6f,0,-120), new Seat("Farther",0,.3f,-2.6f,0,200) } },
            new() { Id=17, Name="Open Orbit", Tab="Space", Build=r=>r.OpenOrbit(), Distance=7, Width=8.8f, Centre=.4f, Floor=-3, Watching=.42f,
                Yaw=88, Pitch=2,
                Seats=new[] { new Seat("Drifting",0,0,0,0,30), new Seat("Closer",0,0,1.6f,0,-120), new Seat("Farther",0,0,-3,0,200) } },
            new() { Id=2, Name="Theater", Tab="Cinemas", Build=r=>r.Theater(), Distance=12, Width=13.4f, Centre=1.75f, Floor=-2.25f,
                FilmLight=true, FrameWhenIdle=true, Yaw=69, Pitch=1,
                Seats=new[] { new Seat("Center",0,0,.2f), new Seat("Front",0,-Rise*2,RowPitch*2+.2f), new Seat("Upper",0,Rise*2,.2f-RowPitch*2),
                    new Seat("Left",-SeatPitch*3,0,.2f), new Seat("Right",SeatPitch*3,0,.2f) } },
            new() { Id=6, Name="Starlight", Tab="Cinemas", Build=r=>r.Starlight(), Distance=22, Width=22.6f, Centre=-.5f, Floor=-7.6f,
                Widest=24.4f, Top=6.45f, Watching=.28f, FilmLight=true, Yaw=-34, Pitch=-3,
                Seats=new[] { new Seat("Balcony",0,0,0,0,112), new Seat("Main floor",0,-6.78f,3.4f,0,-48),
                    new Seat("Private box",-15.35f,-.2f,8.5f,-430,-90), new Seat("Back row",0,2.58f,-6.36f,0,262) } },
            new() { Id=7, Name="Grand Palace", Tab="Cinemas", Build=r=>r.Palace(), Distance=21.5f, Width=22.6f, Centre=-.7f, Floor=-7.7f,
                Widest=24.2f, Top=6.2f, Watching=.28f, FilmLight=true, Yaw=-24, Pitch=-3,
                Seats=new[] { new Seat("Mezzanine",0,0,0,0,112), new Seat("Main floor",0,-6.78f,3.4f,0,-48),
                    new Seat("Loge",-9.2f,0,.71f,-430,110), new Seat("Back row",0,2.58f,-6.36f,0,262) } },
            new() { Id=9, Name="Drive-in", Tab="Cinemas", Build=r=>r.DriveIn(), Distance=30, Width=30, Centre=6.4f, Floor=-2.4f,
                FilmLight=true, Yaw=-30, Pitch=6,
                Seats=new[] { new Seat("Truck bed",0,0,0,0,60), new Seat("Lawn chair",3.05f,-.86f,3.9f,400,-70), new Seat("Cab roof",0,1.5f,-1.5f,0,250) } },
            new() { Id=20, Name="Blackout", Tab="Cinemas", Build=_=>{}, Dark=true, Distance=7, Width=8, Centre=.2f, Floor=-4,
                Seats=new[] { new Seat("Middle",0,0,0,0,30), new Seat("Closer",0,0,1.4f,0,-120), new Seat("Farther",0,0,-2.6f,0,200) } }
        };

        // Tabs of the picker, in order. A room names the one it belongs to.
        internal static readonly string[] Tabs={"Cinemas","Indoors","Outdoors","Space"};

        // Position of a saved room, or the first room if it is gone.
        internal static int Find(int id) => Math.Max(0,All.FindIndex(p=>p.Id==id));

        // Positions in the full list for one tab of the picker.
        internal static List<int> Listed(string tab)
        {
            var found=new List<int>();
            for (int i=0;i<All.Count;i++) if (All[i].Tab==tab) found.Add(i);
            return found;
        }
    }
}
