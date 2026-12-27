using System;
using System.Collections.Generic;
using UnityEngine;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    // Terrain, trees, boards and camp furniture shared by the outdoor retreats.
    internal sealed partial class Rooms
    {
        static float Ridges(float x,float z)
        {
            float sum=0,gain=.55f;
            for (int i=0;i<4;i++)
            {
                float n=1-Mathf.Abs(2*Mathf.PerlinNoise(x+31.7f*i+50,z+17.3f*i+50)-1);
                sum+=n*n*gain;
                gain*=.46f; x*=2.07f; z*=2.07f;
            }
            return sum;
        }

        // Rings of ground around the viewer, finest underfoot. Beyond the split it joins the far batch.
        void Land(Batch near,Batch far,Func<float,float,float> height,int rgb,float split,float edge,int around,int inner,int outer,
            Func<float,float,float,float> shade=null)
        {
            Color tint=Hex(rgb);
            for (int part=0;part<2;part++)
            {
                var b=part==0?near:far;
                int rings=part==0?inner:outer,start=b.At.Count;
                for (int j=0;j<=rings;j++)
                {
                    float v=j/(float)rings,r=part==0?split*Mathf.Pow(v,1.7f):split*Mathf.Pow(edge/split,v);
                    for (int i=0;i<=around;i++)
                    {
                        float a=(i%around)*2*Mathf.PI/around,x=Mathf.Sin(a)*r,z=Mathf.Cos(a)*r,e=.04f+.012f*r;
                        var n=new Vector3(height(x-e,z)-height(x+e,z),2*e,height(x,z-e)-height(x,z+e)).normalized;
                        float y=height(x,z);
                        var c=tint*(shade?.Invoke(x,z,n.y)??1);
                        c.a=1;
                        Add(b,new Vector3(x,y,z),n,c,new Vector2(x,z));
                    }
                }
                for (int j=0;j<rings;j++)
                    for (int i=0;i<around;i++)
                    {
                        int k=start+j*(around+1)+i;
                        Quad(b,k,k+1,k+around+2,k+around+1);
                    }
            }
        }

        void Fir(Batch needles,Batch snow,float x,float y,float z,float h,int green,int white=0xe4ecf6)
        {
            float seed=R()*6;
            var m=At(x,y,z,R()*360);
            Lathe(needles,0x2c211b,m,6,new Vector2[]{new(h*.022f,-.6f),new(h*.016f,h*.3f)});
            for (int k=0;k<6;k++)
            {
                float r=h*(.205f-.029f*k),low=h*(.10f+.135f*k),top=low+h*.27f,turn=seed+k;
                float Torn(float a,float _) => 1+.15f*Mathf.Sin(a*5+turn)+.09f*Mathf.Sin(a*11+turn*3);
                Lathe(needles,green,m,14,new Vector2[]{new(r*.3f,low+h*.03f),new(r,low),new(r*.55f,low+h*.1f),new(0,top)},carve:Torn);
                if (snow!=null)
                    Lathe(snow,white,m,14,new Vector2[]{new(r*.9f,low+h*.021f),new(r*.56f,low+h*.113f),new(0,top+h*.02f)},carve:Torn);
            }
        }

        // One plank, darker along both edges so a floor reads as separate boards.
        void Board(Batch b,int rgb,Vector3 from,Vector3 along,Vector3 across,Vector3 pivot,int cuts=8)
        {
            float Side(float u) => u<.34f?u*.18f:u>.66f?1-(1-u)*.18f:.06f+(u-.34f)*2.75f;
            Sheet(b,3,cuts,(u,v)=>from+along*v+across*Side(u),rgb,pivot,shade:(u,_)=>u<.1f||u>.9f?.3f:1);
        }
        void Boards(Batch b,int[] tones,Vector3 corner,Vector3 along,Vector3 across,int count,Vector3 pivot,int cuts=8)
        {
            for (int i=0;i<count;i++)
                Board(b,Shade(tones[random.Next(tones.Length)],.9f+.2f*R()),corner+across*(i/(float)count),along,across/count,pivot,cuts);
        }
        // A square timber with enough cuts to carry lamplight along its length.
        void Beam(Batch b,int rgb,Vector3 from,Vector3 to,Vector3 up,float w,float h,int cuts=8)
        {
            var path=new Vector3[cuts+1];
            for (int i=0;i<=cuts;i++) path[i]=Vector3.Lerp(from,to,i/(float)cuts);
            w/=2; h/=2;
            Moulding(b,rgb,path,up,new Vector2[]{new(-w,-h),new(w,-h),new(w,h),new(-w,h),new(-w,-h)},
                (from+to)/2-Vector3.Cross(to-from,up).normalized*50);
        }
        void Rod(Batch b,int rgb,Vector3 from,Vector3 to,float r,int sides=8) =>
            Lathe(b,rgb,Matrix4x4.TRS(from,Quaternion.FromToRotation(Vector3.up,to-from),Vector3.one),sides,
                new Vector2[]{new(0,0),new(r,0),new(r,(to-from).magnitude),new(0,(to-from).magnitude)});

        void Bulbs(Batch wire,Vector3 a,Vector3 b,float sag,int count,float size,float power,float reach)
        {
            var line=new List<Vector3>();
            for (int i=0;i<=count;i++)
            {
                float t=i/(float)count;
                var p=Vector3.Lerp(a,b,t)+Vector3.down*(sag*4*t*(1-t));
                line.Add(p);
                if (i==0 || i==count) continue;
                Put(PrimitiveType.Sphere,Paint(0xffc27a,true),p.x,p.y-size,p.z,size,size*1.25f,size);
                if (i%2==0) Shine(0xffa85a,p+Vector3.down*size*1.5f,power*2,reach);
            }
            Moulding(wire,0x0b0b0c,line,Vector3.up,new Vector2[]{new(-.005f,-.005f),new(0,.007f),new(.005f,-.005f)},
                a+Vector3.Cross(b-a,Vector3.up).normalized*50);
        }

        void Flames(Vector3 foot,float w,float h)
        {
            var embers=Own(new Material(Resources.Load<Shader>("Embers")));
            for (int i=0;i<4;i++)
            {
                var flame=Dynamic(PrimitiveType.Quad,embers);
                flame.localPosition=foot+Vector3.up*(h*.5f);
                flame.localScale=new Vector3(w*(1-i*.07f),h*(1+i*.06f),1);
                flame.localRotation=Quaternion.Euler(0,20+i*45,0);
            }
        }

        // Snow, or sparks climbing from a fire.
        void Drift(Vector3 low,Vector3 span,int count,float size,Color colour,Vector2 wind,float sway,bool spark,bool show=true)
        {
            var at=new Vector3[count*4]; var uv=new Vector2[count*4]; var tint=new Color[count*4]; var faces=new int[count*6];
            for (int i=0;i<count;i++)
            {
                var seed=new Vector3(R(),R(),R()); var c=new Color(R(),R(),0);
                for (int k=0;k<4;k++) { at[i*4+k]=seed; tint[i*4+k]=c; uv[i*4+k]=new Vector2(k==1||k==2?1:0,k>1?1:0); }
                int[] quad={0,1,2,0,2,3};
                for (int k=0;k<6;k++) faces[i*6+k]=i*4+quad[k];
            }
            // The numbers above are drawn either way, so everything placed later stays put.
            if (!show) return;
            var mesh=Own(new Mesh{indexFormat=UnityEngine.Rendering.IndexFormat.UInt32,vertices=at,uv=uv,colors=tint,triangles=faces});
            mesh.bounds=new Bounds(low+span/2,span+Vector3.one);
            var m=Own(new Material(Resources.Load<Shader>("Drift")){color=colour});
            m.SetVector("_Low",new Vector4(low.x,low.y,low.z,size));
            m.SetVector("_Span",span);
            m.SetVector("_Motion",new Vector4(wind.x,wind.y,sway,spark?1:0));
            Draw(mesh,m);
        }

        void Dome(string shader,Action<Material> set=null)
        {
            var sky=Own(new Material(Resources.Load<Shader>(shader)));
            set?.Invoke(sky);
            Put(PrimitiveType.Sphere,sky,0,0,0,300,300,300);
        }

        // Upholstered seats. The origin is on the floor below the sitter's eye.
        void Couch(Matrix4x4 m,Batch cloth,Batch legs,int rgb,float width,int cushions)
        {
            void Part(int c,float x,float y,float z,float w,float h,float d,float edge,float pitch=0) =>
                Soft(cloth,c,m*Matrix4x4.TRS(new Vector3(x,y,z),Quaternion.Euler(pitch,0,0),Vector3.one),new Vector3(w,h,d),edge,true);
            Part(Shade(rgb,.82f),0,.25f,-.02f,width,.24f,.86f,.07f);
            Part(rgb,0,.6f,-.45f,width,.68f,.2f,.09f,-10);
            float each=(width-.36f)/cushions;
            for (int i=0;i<cushions;i++)
            {
                float x=(i-(cushions-1)*.5f)*each;
                Part(rgb,x,.42f,.05f,each-.012f,.17f,.76f,.075f);
                Part(Shade(rgb,1.08f),x,.7f,-.32f,each-.02f,.46f,.17f,.08f,-15);
            }
            foreach (int s in new[]{-1,1})
            {
                Part(rgb,s*(width/2-.08f),.4f,-.02f,.18f,.4f,.88f,.08f);
                foreach (float z in new[]{-.36f,.32f})
                    Rod(legs,0x3a2618,m.MultiplyPoint3x4(new Vector3(s*(width/2-.1f),0,z)),m.MultiplyPoint3x4(new Vector3(s*(width/2-.12f),.15f,z)),.022f);
            }
        }
        void CampChair(Matrix4x4 m,Batch frame,Batch cloth,int rgb,int metal=0x4a3a2c)
        {
            Vector3 P(float x,float y,float z) => m.MultiplyPoint3x4(new Vector3(x,y,z));
            foreach (int s in new[]{-1,1})
            {
                Rod(frame,metal,P(s*.33f,0,.3f),P(s*.33f,.62f,-.26f),.016f);
                Rod(frame,metal,P(s*.33f,0,-.36f),P(s*.33f,.62f,.26f),.016f);
                Rod(frame,metal,P(s*.33f,.4f,-.3f),P(s*.33f,.98f,-.42f),.016f);
                Soft(frame,0x7a5535,m*Matrix4x4.Translate(new Vector3(s*.33f,.635f,.01f)),new Vector3(.06f,.028f,.58f),.012f,true);
            }
            Rod(frame,metal,P(-.33f,.4f,.24f),P(.33f,.4f,.24f),.014f);
            var middle=P(0,3,1);
            Sheet(cloth,8,8,(u,v)=>P((u-.5f)*.64f,.41f-.055f*Mathf.Sin(u*Mathf.PI)*Mathf.Sin(v*Mathf.PI),Mathf.Lerp(-.3f,.26f,v)),rgb,middle);
            Sheet(cloth,8,6,(u,v)=>P((u-.5f)*.66f,Mathf.Lerp(.56f,.98f,v),-.33f-.09f*v-.05f*Mathf.Sin(u*Mathf.PI)),rgb,middle);
            Sheet(cloth,8,6,(u,v)=>P((u-.5f)*.66f,Mathf.Lerp(.56f,.98f,v),-.345f-.09f*v-.05f*Mathf.Sin(u*Mathf.PI)),rgb,middle,false);
        }
        void Mug(Batch b,int rgb,Vector3 p,float size=1) =>
            Lathe(b,rgb,Matrix4x4.TRS(p,Quaternion.identity,Vector3.one*size),16,
                new Vector2[]{new(.034f,0),new(.041f,.012f),new(.041f,.094f),new(.036f,.095f),new(.034f,.07f),new(0,.069f)});
        void Stone(Batch b,int rgb,Vector3 p,float size,float flat=.68f,int level=3) =>
            Boulder(b,Shade(rgb,.75f+.5f*R()),Matrix4x4.TRS(p,Quaternion.Euler(R()*24-12,R()*360,R()*24-12),Vector3.one),
                new Vector3(size*1.1f,size*flat,size*(.74f+.3f*R())),size>.24f?level:2,random.Next());
    }
}
