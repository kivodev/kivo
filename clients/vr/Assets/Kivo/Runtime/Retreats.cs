using System.Collections.Generic;
using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        void Orbit()
        {
            Stars();
            var planet=Dynamic(PrimitiveType.Quad,Own(new Material(Resources.Load<Shader>("Giant"))));
            planet.localPosition=new Vector3(82,-15,52);
            planet.localRotation=Quaternion.LookRotation(planet.localPosition)*Quaternion.Euler(0,0,18);
            planet.localScale=Vector3.one*120;

            // Observation deck. Inlaid metal rings and radial seams give a stable horizon.
            var origin=new Vector3(0,-1.24f,0);
            Turn(Paint(0x181e2c),origin,new(4.88f,-.38f),new(4.88f,-.18f),new(4.72f,0),new(0,0));
            foreach(float r in new[]{2.92f,3.87f,4.64f})
                Turn(Paint(0x637695),origin,new(r+.035f,.004f),new(r,.004f));
            Turn(Paint(0x91ccff,true),origin,new(4.68f,.012f),new(4.65f,.012f));
            for (int i=0;i<40;i++)
            {
                float a=9*i,rad=a*Mathf.Deg2Rad;
                float x=Mathf.Sin(rad),z=Mathf.Cos(rad);
                Box(0x090d18,x*3.8f,-1.233f,z*3.8f,.014f,.008f,1.7f,yaw:a);
                if(z>.61f) continue;
                Pad(0x303b52,new Vector3(4.52f*x,-1.01f,4.52f*z),new Vector3(.71f,.45f,.31f),.08f,a);
                Put(PrimitiveType.Cube,Paint(0x9abfea,true),4.35f*x,-.99f,4.35f*z,.51f,.013f,.018f,yaw:a);
                if(i%4==0)
                {
                    Post(0x556078,x*4.58f,-.56f,z*4.58f,.09f,1.28f);
                    Strip(0xc1d9fd,x*4.58f,.086f,z*4.58f,.095f,.05f,.095f);
                }
            }
            for(int i=8;i<32;i++)
            {
                float a=9*(i+.5f);
                float x=4.56f*Mathf.Sin(a*Mathf.Deg2Rad),z=4.56f*Mathf.Cos(a*Mathf.Deg2Rad);
                Box(0x77869d,x,.064f,z,.724f,.044f,.056f,yaw:a);
                Put(PrimitiveType.Cube,Paint(0x90bef1,true),x,.09f,z,.711f,.009f,.032f,yaw:a);
            }
            foreach(var seat in Seats[3])
            {
                var p=seat.Eye;
                Pad(0x929bad,p+new Vector3(0,-.93f,0),new Vector3(1.33f,.59f,1.08f),.22f);
                Pad(0x293142,p+new Vector3(0,-.72f,0),new Vector3(1.13f,.25f,.95f),.16f);
                Pad(0x485369,p+new Vector3(0,-.29f,-.48f),new Vector3(1.33f,1.19f,.23f),.13f,0,-14);
            }
            LightAt(0x88bdff,-2,1,-1,2.55f,7);
            LightAt(0xffbf88,4,.85f,1,3.1f,8);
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
                foreach(var seat in Seats[5]) Post(0x543427,seat.Eye.x,-.97f,seat.Eye.z,.56f,2.72f,90);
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
