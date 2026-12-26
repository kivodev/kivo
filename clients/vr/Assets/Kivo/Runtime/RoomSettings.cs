using System;
using UnityEngine;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    public sealed partial class Cinema
    {
        const int RoomRows=3;
        string tab;
        int roomRow;

        void LoadRoom()
        {
            tab=Rooms.All[scene].Tab;
            // Bring the current room into view.
            roomRow=Mathf.Max(0,Rooms.Listed(tab).IndexOf(scene)/2-RoomRows+1);
            scale=Mathf.Min(Rooms.All[scene].LargestScale,PlayerPrefs.GetFloat("scale."+RoomId,PlayerPrefs.GetFloat("scale",1)));
            lift=PlayerPrefs.GetFloat("lift."+RoomId,PlayerPrefs.GetFloat("lift",0));
            lights=PlayerPrefs.GetFloat("lights."+RoomId,PlayerPrefs.GetFloat("lights",.65f));
            giant=PlayerPrefs.GetInt("theater.giant",0)==1;
        }

        void Settings()
        {
            Begin(Settings);
            panel.Label("Room & screen",42,21,820,83,48,bold:true);
            panel.Button("Recenter",890,28,244,Center,false,74);
            panel.Button("Done",1150,28,250,Back,true,74);
            var rooms=Rooms.Listed(tab);
            for (int i=0;i<Rooms.Tabs.Length;i++)
            {
                string name=Rooms.Tabs[i];
                const int gap=10;
                int wide=(676-gap*(Rooms.Tabs.Length-1))/Rooms.Tabs.Length;
                panel.Button(name,40+i*(wide+gap),130,wide,()=>{ tab=name; roomRow=0; Settings(); },tab==name,64);
            }
            // Three rows of two. Longer lists scroll like the poster grid.
            int lastRow=Mathf.Max(0,(rooms.Count+1)/2-RoomRows);
            roomRow=Mathf.Clamp(roomRow,0,lastRow);
            int tile=lastRow>0?309:330;
            for(int i=roomRow*2;i<Mathf.Min(rooms.Count,(roomRow+RoomRows)*2);i++)
            {
                int index=rooms[i],x=40+i%2*(tile+16),y=208+(i/2-roomRow)*178;
                bool active=scene==index && !room.Blackout;
                panel.Area(x,y,tile,166,active?Accent:Tile,_=>
                {
                    room.Blackout=false;
                    if (scene!=index) Move(index);
                    else Settings();
                });
                var image=panel.Art(x+5,y+5,tile-10,116);
                image.texture=Resources.Load<Texture2D>("Room"+index);
                float crop=116f/(tile-10)*16/9;
                image.uvRect=new Rect(0,(1-crop)/2,1,crop);
                image.enabled=image.texture!=null;
                panel.Label(Rooms.All[index].Name,x+15,y+121,tile-31,43,28,active?Ink:Color.white,TextAnchor.MiddleCenter,true);
            }
            if (lastRow>0)
            {
                void Show(int row)
                {
                    row=Mathf.Clamp(row,0,lastRow);
                    if (row==roomRow) return;
                    roomRow=row;
                    Settings();
                }
                panel.Area(690,208,39,522,Tile,f=>Show(Mathf.RoundToInt(lastRow*f)),vertical:true);
                float height=522f*RoomRows/(lastRow+RoomRows);
                panel.Box(701,208+(522-height)*roomRow/lastRow,17,height,Accent);
                scroll=amount=>Show(roomRow+amount);
            }
            panel.Button("Blackout",40,753,330,()=>{room.Blackout=!room.Blackout; Settings();},room.Blackout);
            panel.Button("Look around",386,753,330,()=>{preview=true; panel.Visible=false;});
            panel.Box(744,132,2,693,Tile);
            panel.Label(Rooms.All[scene].Name,778,125,610,56,36,bold:true);
            panel.Button("Seat    ·    "+Rooms.All[scene].Seats[SeatIndex].Name,778,192,621,()=>Push(ChooseSeat));
            if (RoomId==2)
            {
                panel.Button("Standard",778,287,302,()=>Move(scene,null,false),!Giant);
                panel.Button("Giant screen",1097,287,302,()=>Move(scene,null,true),Giant);
            }
            void Adjust(int y,string title,string value,float fraction,Action<float> change)
            {
                const int x=778,w=621;
                panel.Label(title,x,y,365,46,29,bold:true);
                panel.Label(value,x+365,y,256,46,28,Muted,TextAnchor.MiddleRight);
                void Set(float f) { change(Mathf.Clamp01(f)); Settings(); }
                panel.Area(x,y+49,w,59,Tile,Set,adjust:d=>Set(fraction+d/(title=="Screen size"?12f:title=="Screen height"?15f:20f)));
                panel.Box(x+20,y+75,w-40,8,Hex(0x555b6c));
                float fill=Mathf.Clamp01(fraction)*(w-40);
                panel.Box(x+20,y+75,fill,8,Accent);
                panel.Box(x+8+fill,y+62,24,34,Color.white);
            }
            float Snap(float v,int steps) => Mathf.Round(v*steps)/steps;
            int top=RoomId==2?380:293;
            if (Giant)
                panel.Label("The front seat and full screen keep the original picture shape.",778,top,604,150,31,Muted);
            else
            {
                float span=Rooms.All[scene].LargestScale-.65f;
                Adjust(top,"Screen size",scale.ToString("P0"),(scale-.65f)/span,
                    f=>PlayerPrefs.SetFloat("scale."+RoomId,scale=.65f+Snap(f,12)*span));
                Adjust(top+119,"Screen height",$"{lift:+0.0;-0.0;0} m",(lift+.3f)/1.5f,
                    f=>PlayerPrefs.SetFloat("lift."+RoomId,lift=Snap(f,15)*1.5f-.3f));
            }
            if (!room.Blackout) Adjust(top+(Giant?154:238),"Room light",lights.ToString("P0"),lights,
                f=>PlayerPrefs.SetFloat("lights."+RoomId,lights=Snap(f,20)));
            panel.Button("Reset room",778,753,302,()=>
            {
                foreach(string key in new[]{"scale","lift","lights","seat"}) PlayerPrefs.DeleteKey(key+"."+RoomId);
                PlayerPrefs.SetFloat("scale."+RoomId,1);
                PlayerPrefs.SetFloat("lift."+RoomId,0);
                PlayerPrefs.SetFloat("lights."+RoomId,.65f);
                if (RoomId==2) PlayerPrefs.DeleteKey("theater.giant");
                room.Blackout=false;
                LoadRoom();
                Move(scene);
            });
            panel.Button("Volume   "+volume+"%",1097,753,302,()=>Push(VolumePanel));
        }

        void VolumePanel()
        {
            Begin(VolumePanel);
            panel.Label("Volume",54,46,800,70,48,bold:true);
            panel.Button("Done",1130,46,251,Back,true);
            panel.Label(volume+"%",55,274,1330,110,60,Accent,TextAnchor.MiddleCenter,true);
            void Set(float f)
            {
                volume=Mathf.Clamp(Mathf.RoundToInt(f*20)*5,0,100);
                PlayerPrefs.SetInt("volume",volume);
                player?.SetVolume(volume);
                VolumePanel();
            }
            panel.Area(90,425,1260,110,Tile,Set,adjust:d=>Set(volume/100f+d*.05f));
            panel.Box(114,473,1212,14,Hex(0x555b6c));
            panel.Box(114,473,12.12f*volume,14,Accent);
            panel.Box(100+12.12f*volume,451,28,58,Color.white);
        }
    }
}
