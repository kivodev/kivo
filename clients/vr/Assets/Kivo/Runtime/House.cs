using System;
using System.Collections.Generic;
using UnityEngine;

namespace Kivo.VR
{
    // Joinery shared by the two picture palaces: curved rows, balcony, arcades.
    internal sealed partial class Rooms
    {
        const int Lamplight=0xffb469;

        // Rows are arcs around a point far beyond the screen, so every seat turns toward it.
        static Vector3 Arc(float centre,float r,float a,float y) => new(r*Mathf.Sin(a),y,centre-r*Mathf.Cos(a));

        void Chair(Matrix4x4 m,Batch cloth,Batch body,int velvet,int shell,bool near,bool open)
        {
            Matrix4x4 Set(float x,float y,float z,float pitch) => m*Matrix4x4.TRS(new Vector3(x,y,z),Quaternion.Euler(pitch,0,0),Vector3.one);
            if (near) Soft(body,shell,Set(0,.72f,-.3f,-11),new Vector3(.57f,.86f,.07f),.03f,true,.45f);
            else Slab(body,shell,Set(0,.71f,-.3f,-11),new Vector3(.55f,.82f,.06f),.45f);
            Soft(cloth,velvet,Set(0,.8f,-.235f,-11),new Vector3(.5f,.68f,.12f),.055f,near,.6f);
            if (open) Soft(cloth,velvet,Set(0,.44f,.03f,-3),new Vector3(.5f,.15f,.5f),.06f,near,.6f);
            else Soft(cloth,velvet,Set(0,.6f,-.07f,-74),new Vector3(.5f,.13f,.44f),.055f,near,.7f);
            Slab(body,shell,Set(.305f,.33f,-.05f,0),new Vector3(.05f,.62f,.44f),.3f);
            if (near) Soft(body,shell,Set(.305f,.66f,-.01f,0),new Vector3(.085f,.05f,.47f),.024f,true);
            else Slab(body,shell,Set(.305f,.66f,-.01f,0),new Vector3(.08f,.045f,.46f));
        }

        // One curved row, broken by aisles. Aisle ends get a small lamp by the carpet.
        void Row(Batch cloth,Batch body,int velvet,int shell,float centre,float r,float y,float halfWidth,float[] aisles,
            float gap,bool open)
        {
            const float pitch=.62f;
            int count=(int)(Mathf.Asin(Mathf.Min(.98f,halfWidth/r))*r/pitch);
            for (int i=-count;i<=count;i++)
            {
                float a=i*pitch/r;
                bool walk=false;
                foreach (float x in aisles) walk|=Mathf.Abs(a*r-x)<gap;
                if (walk) continue;
                var p=Arc(centre,r,a,y);
                // Tiny differences in how the seats rest keep the rows from looking stamped out.
                float settle=(R()-.5f)*1.6f;
                // Full detail only within reach of somewhere the viewer can sit.
                bool close=false;
                foreach (var seat in place.Seats) close|=(p+Vector3.up*1.2f-seat.Eye).sqrMagnitude<7;
                int tone=Shade(velvet,.94f+.12f*R());
                Chair(Matrix4x4.TRS(p,Quaternion.Euler(0,-a*Mathf.Rad2Deg+settle,0),Vector3.one),cloth,body,tone,shell,close,open&&close);
            }
            foreach (float x in aisles)
                foreach (int s in new[]{-1,1})
                {
                    var p=Arc(centre,r,(x+s*(gap-.12f))/r,y+.16f);
                    Put(PrimitiveType.Cube,Paint(Lamplight,true),p.x,p.y,p.z,.02f,.05f,.09f);
                    Shine(Lamplight,p-new Vector3(s*.06f,0,0),.055f,1.5f);
                }
        }

        static int Shade(int rgb,float f)
        {
            int C(int shift) => Mathf.Clamp((int)(((rgb>>shift)&255)*f),0,255)<<shift;
            return C(16)|C(8)|C(0);
        }

        void Stalls(Batch cloth,Batch body,Batch carpet,int velvet,int shell,int floor,float centre,float first,int rows,float y0,float slope,float halfWidth,int crossing=-1)
        {
            // A cross aisle takes the place of two rows, starting at the given one.
            float last=first+rows;
            Sheet(carpet,30,(int)last-(int)first+6,(u,v)=>
            {
                float r=Mathf.Lerp(first-7,last+3,v),a=Mathf.Asin(Mathf.Min(.99f,halfWidth/r))*(u*2-1);
                return Arc(centre,r,a,y0+Mathf.Max(0,r-first)*slope);
            },floor,new Vector3(0,100,0));
            for (int j=0;j<rows;j++)
                if (j<crossing || j>crossing+1 || crossing<0) Row(cloth,body,velvet,shell,centre,first+j,y0+j*slope,halfWidth-.6f,new[]{-6.2f,6.2f},.78f,false);
        }

