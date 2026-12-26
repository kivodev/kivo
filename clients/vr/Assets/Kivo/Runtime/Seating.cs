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

            public Seat(string name,float x,float y,float z)
            {
                Name=name;
                Eye=new Vector3(x,y,z);
            }
        }

        const float RowPitch=1.62f, Rise=.49f, SeatPitch=1.05f;
        internal static readonly Seat[][] Seats =
        {
            new[] {
                new Seat("Sofa",0,0,0), new Seat("Fireside",-2.45f,0,.72f),
                new Seat("Window",2.45f,0,.72f), new Seat("Daybed",0,.24f,-2.28f)
            },
            new[] {
                new Seat("Landing",0,0,0), new Seat("Crater rim",-2.5f,.32f,-1.8f),
                new Seat("Earthrise",2.5f,.22f,-1.8f)
            },
            new[] {
                new Seat("Center",0,0,0), new Seat("Front",0,-Rise*2,RowPitch*2),
                new Seat("Upper",0,Rise*2,-RowPitch*2),
                new Seat("Left",-SeatPitch*3,0,0), new Seat("Right",SeatPitch*3,0,0)
            },
            new[] { new Seat("Bridge",0,0,0), new Seat("Port",-2,0,-1.35f), new Seat("Starboard",2,0,-1.35f) },
            new[] { new Seat("Pier",0,0,0), new Seat("Lantern",-2,0,-1.35f), new Seat("Shore",2,0,-1.35f) },
            new[] { new Seat("Log",0,0,0), new Seat("Pines",-2,0,-1.35f), new Seat("Embers",2,0,-1.35f) }
        };

        public void Sit(int index)
        {
            if (earthrise) earthrise.gameObject.SetActive(index==2);
            var eye=Seats[environment][index].Eye;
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
        bool Giant => scene==2 && giant;
        bool giant;
        int SeatIndex => Giant ? 1 : Mathf.Clamp(PlayerPrefs.GetInt("seat."+scene,0),0,Rooms.Seats[scene].Length-1);

        void ChooseSeat()
        {
            Begin(ChooseSeat);
            panel.Label("Choose a seat",48,32,1050,88,48,bold:true);
            panel.Button("Back",1160,36,230,Back);
            panel.Box(394,161,652,12,Accent);
            panel.Label("SCREEN",450,188,540,52,26,Muted,TextAnchor.MiddleCenter);
            var seats=Rooms.Seats[scene];
            for (int i=0;i<seats.Length;i++)
            {
                int index=i;
                Vector3 p=seats[i].Eye;
                var x=720+p.x*(scene==2?145:172);
                var y=scene==2 ? 493-p.z*56 : 394-p.z*101;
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
                PlayerPrefs.SetInt("scene",scene);
                room.Dispose();
                room=new Rooms(world,scene);
                LoadRoom();
            }
            if (seat.HasValue || preset.HasValue)
            {
                if (scene==2) PlayerPrefs.SetInt("theater.giant",(giant=preset??false)?1:0);
                if (seat.HasValue) PlayerPrefs.SetInt("seat."+scene,seat.Value);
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
