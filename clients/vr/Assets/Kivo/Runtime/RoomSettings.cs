using System;
using UnityEngine;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    public sealed partial class Cinema
    {
        void LoadRoom()
        {
            scale=PlayerPrefs.GetFloat("scale."+scene,PlayerPrefs.GetFloat("scale",1));
            lift=PlayerPrefs.GetFloat("lift."+scene,PlayerPrefs.GetFloat("lift",0));
            lights=PlayerPrefs.GetFloat("lights."+scene,PlayerPrefs.GetFloat("lights",.65f));
            giant=PlayerPrefs.GetInt("theater.giant",0)==1;
        }

        void Settings()
        {
            Begin(Settings);
            panel.Label("Room & screen",42,21,820,83,48,bold:true);
            panel.Button("Recenter",890,28,244,Center,false,74);
            panel.Button("Done",1150,28,250,Back,true,74);
            for(int i=0;i<Rooms.Names.Length;i++)
            {
                int index=i,x=40+i%2*346,y=130+i/2*204;
                bool active=scene==i && !room.Blackout;
                panel.Area(x,y,330,190,active?Accent:Tile,_=>
                {
                    room.Blackout=false;
                    if (scene!=index) Move(index);
                    else Settings();
                });
                var image=panel.Art(x+5,y+5,320,132);
                image.texture=Resources.Load<Texture2D>("Room"+i);
                image.uvRect=new Rect(0,.125f,1,.75f);
                image.enabled=image.texture!=null;
                panel.Label(Rooms.Names[i],x+15,y+137,299,50,28,active?Ink:Color.white,TextAnchor.MiddleCenter,true);
            }
            panel.Button("Blackout",40,753,330,()=>{room.Blackout=!room.Blackout; Settings();},room.Blackout);
            panel.Button("Look around",386,753,330,()=>{preview=true; panel.Visible=false;});
            panel.Box(744,132,2,693,Tile);
            panel.Label(Rooms.Names[scene],778,125,610,56,36,bold:true);
            panel.Button("Seat    ·    "+Rooms.Seats[scene][SeatIndex].Name,778,192,621,()=>Push(ChooseSeat));
            if (scene==2)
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
            int top=scene==2?380:293;
            if (Giant)
                panel.Label("The front seat and full screen keep the original picture shape.",778,top,604,150,31,Muted);
            else
            {
                Adjust(top,"Screen size",scale.ToString("P0"),(scale-.65f)/.6f,
                    f=>PlayerPrefs.SetFloat("scale."+scene,scale=.65f+Snap(f,12)*.6f));
                Adjust(top+119,"Screen height",$"{lift:+0.0;-0.0;0} m",(lift+.3f)/1.5f,
                    f=>PlayerPrefs.SetFloat("lift."+scene,lift=Snap(f,15)*1.5f-.3f));
            }
            if (!room.Blackout) Adjust(top+(Giant?154:238),"Room light",lights.ToString("P0"),lights,
                f=>PlayerPrefs.SetFloat("lights."+scene,lights=Snap(f,20)));
            panel.Button("Reset room",778,753,302,()=>
            {
                foreach(string key in new[]{"scale","lift","lights","seat"}) PlayerPrefs.DeleteKey(key+"."+scene);
                PlayerPrefs.SetFloat("scale."+scene,1);
                PlayerPrefs.SetFloat("lift."+scene,0);
                PlayerPrefs.SetFloat("lights."+scene,.65f);
                if (scene==2) PlayerPrefs.DeleteKey("theater.giant");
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