        void Balcony(Batch cloth,Batch body,Batch carpet,Batch plaster,Batch trim,int velvet,int shell,int floor,int stone,int gilt,
            float centre,int rows,float halfWidth)
        {
            const float pitch=1.06f,rise=.43f;
            float A(float r) => Mathf.Asin(halfWidth/r);
            for (int j=0;j<rows;j++)
            {
                float r=centre+j*pitch,y=-1.2f+j*rise;
                float near=r-(j==0?.92f:.52f),far=r+pitch-.52f;
                Sheet(carpet,36,2,(u,v)=>{float q=Mathf.Lerp(near,far,v); return Arc(centre,q,A(q)*(u*2-1),y);},floor,new Vector3(0,100,0));
                if (j>0) Sheet(carpet,36,1,(u,v)=>Arc(centre,near,A(near)*(u*2-1),y-rise*(1-v)),floor,new Vector3(0,y,60));
                Row(cloth,body,velvet,shell,centre,r,y,halfWidth-.5f,new[]{-5.6f,5.6f},.72f,true);
            }
            // The front: a low padded rail over a bowed, banded face.
            float lip=centre-.98f;
            var line=new List<Vector3>();
            for (int i=0;i<=60;i++) line.Add(Arc(centre,lip,A(lip)*(i/30f-1),0));
            var behind=new Vector3(0,0,-80);
            Vector2[] Lift(float y,params float[] q)
            {
                var p=new Vector2[q.Length/2];
                for (int i=0;i<p.Length;i++) p[i]=new Vector2(q[i*2],y+q[i*2+1]);
                return p;
            }
            Moulding(plaster,stone,line,Vector3.up,Lift(-1.2f,-.12f,.22f,-.12f,-.05f),behind);
            Moulding(cloth,velvet,line,Vector3.up,Lift(-.96f,-.16f,-.03f,-.15f,.035f,-.09f,.075f,.02f,.085f,.13f,.075f,.19f,.03f,.19f,-.03f),behind);
            Moulding(trim,gilt,line,Vector3.up,Lift(-1.07f,.02f,.08f,.17f,.07f,.21f,.02f,.17f,-.03f,.12f,-.05f),behind);
            Moulding(plaster,stone,line,Vector3.up,Lift(-1.2f,.12f,.09f,.2f,.02f,.32f,-.15f,.36f,-.4f,.3f,-.66f,.16f,-.86f,.0f,-.98f),behind);
            Moulding(trim,gilt,line,Vector3.up,Lift(-2.12f,.1f,.06f,.22f,.05f,.24f,-.02f,.14f,-.08f,0,-.08f),behind);
            Sheet(plaster,30,8,(u,v)=>{float q=Mathf.Lerp(lip,centre+rows*pitch+3,v); return Arc(centre,q,A(q)*(u*2-1),-2.2f);},Shade(stone,.7f),new Vector3(0,-100,0));
            for (int i=-2;i<=2;i++) Shine(Lamplight,Arc(centre,centre+2.4f,i*5.4f/centre,-2.7f),.5f,6);
        }

