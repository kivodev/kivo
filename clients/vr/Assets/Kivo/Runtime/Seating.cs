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

        // Seats as they lie in the room, fitted to the space given.
        void SeatMap(int x,int y,int w,int h)
        {
            const int wide=186,tall=66;
            panel.Box(x+w*.24f,y+4,w*.52f,10,Accent);
            panel.Label("SCREEN",x,y+16,w,38,24,Muted,TextAnchor.MiddleCenter);
            var seats=Rooms.All[scene].Seats;
            var spots=new Vector2[seats.Length];
            Vector2 low=Vector2.one*1e6f,high=-low;
            for (int i=0;i<seats.Length;i++)
            {
                var p=seats[i].Eye;
                spots[i]=seats[i].Map ?? (RoomId==2 ? new Vector2(p.x*145,-p.z*56) : new Vector2(p.x*172,-p.z*101));
                low=Vector2.Min(low,spots[i]);
                high=Vector2.Max(high,spots[i]);
            }
            float sx=Mathf.Min(1,(w-wide)/Mathf.Max(1,high.x-low.x)),sy=Mathf.Min(1,(h-64-tall)/Mathf.Max(1,high.y-low.y));
            for (int i=0;i<seats.Length;i++)
            {
                int index=i;
                var at=spots[i]-(low+high)/2;
                panel.Button(seats[i].Name,x+w/2f+at.x*sx-wide/2,y+64+(h-64)/2f+at.y*sy-tall/2,wide,
                    ()=>{ if (index!=SeatIndex || Giant) Move(scene,index); },i==SeatIndex,tall);
            }
        }

        void Move(int destination,int? seat=null,bool? preset=null,bool rebuild=false)
        {
            if (!moving) StartCoroutine(ChangeView(destination,seat,preset,rebuild));
        }

        IEnumerator ChangeView(int destination,int? seat,bool? preset,bool rebuild)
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
            try
            {
                curtain.enabled=true;
                yield return Fade(0,1);
                yield return null; // Building a room holds up the next frame, so show the black one first.
                if (scene!=destination || rebuild)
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
                // Stay in the menu, so the next choice is one press away.
                redraw();
                yield return null;
                yield return Fade(1,0);
            }
            finally
            {
                curtain.enabled=false;
                moving=false;
            }
        }
    }
}
