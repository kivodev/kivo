using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        // Moves a tree outward until its boughs clear the largest picture from every seat.
        float Aside(float x,float z,float reach)
        {
            if (z-reach>distance+.2f) return x;
            float edge=place.Width*place.LargestScale/2+.1f,clear=0;
            foreach (var seat in place.Seats)
            {
                float along=Mathf.Clamp01((Mathf.Min(z+reach,distance)-seat.Eye.z)/(distance-seat.Eye.z));
                clear=Mathf.Max(clear,Mathf.Lerp(Mathf.Abs(seat.Eye.x),edge,along));
            }
            return z+reach<0 ? x : Mathf.Sign(x)*Mathf.Max(Mathf.Abs(x),clear+reach+.3f);
        }

        void Lakeside()
        {
            bool night=Pick("time")==1;
            if (night) Vista(1);
            else
            {
                var dusk=Own(new Material(Resources.Load<Shader>("Dusk")));
                dusk.SetFloat("_Night",0);
                dusk.SetFloat("_Lake",1);
                Put(PrimitiveType.Sphere,dusk,0,0,0,250,250,250);
            }
            var bark=Surface(.35f,0); var needles=Foliage(.25f,0);
            bark.Far=needles.Far=true;
            for (int i=0;i<84;i++)
            {
                float a=Mathf.PI*(.5f+R()),d=8+R()*32;
                Spruce(bark,needles,new Vector3(Mathf.Sin(a)*d,-1.6f,Mathf.Cos(a)*d),7+R()*12,0x5a7560,d<17?120:d<27?76:50,d<12?12:d<17?8:d<27?4:3);
            }
            if (night) Bake(.5f,new Vector3(.026f,.034f,.052f),new Vector3(.010f,.012f,.018f));
            else Bake(.5f,new Vector3(.11f,.125f,.19f),new Vector3(.05f,.045f,.06f),new Vector3(-.3f,.35f,1),new Vector3(.20f,.13f,.12f));
            Box(0x222b2e,0,-1.65f,-29,98,.42f,54);
            for(int i=-13;i<=13;i++)
                Box(i%3==0?0x704936:0x895a40,i*.314f,-1.289f,-.35f,.305f,.16f,7.8f,true);
            for(int s=-1;s<=1;s+=2)
            {
                for(int i=0;i<4;i++)
                {
                    float z=3.17f-i*2.32f,x=s*3.94f;
                    Post(0x67412d,x,-1.34f,z,.26f,2.15f);
                    Post(Iron,x,-.24f,z,.285f,.09f);
                    Post(0xffca78,x,-.045f,z,.184f,.34f);
                    Put(PrimitiveType.Cylinder,Paint(0xffc272,true),x,-.045f,z,.19f,.28f,.19f);
                    Post(Iron,x,.141f,z,.259f,.09f);
                    if(i==0) LightAt(Amber,x,-.07f,z,2.1f,4.6f);
                }
                Box(Walnut,s*3.94f,-.583f,-.34f,.119f,.11f,7.15f,true);
                Sofa(2*s,-1.35f,0,-s*16,1);
            }
            Sofa(0,0,0,0,2);
            var skyLight=LightAt(0xb4c8fa,0,0,0,night?.22f:.59f,80);
            skyLight.type=LightType.Directional;
            skyLight.transform.localRotation=Quaternion.Euler(15,142,0);
        }
    }
}