        // Wall panel with an arched recess. Local axes: x along the wall, y up, z into the room.
        void Archway(Matrix4x4 m,float width,float bottom,float top,float half,float spring,float depth,
            Batch wall,int stone,Batch back,int dark,Batch trim,int gilt,float band=.16f)
        {
            var inner=new List<Vector2>(); var outer=new List<Vector2>();
            const int jamb=6;
            for (int i=0;i<jamb;i++)
            {
                float y=Mathf.Lerp(bottom,spring,i/(float)jamb);
                inner.Add(new(-half,y)); outer.Add(new(-width/2,y));
            }
            var angles=new List<float>();
            for (int i=0;i<=16;i++) angles.Add(180-i*11.25f);
            float corner=Mathf.Atan2(top-spring,width/2)*Mathf.Rad2Deg;
            angles.Add(corner); angles.Add(180-corner);
            angles.Sort((a,b)=>b.CompareTo(a));
            foreach (float angle in angles)
            {
                float c=Mathf.Cos(angle*Mathf.Deg2Rad),s=Mathf.Sin(angle*Mathf.Deg2Rad);
                float t=Mathf.Min(width/2/Mathf.Max(1e-4f,Mathf.Abs(c)),(top-spring)/Mathf.Max(1e-4f,s));
                inner.Add(new(half*c,spring+half*s)); outer.Add(new(t*c,spring+t*s));
            }
            for (int i=jamb-1;i>=0;i--)
            {
                float y=Mathf.Lerp(bottom,spring,i/(float)jamb);
                inner.Add(new(half,y)); outer.Add(new(width/2,y));
            }
            int n=inner.Count-1;
            Vector2 On(List<Vector2> line,float u)
            {
                float f=u*n; int i=Mathf.Min(n-1,(int)f);
                return Vector2.LerpUnclamped(line[i],line[i+1],f-i);
            }
            Vector3 room=m.MultiplyPoint3x4(new Vector3(0,(top+bottom)/2,30));
            var normal=m.MultiplyVector(Vector3.forward);
            int start=wall.At.Count;
            for (int j=0;j<=3;j++)
                for (int i=0;i<=n;i++)
                {
                    var p=Vector2.Lerp(inner[i],outer[i],j/3f);
                    Add(wall,m.MultiplyPoint3x4(p),normal,Panel.Hex(stone),p);
                }
            for (int j=0;j<3;j++)
                for (int i=0;i<n;i++) { int k=start+j*(n+1)+i; Quad(wall,k,k+1,k+n+2,k+n+1); }
            Sheet(wall,n,3,(u,v)=>{var p=On(inner,u); return m.MultiplyPoint3x4(new Vector3(p.x,p.y,-depth*v));},Shade(stone,.86f),
                m.MultiplyPoint3x4(new Vector3(0,(spring+bottom)/2,-depth/2)));
            Sheet(back,6,10,(u,v)=>m.MultiplyPoint3x4(new Vector3((u-.5f)*2*half,Mathf.Lerp(bottom,spring+half,v),-depth)),dark,room);
            var path=new List<Vector3>();
            foreach (var p in inner) path.Add(m.MultiplyPoint3x4(p));
            Moulding(trim,gilt,path,normal,new Vector2[]{new(0,-.02f),new(0,.07f),new(band*.3f,.1f),new(band*.55f,.05f),new(band*.8f,.12f),new(band,.1f),new(band,-.02f)},
                m.MultiplyPoint3x4(new Vector3(0,(spring+bottom)/2,0)));
        }

        // Classical column with a swelling base and a leafy bell capital.
        void Column(Batch shaft,Batch trim,Matrix4x4 m,float r,float height,int stone,int gilt,int sides=18,Func<float,float,float> carve=null,int cuts=1)
        {
            Lathe(trim,gilt,m,sides,new Vector2[]{new(r*1.5f,0),new(r*1.5f,r*.35f),new(r*1.32f,r*.45f),new(r*1.36f,r*.7f),new(r*1.1f,r*.9f)});
            var rings=new Vector2[cuts+1];
            for (int i=0;i<=cuts;i++) rings[i]=new(r*Mathf.Lerp(1,.87f,i/(float)cuts),Mathf.Lerp(r*.9f,height-r*2.1f,i/(float)cuts));
            Lathe(shaft,stone,m,sides*(carve==null?1:2),rings,carve:carve);
            Lathe(trim,gilt,m,sides,new Vector2[]{new(r*.98f,height-r*2.15f),new(r*1.04f,height-r*2),new(r*.9f,height-r*1.9f),new(r*.98f,height-r*1.2f),
                new(r*1.45f,height-r*.5f),new(r*1.5f,height-r*.35f)},carve:(a,y)=>1+.07f*Mathf.Cos(a*8)*Mathf.Clamp01((y-height+r*1.9f)/r));
            Slab(trim,gilt,m*Matrix4x4.Translate(new Vector3(0,height-r*.17f,0)),new Vector3(r*3,r*.36f,r*3));
        }

        void Lantern(Vector3 p,float size,float power,float reach,Batch iron)
        {
            Put(PrimitiveType.Cylinder,Paint(0xffb25e,true),p.x,p.y,p.z,.62f*size,1.05f*size,.62f*size);
            Lathe(iron,0x2a211a,At(p.x,p.y,p.z),6,new Vector2[]{new(0,size*1.25f),new(size*.18f,size*.95f),new(size*.5f,size*.6f),new(size*.46f,size*.52f)});
            Lathe(iron,0x2a211a,At(p.x,p.y,p.z),6,new Vector2[]{new(size*.46f,-size*.52f),new(size*.44f,-size*.64f),new(size*.1f,-size*.85f),new(0,-size*.98f)});
            for (int i=0;i<6;i++)
            {
                float a=i*Mathf.PI/3;
                Slab(iron,0x2a211a,p.x+Mathf.Cos(a)*size*.4f,p.y,p.z+Mathf.Sin(a)*size*.4f,size*.07f,size*1.1f,size*.07f);
            }
            Shine(0xffa04e,p,power,reach);
        }
    }
}
