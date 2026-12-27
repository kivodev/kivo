using System;
using System.Linq;
using UnityEngine;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    // The same four parts make up the Room page and the list above the movie's controls.
    public sealed partial class Cinema
    {
        string[] Parts => Rooms.All[scene].Dark ? new[]{"Rooms","Seat","Screen"} : new[]{"Rooms","Seat","Screen","Scene"};
        string part="Rooms", tab;
        int roomRow;

        void LoadRoom()
        {
            tab=Rooms.All[scene].Tab;
            roomRow=-1;
            if (!Parts.Contains(part)) part="Seat";
            scale=Mathf.Clamp(Mathf.Round(PlayerPrefs.GetFloat("scale."+RoomId,PlayerPrefs.GetFloat("scale",1))*20)/20,.65f,Rooms.All[scene].LargestScale);
            lift=PlayerPrefs.GetFloat("lift."+RoomId,PlayerPrefs.GetFloat("lift",0));
            lights=PlayerPrefs.GetFloat("lights."+RoomId,PlayerPrefs.GetFloat("lights",.65f));
            giant=PlayerPrefs.GetInt("theater.giant",0)==1;
        }

        void Settings()
        {
            Begin(Settings);
            Header("Room");
            panel.Button("Recenter",1155,24,244,Center,false,72);
            RoomChoices(40,130,676,2,3,166,64);
            panel.Button("Hide menu",40,753,676,()=>{ preview=true; panel.Visible=false; });
            panel.Box(744,132,2,693,Tile);
            panel.Label(Rooms.All[scene].Name,778,125,621,56,36,bold:true);
            string open=part=="Rooms"?"Seat":part;
            PartTabs(Parts.Skip(1).ToArray(),open,778,188,621,Ink);
            ShowPart(open,778,276,621,460);
            panel.Button("Reset room",778,753,621,ResetRoom);
        }

        void RoomSheet()
        {
            const int x=40,y=96,w=700;
            panel.Solid(x,y,w,488,Bar);
            PartTabs(Parts,part,x+12,y+8,w-24,Bar);
            ShowPart(part,x+16,y+88,w-32,388);
        }

        void PartTabs(string[] names,string open,int x,int y,int w,Color back)
        {
            int each=w/names.Length;
            for (int i=0;i<names.Length;i++)
            {
                string name=names[i];
                bool on=name==open;
                var area=panel.Area(x+i*each,y,each-6,62,back,_=>{ part=name; redraw(); });
                panel.Label(name,x+i*each,y,each-6,58,29,on?Color.white:Muted,TextAnchor.MiddleCenter,on);
                panel.Box(x+i*each+8,y+61,each-22,4,on?Accent:Tile);
                if (on) panel.Prefer(area);
            }
        }

        void ShowPart(string name,int x,int y,int w,int h)
        {
            if (name=="Rooms") RoomChoices(x,y,w,3,2,154,54);
            if (name=="Seat") SeatMap(x,y,w,h);
            if (name=="Screen") ScreenPart(x,y,w);
            if (name=="Scene") ScenePart(x,y,w);
        }

        void RoomChoices(int x,int y,int w,int across,int rows,int tall,int tabTall)
        {
            const int gap=10;
            int wide=(w-gap*(Rooms.Tabs.Length-1))/Rooms.Tabs.Length;
            for (int i=0;i<Rooms.Tabs.Length;i++)
            {
                string name=Rooms.Tabs[i];
                panel.Button(name,x+i*(wide+gap),y,wide,()=>{ tab=name; roomRow=0; redraw(); },tab==name,tabTall);
            }
            y+=tabTall+14;
            var rooms=Rooms.Listed(tab);
            int lastRow=Mathf.Max(0,(rooms.Count+across-1)/across-rows);
            // Bring the current room into view.
            if (roomRow<0) roomRow=rooms.IndexOf(scene)/across-rows+1;
            roomRow=Mathf.Clamp(roomRow,0,lastRow);
            int tile=(w-(lastRow>0?46:0)-gap*(across-1))/across;
            for (int i=roomRow*across;i<Mathf.Min(rooms.Count,(roomRow+rows)*across);i++)
            {
                int index=rooms[i],left=x+i%across*(tile+gap),top=y+(i/across-roomRow)*(tall+gap);
                bool active=scene==index;
                panel.Area(left,top,tile,tall,active?Accent:Tile,_=>
                {
                    if (scene!=index) Move(index);
                });
                var image=panel.Art(left+5,top+5,tile-10,tall-50);
                image.texture=Resources.Load<Texture2D>("Room"+index);
                float crop=Mathf.Min(1,(tall-50f)/(tile-10)*16/9),side=Mathf.Min(1,(tile-10)/(tall-50f)*9/16);
                image.uvRect=new Rect((1-side)/2,(1-crop)/2,side,crop);
                image.enabled=image.texture!=null;
                panel.Label(Rooms.All[index].Name,left+10,top+tall-44,tile-20,42,27,active?Ink:Color.white,TextAnchor.MiddleCenter,true);
            }
            if (lastRow==0) return;
            void Show(int row)
            {
                row=Mathf.Clamp(row,0,lastRow);
                if (row==roomRow) return;
                roomRow=row;
                redraw();
            }
            int span=rows*(tall+gap)-gap;
            panel.Area(x+w-36,y,36,span,Tile,null,vertical:true,drag:(f,_)=>Show(Mathf.RoundToInt(lastRow*f)));
            float height=span*(float)rows/(lastRow+rows);
            panel.Box(x+w-26,y+(span-height)*roomRow/lastRow,16,height,Accent);
            scroll=amount=>Show(roomRow+amount);
        }

        void ScreenPart(int x,int y,int w)
        {
            if (RoomId==2)
            {
                Choice("Picture",new[]{"Standard","Giant"},Giant?1:0,x,y,w,i=>Move(scene,null,i==1));
                y+=82;
            }
            if (Giant)
            {
                panel.Label("Giant uses the front seat and fills the whole screen.",x,y,w,90,29,Muted);
                return;
            }
            float span=Rooms.All[scene].LargestScale-.65f;
            Slider("Size",()=>$"{scale*100:0}%",(scale-.65f)/span,.35f/span,Mathf.RoundToInt(span*20),x,y,w,
                f=>PlayerPrefs.SetFloat("scale."+RoomId,scale=Mathf.Round((.65f+f*span)*20)/20));
            Slider("Height",()=>$"{lift:+0.0;-0.0;0} m",(lift+.3f)/1.5f,.2f,15,x,y+128,w,
                f=>PlayerPrefs.SetFloat("lift."+RoomId,lift=f*1.5f-.3f));
        }

        void ScenePart(int x,int y,int w)
        {
            Slider("Room light",()=>$"{lights*100:0}%",lights,.65f,20,x,y,w,f=>PlayerPrefs.SetFloat("lights."+RoomId,lights=f));
            y+=124;
            foreach (var option in Rooms.All[scene].Options)
            {
                string key=option.Key+"."+RoomId;
                Choice(option.Name,option.Choices,Mathf.Clamp(PlayerPrefs.GetInt(key,0),0,option.Choices.Length-1),x,y,w,i=>
                {
                    if (moving) return;
                    PlayerPrefs.SetInt(key,i);
                    Move(scene,rebuild:true);
                });
                y+=74;
            }
        }

        void Choice(string name,string[] labels,int on,int x,int y,int w,Action<int> pick)
        {
            const int left=190,gap=8;
            int each=(w-left-gap*(labels.Length-1))/labels.Length;
            panel.Label(name,x,y,left-10,62,29,bold:true);
            for (int i=0;i<labels.Length;i++)
            {
                int index=i;
                panel.Button(labels[i],x+left+i*(each+gap),y,each,()=>{ if (index!=on) pick(index); },i==on,62);
            }
        }

        // The mark on the track is where the room normally has it.
        void Slider(string title,Func<string> value,float fraction,float normal,int steps,int x,int y,int w,Action<float> change)
        {
            panel.Label(title,x,y,330,46,29,bold:true);
            var number=panel.Label(value(),x+w-256,y,256,46,28,Muted,TextAnchor.MiddleRight);
            UnityEngine.UI.Image bar=null,knob=null;
            void Set(float f)
            {
                float to=Mathf.Round(Mathf.Clamp01(f)*steps);
                if (to==Mathf.Round(fraction*steps)) return;
                change(fraction=to/steps);
                number.text=value();
                Place();
            }
            void Place()
            {
                float fill=Mathf.Clamp01(fraction)*(w-40);
                bar.rectTransform.sizeDelta=new Vector2(fill,8);
                knob.rectTransform.anchoredPosition=new Vector2(x+8+fill,-(y+62));
            }
            panel.Area(x,y+49,w,59,Tile,null,adjust:d=>Set(fraction+d/(float)steps),drag:(f,_)=>Set((f*w-20)/(w-40)));
            panel.Box(x+20,y+75,w-40,8,Hex(0x555b6c));
            panel.Box(x+18+normal*(w-40),y+66,4,26,Hex(0x8d94a6));
            bar=panel.Box(x+20,y+75,1,8,Accent);
            knob=panel.Box(x+8,y+62,24,34,Color.white);
            Place();
        }

        void ResetRoom()
        {
            if (moving) return;
            foreach (string key in new[]{"scale","lift","lights","seat"}.Concat(Rooms.All[scene].Options.Select(o=>o.Key))) PlayerPrefs.DeleteKey(key+"."+RoomId);
            PlayerPrefs.SetFloat("scale."+RoomId,1);
            PlayerPrefs.SetFloat("lift."+RoomId,0);
            PlayerPrefs.SetFloat("lights."+RoomId,.65f);
            if (RoomId==2) PlayerPrefs.DeleteKey("theater.giant");
            Move(scene,rebuild:true);
        }
    }
}
