using System.Collections.Generic;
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

        void Pines(bool camp)
        {
            // Silhouettes are combined into one canopy mesh, with staggered, torn lower edges.
            var points=new List<Vector3>();
            var triangles=new List<int>();
            for (int i=0;i<168;i++)
            {
                float a=R()*Mathf.PI*2, d=8+R()*32;
                float x=Mathf.Sin(a)*d,z=Mathf.Cos(a)*d;
                if (camp && z>0 && Mathf.Abs(x)<z*.9f && d<23) continue;
                if (!camp && z>0) continue;
                float h=camp && z>15 ? 4+R()*8 : 6+R()*13;
                if (camp) x=Aside(x,z,.18f*h);
                Post(0x392c27,x,h*.24f-1.84f,z,h*.025f,h*.65f);
                for(int k=0;k<8;k++)
                {
                    float radius=(.16f-.015f*k)*h;
                    float y=h*(.135f+.095f*k)-1.85f;
                    int start=points.Count;
                    points.Add(new Vector3(x,y+h*(.26f-.013f*k),z));
                    for(int j=0;j<17;j++)
                    {
                        float theta=j*2*Mathf.PI/17;
                        float r=radius*(.65f+.45f*R());
                        points.Add(new Vector3(x+r*Mathf.Sin(theta),y+R()*.45f,z+r*Mathf.Cos(theta)));
                        triangles.AddRange(new[]{start,start+1+j,start+1+(j+1)%17});
                    }
                }
            }
            var mesh=Own(new Mesh {vertices=points.ToArray(),triangles=triangles.ToArray()});
            mesh.RecalculateNormals();
            Draw(mesh,Paint(camp?0x192c2c:0x213230));
        }

        void Outdoors(bool camp)
        {
            var dusk=Own(new Material(Resources.Load<Shader>("Dusk")));
            dusk.SetFloat("_Night",camp?1:0);
            dusk.SetFloat("_Lake",camp?0:1);
            Put(PrimitiveType.Sphere,dusk,0,0,0,250,250,250);
            Pines(camp);
            if (camp)
            {
                Stars();
                Box(0x22271e,0,-1.39f,0,132,.24f,132);
                for (int i=0;i<85;i++)
                {
                    float a=R()*Mathf.PI*2,d=5+R()*14;
                    float x=d*Mathf.Sin(a),z=d*Mathf.Cos(a);
                    float radius=.18f+R()*(Mathf.Abs(x)>6?1.45f:.32f);
                    Pad(i%2==0?0x423d3a:0x55504e,new Vector3(x,-1.35f,z),new Vector3(radius*2,radius*1.5f,radius*1.54f),radius*.6f,a*57,R()*30);
                }
                const float pit=2.85f;
                for(int i=0;i<15;i++)
                {
                    float a=i*2*Mathf.PI/15;
                    Pad(i%2==0?0x6c6057:0x544f49,new Vector3(.625f*Mathf.Sin(a),-1.167f,pit+.625f*Mathf.Cos(a)),
                        new Vector3(.275f,.194f+.096f*R(),.23f),.09f,a*57.3f);
                }
                var flame=Own(new Material(Resources.Load<Shader>("Embers")));
                for(int i=0;i<5;i++)
                {
                    Post(0x42271d,0,-1.146f+i*.028f,pit,.12f,.88f,85,i*53);
                    var sheet=Dynamic(PrimitiveType.Quad,flame);
                    sheet.localPosition=new Vector3(0,-.887f,pit);
                    sheet.localScale=new Vector3(.89f-i*.045f,.52f+i*.037f,1);
                    sheet.localRotation=Quaternion.Euler(0,36*i,0);
                }
                fire=LightAt(0xff8834,0,-.73f,pit,4.5f,5.8f);
                foreach(var seat in place.Seats) Post(0x543427,seat.Eye.x,-.97f,seat.Eye.z,.56f,2.72f,90);
                for(int s=-1;s<=1;s+=2) Post(0x442615,s*3.46f,-.96f,2.45f,.59f,3,90,76*s);
            }
            else
            {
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
            }
            var skyLight=LightAt(0xb4c8fa,0,0,0,camp?.15f:.59f,80);
            skyLight.type=LightType.Directional;
            skyLight.transform.localRotation=Quaternion.Euler(15,142,0);
        }
    }
}
