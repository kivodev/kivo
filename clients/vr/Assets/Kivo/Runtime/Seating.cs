using System;
using System.Collections;
using UnityEngine;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        public readonly struct Seat
        {
            public readonly string Name;
            public readonly Vector3 Eye;

            // Where the big auditoriums draw this seat on the map, measured from the middle.
            public readonly Vector2? Map;

            public Seat(string name,float x,float y,float z,float mapX=0,float mapY=0)
            {
                Name=name;
                Eye=new Vector3(x,y,z);
                Map=mapX!=0||mapY!=0?new Vector2(mapX,mapY):null;
            }
        }

        const float RowPitch=1.62f, Rise=.49f, SeatPitch=1.05f;

        public void Sit(int index)
        {
            var eye=place.Seats[index].Eye;
            var facing=Quaternion.LookRotation(Vector3.forward*distance-new Vector3(eye.x,0,eye.z));
            root.localRotation=Quaternion.Inverse(facing);
            root.localPosition=root.localRotation*(-eye);
        }
    }

    public sealed partial class Cinema
    {
        bool moving;
        Material veil;
        Renderer curtain;
        int RoomId => Rooms.All[scene].Id;
        bool Giant => RoomId==2 && giant;
        bool giant;
        int SeatIndex => Giant ? 1 : Mathf.Clamp(PlayerPrefs.GetInt("seat."+RoomId,0),0,Rooms.All[scene].Seats.Length-1);

        void ChooseSeat()
        {
            Begin(ChooseSeat);
            panel.Label("Choose a seat",48,32,1050,88,48,bold:true);
            panel.Button("Back",1160,36,230,Back);
            panel.Box(394,161,652,12,Accent);
            panel.Label("SCREEN",450,188,540,52,26,Muted,TextAnchor.MiddleCenter);
            var seats=Rooms.All[scene].Seats;
            for (int i=0;i<seats.Length;i++)
            {
                int index=i;
                Vector3 p=seats[i].Eye;
                var x=720+p.x*(RoomId==2?145:172);
                var y=RoomId==2 ? 493-p.z*56 : 394-p.z*101;
                if (seats[i].Map is Vector2 spot) (x,y)=(720+spot.x,410+spot.y);
                panel.Button(seats[i].Name,x-150,y-54,300,()=>Move(scene,index),i==SeatIndex,108);
            }
            panel.Label("Current seat    /    "+seats[SeatIndex].Name,44,748,1352,66,31,Muted,TextAnchor.MiddleCenter);
        }

        void Move(int destination,int? seat=null,bool? preset=null)
        {
            if (!moving) StartCoroutine(ChangeView(destination,seat,preset));
        }

        IEnumerator ChangeView(int destination,int? seat,bool? preset)
        {
            moving=true;
            if (!veil)
            {
                veil=new Material(Resources.Load<Shader>("Fade"));
                var cover=GameObject.CreatePrimitive(PrimitiveType.Quad);
                Destroy(cover.GetComponent<Collider>());
                cover.transform.SetParent(head.transform,false);
                cover.transform.localPosition=Vector3.forward*.09f;
                curtain=cover.GetComponent<Renderer>();
                curtain.sharedMaterial=veil;
            }
            IEnumerator Fade(float from,float to)
            {
                for (float t=0;t<1;t+=Time.unscaledDeltaTime/.16f)
                {
                    veil.SetFloat("_Opacity",Mathf.SmoothStep(from,to,t));
                    yield return null;
                }
                veil.SetFloat("_Opacity",to);
            }
            curtain.enabled=true;
            yield return Fade(0,1);
            if (scene!=destination)
            {
                scene=destination;
                PlayerPrefs.SetInt("scene",RoomId);
                room.Dispose();
                room=new Rooms(world,scene);
                LoadRoom();
            }
            if (seat.HasValue || preset.HasValue)
            {
                if (RoomId==2) PlayerPrefs.SetInt("theater.giant",(giant=preset??false)?1:0);
                if (seat.HasValue) PlayerPrefs.SetInt("seat."+RoomId,seat.Value);
            }
            room.Sit(SeatIndex);
            Center();
            if (seat.HasValue)
            {
                Back();
                preview=true;
                panel.Visible=false;
            }
            else Settings();
            yield return null;
            yield return Fade(1,0);
            curtain.enabled=false;
            moving=false;
        }
    }
}
