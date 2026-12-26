using System;
using System.Collections.Generic;
using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        // An "atmospheric" picture palace: a walled garden at night, with stars on the plaster sky.
        void Starlight()
        {
            const int stone=0x9c8064,gilt=0xb98a45,velvet=0x6b1a22,shell=0x4e3324,rug=0x3c1418,tile=0x7a4630;
            var plaster=Surface(.55f,.3f);
            var trim=Surface(.3f,.45f,.42f,metal:.75f,rough:2.6f);
            var cloth=Surface(.16f,3.2f,sheen:1.7f);
            var wood=Surface(.25f,.9f,.22f,rough:2.5f);
            var carpet=Surface(.25f,.7f,pattern:2);
            var stage=Surface(.12f,.4f,.55f,pattern:4,rough:1.4f);
            var night=Surface(.2f,0);
            var leaf=Surface(.6f,.35f);
            var mask=Surface(0,0);

            var sky=Own(new Material(Resources.Load<Shader>("Night")));
            sky.SetFloat("_Painted",1);
            Put(PrimitiveType.Sphere,sky,0,-4,6,150,150,150);

            Stalls(cloth,wood,carpet,velvet,shell,rug,48,32.6f,18,-9.3f,.1f,15.9f,10);
            Balcony(cloth,wood,carpet,plaster,trim,velvet,shell,rug,stone,gilt,80,7,15.9f);

            // Stage and the wall behind the picture.
            Slab(mask,0x050506,0,-.6f,22.7f,29,18.6f,.3f);
            var apron=new List<Vector3>();
            for (int i=0;i<=40;i++) { float x=(i/20f-1)*14.6f; apron.Add(new Vector3(x,-8.1f,18.6f+x*x*.006f)); }
            Sheet(stage,40,4,(u,v)=>{float x=(u*2-1)*14.6f; return new Vector3(x,-8.1f,Mathf.Lerp(18.6f+x*x*.006f,22.6f,v));},0x3a2418,new Vector3(0,100,0));
            Moulding(trim,gilt,apron,Vector3.up,new Vector2[]{new(-.1f,.0f),new(.05f,.05f),new(.12f,0),new(.1f,-.1f),new(0,-.14f)},new Vector3(0,-8,60));
            foreach (int s in new[]{-1,1})
            {
                Slab(mask,0x0b0908,s*15.1f,-2.6f,22.2f,3.4f,14,.3f);
                Slab(plaster,0x6e5844,s*14.95f,-2.6f,21.4f,.3f,14,2.4f);
            }
            Moulding(wood,0x5a3823,apron,Vector3.up,new Vector2[]{new(.02f,-.1f),new(.02f,-1.7f)},new Vector3(0,-8,60),face:Vector2.right);

            // Garden walls: an arcade below, open loggia above, tiled eaves and cypress against the sky.
            foreach (int s in new[]{-1,1})
            {
                for (int bay=0;bay<5;bay++)
                {
                    float z=-6.5f+bay*5;
                    Bay(Matrix4x4.TRS(new Vector3(16*s,0,z),Quaternion.Euler(0,-90*s,0),Vector3.one),5,bay==3);
                }
                // The last bay turns in toward the screen and carries a bell tower.
                var turn=Matrix4x4.TRS(new Vector3(15.35f*s,0,18.3f),Quaternion.Euler(0,(-90-15.8f)*s,0),Vector3.one);
                Bay(turn,4.8f,false);
                Tower(turn*Matrix4x4.Translate(new Vector3(0,5.1f,-1.35f)));
                Matrix4x4 end=Matrix4x4.TRS(new Vector3(16*s,0,-9),Quaternion.Euler(0,-90*s,0),Vector3.one);
                Column(plaster,trim,end*Matrix4x4.Translate(new Vector3(0,-9.4f,.1f)),.36f,14.1f,stone,gilt);

                for (int i=0;i<9;i++)
                {
                    float x=s*(18.6f+R()*3.2f),z=-7+i*3.1f+R()*1.4f,h=5+R()*5.4f,seed=R()*9;
                    var rings=new Vector2[19];
                    for (int j=0;j<=18;j++) { float v=j/18f; rings[j]=new(1.12f*Mathf.Pow(Mathf.Max(0,Mathf.Sin(Mathf.PI*Mathf.Pow(v*.96f+.04f,.62f))),.8f)*(1-v*.25f),v*h); }
                    Lathe(leaf,0x2c4331,At(x,3.2f,z),20,rings,carve:(a,y)=>1+.10f*Mathf.Sin(a*5+y*2.3f+seed)+.08f*Mathf.Sin(a*8-y*4.7f+seed)+.06f*Mathf.Sin(a*3+y*9));
                    Shine(0xffa65a,new Vector3(x-s*1.4f,4.6f,z+.8f),1.5f,6);
                }
            }

            void Bay(Matrix4x4 m,float w,bool box)
            {
                Archway(m,w,-9.4f,-3.1f,1.5f,-6f,.9f,plaster,stone,night,0x33282a,plaster,0xb59a78,.26f);
                Archway(m,w,-3.1f,4.1f,1.22f,.9f,1.15f,plaster,stone,night,0x222a46,trim,gilt,.2f);
                void Run(Batch b,int c,float y,params float[] q)
                {
                    var p=new Vector2[q.Length/2];
                    for (int i=0;i<p.Length;i++) p[i]=new Vector2(q[i*2],q[i*2+1]);
                    var line=new[]{m.MultiplyPoint3x4(new Vector3(-w/2,y,0)),m.MultiplyPoint3x4(new Vector3(0,y,0)),m.MultiplyPoint3x4(new Vector3(w/2,y,0))};
                    Moulding(b,c,line,Vector3.up,p,m.MultiplyPoint3x4(new Vector3(0,y,-9)));
                }
                Run(plaster,0xb0957a,-3.1f, 0,-.35f,.1f,-.3f,.12f,-.12f,.3f,.02f,.34f,.16f,.1f,.24f,0,.24f);
                Run(trim,gilt,-3.42f, .0f,-.05f,.07f,-.04f,.09f,.03f,0,.06f);
                Run(plaster,0xb0957a,4.1f, 0,-.5f,.12f,-.46f,.16f,-.2f,.42f,-.02f,.5f,.2f,.5f,.3f,0,.34f);
                Run(trim,gilt,3.72f, .1f,-.06f,.19f,-.04f,.2f,.04f,.1f,.07f);
                // Dentils under the eaves.
                for (int i=0;i<(int)(w/.42f);i++)
                    Slab(plaster,0xb0957a,m*Matrix4x4.Translate(new Vector3(-w/2+.21f+i*.42f,3.96f,.27f)),new Vector3(.18f,.2f,.24f));
                // Barrel tiles.
                Sheet(plaster,(int)(w*16),5,(u,v)=>
                {
                    float x=(u-.5f)*w,wave=Mathf.Abs(Mathf.Sin(x*Mathf.PI*2.6f));
                    return m.MultiplyPoint3x4(new Vector3(x,4.4f+v*1.0f+wave*.11f,.72f-v*2.1f));
                },tile,m.MultiplyPoint3x4(new Vector3(0,40,20)));
                foreach (float edge in new[]{-w/2})
                {
                    Column(plaster,plaster,m*Matrix4x4.Translate(new Vector3(edge,-9.4f,.1f)),.34f,6.05f,0xa88b6d,0xb59a78);
                    // Twisted barley-sugar columns on the upper storey.
                    Column(plaster,trim,m*Matrix4x4.Translate(new Vector3(edge,-2.86f,.13f)),.24f,6.5f,0xc0a07c,gilt,12,
                        (a,y)=>1+.1f*Mathf.Cos(a*3-y*5.5f),32);
                }
                foreach (int k in new[]{-1,1})
                {
                    Column(plaster,trim,m*Matrix4x4.Translate(new Vector3(k*1.36f,-2.86f,.02f)),.12f,3.76f,0xc0a07c,gilt,10);
                    Column(plaster,plaster,m*Matrix4x4.Translate(new Vector3(k*1.66f,-9.4f,.03f)),.16f,3.4f,0xb59a78,0xb59a78,10);
                }
                // A small planted balcony in each loggia, or a private box.
                float reach=box?2.25f:.62f,span=box?2.25f:1.5f,floor=box?-1.4f:-2.86f,rail=box?.4f:.72f;
                var bow=new List<Vector3>();
                for (int i=0;i<=20;i++)
                {
                    float a=i*Mathf.PI/20;
                    bow.Add(m.MultiplyPoint3x4(new Vector3(-Mathf.Cos(a)*span,floor,Mathf.Sin(a)*reach)));
                }
                var heart=m.MultiplyPoint3x4(new Vector3(0,floor,-.5f));
                if (box)
                {
                    Moulding(plaster,stone,bow,Vector3.up,new Vector2[]{new(-.1f,rail),new(-.1f,0)},heart);
                    Moulding(plaster,stone,bow,Vector3.up,new Vector2[]{new(.06f,rail-.1f),new(.1f,.2f),new(.16f,0),new(.1f,-.3f),new(-.5f,-.75f),new(-1.5f,-1.05f),new(-2.2f,-1.1f)},heart);
                    Moulding(cloth,velvet,bow,Vector3.up,new Vector2[]{new(-.14f,rail-.02f),new(-.12f,rail+.05f),new(0,rail+.08f),new(.12f,rail+.05f),new(.14f,rail-.02f)},heart);
                    Moulding(trim,gilt,bow,Vector3.up,new Vector2[]{new(.05f,rail-.06f),new(.16f,rail-.08f),new(.17f,rail-.15f),new(.07f,rail-.2f)},heart);
                    Moulding(trim,gilt,bow,Vector3.up,new Vector2[]{new(.12f,.05f),new(.22f,.03f),new(.23f,-.06f),new(.12f,-.1f)},heart);
                    Sheet(carpet,14,6,(u,v)=>{float a=u*Mathf.PI; return m.MultiplyPoint3x4(new Vector3(-Mathf.Cos(a)*span*v,floor,Mathf.Sin(a)*reach*v-.9f*(1-v)));},rug,new Vector3(0,100,0));
                    var seat=m.MultiplyPoint3x4(new Vector3(0,floor,.55f));
                    var face=Quaternion.LookRotation(new Vector3(0,floor,22)-new Vector3(seat.x,floor,seat.z));
                    foreach (int k in new[]{0,1})
                    {
                        var p=seat+face*new Vector3(k*(seat.x<0?-.85f:.85f),0,0);
                        Chair(Matrix4x4.TRS(p,face,Vector3.one),cloth,wood,velvet,shell,true,true);
                    }
                }
                else
                {
                    Moulding(plaster,0xb0957a,bow,Vector3.up,new Vector2[]{new(-.4f,.02f),new(.05f,.02f),new(.07f,-.12f),new(-.12f,-.42f),new(-.5f,-.6f)},heart);
                    Moulding(night,0x241c18,bow,Vector3.up,new Vector2[]{new(-.02f,rail),new(.02f,rail+.03f),new(.03f,rail-.03f)},heart);
                    for (int i=1;i<20;i++)
                    {
                        var p=bow[i];
                        Slab(night,0x241c18,p.x,floor+rail/2,p.z,.022f,rail,.022f);
                    }
                    // Trailing greenery.
                    for (int i=0;i<26;i++)
                    {
                        var p=Vector3.Lerp(bow[2+i*16/26],bow[3+i*16/26],R());
                        float size=.16f+R()*.2f;
                        Soft(leaf,i%3==0?0x35502f:0x28422c,p.x,floor+.12f-R()*R()*.9f,p.z,size,size*.8f,size,.07f,R()*90,R()*50);
                    }
                }
                Slab(plaster,0x8d7358,m*Matrix4x4.Translate(new Vector3(0,-2.95f,-.55f)),new Vector3(2.5f,.2f,1.3f));
                var lamp=m.MultiplyPoint3x4(new Vector3(0,1.25f,-.35f));
                Lantern(lamp,.34f,3.1f,7,night);
                Slab(night,0x241c18,lamp.x,lamp.y+.72f,lamp.z,.02f,.7f,.02f);
                Shine(0xffa04e,m.MultiplyPoint3x4(new Vector3(0,-5.2f,-.3f)),1.7f,5.5f);
                // Uplight tucked behind the cornice.
                foreach (int k in new[]{-1,1}) Shine(0xffa860,m.MultiplyPoint3x4(new Vector3(k*w/2,-2.5f,.55f)),.62f,4.5f);
            }

            void Tower(Matrix4x4 m)
            {
                for (int side=0;side<4;side++)
                {
                    var face=m*Matrix4x4.Rotate(Quaternion.Euler(0,side*90,0))*Matrix4x4.Translate(new Vector3(0,0,1.25f));
                    Archway(face,2.5f,-1,4.2f,.5f,2.2f,.35f,plaster,stone,night,0xc98a45,trim,gilt,.12f);
                    var line=new[]{face.MultiplyPoint3x4(new Vector3(-1.25f,4.2f,0)),face.MultiplyPoint3x4(new Vector3(1.25f,4.2f,0))};
                    Moulding(plaster,0xb59a78,line,Vector3.up,new Vector2[]{new(0,-.3f),new(.1f,-.25f),new(.28f,0),new(.3f,.16f),new(-.4f,.2f)},m.MultiplyPoint3x4(new Vector3(0,4.2f,0)));
                    Shine(0xffa04e,face.MultiplyPoint3x4(new Vector3(0,1.6f,-.05f)),.8f,3.4f);
                    Shine(0xffa860,face.MultiplyPoint3x4(new Vector3(0,.1f,.9f)),.7f,4.6f);
                }
                Lathe(plaster,tile,m*Matrix4x4.Translate(new Vector3(0,4.4f,0)),24,new Vector2[]{new(1.5f,0),new(1.42f,.4f),new(1.12f,.95f),new(.62f,1.4f),new(.2f,1.65f)},
                    carve:(a,y)=>1+.03f*Mathf.Cos(a*24));
                Lathe(trim,gilt,m*Matrix4x4.Translate(new Vector3(0,6,0)),12,new Vector2[]{new(.2f,0),new(.26f,.16f),new(.1f,.32f),new(.17f,.5f),new(.03f,.8f),new(0,1.3f)});
            }

            // Proscenium: a carved frame with a shallow arch, its top edge cut against the stars.
            var frameLine=Opening(12.35f,-8.1f,6.55f,1.35f,28);
            var centreOf=new Vector3(0,-2,22.2f);
            var toward=Vector3.back;
            Moulding(mask,0x070708,frameLine,toward,new Vector2[]{new(0,-.3f),new(0,.1f)},centreOf);
            Moulding(trim,gilt,frameLine,toward,new Vector2[]{new(0,.1f),new(.02f,.24f),new(.1f,.32f),new(.2f,.28f),new(.24f,.16f)},centreOf);
            Moulding(plaster,0x7d6148,frameLine,toward,new Vector2[]{new(.24f,.16f),new(.4f,.2f),new(.9f,.42f),new(1.3f,.86f),new(1.42f,1.02f)},centreOf,wash:Linear(0xffa04e,.05f),face:new Vector2(-1,1));
            Moulding(trim,gilt,frameLine,toward,new Vector2[]{new(1.42f,1.0f),new(1.46f,1.16f),new(1.58f,1.22f),new(1.7f,1.14f),new(1.74f,1f)},centreOf);
            Moulding(plaster,stone,frameLine,toward,new Vector2[]{new(1.74f,1f),new(2.05f,1.04f),new(2.1f,1.3f),new(2.4f,1.4f),new(2.55f,1.2f),new(2.55f,-.4f)},centreOf);
            // Rosettes set along the cove.
            float gap=0;
            for (int i=1;i<frameLine.Count;i++)
            {
                Vector3 a=frameLine[i-1],d=frameLine[i]-a;
                float length=d.magnitude;
                for (;gap<length;gap+=.78f)
                {
                    var p=a+d*(gap/length);
                    var side=Vector3.Cross(d.normalized,toward);
                    if (Vector3.Dot(side,p-centreOf)<0) side=-side;
                    var at=p+side*.84f+toward*.42f;
                    Lathe(trim,gilt,Matrix4x4.TRS(at,Quaternion.FromToRotation(Vector3.up,(toward-side*.55f).normalized),Vector3.one),16,
                        new Vector2[]{new(.23f,0),new(.2f,.06f),new(.1f,.05f),new(.08f,.1f),new(0,.13f)},carve:(q,y)=>1+.2f*Mathf.Cos(q*8));
                }
                gap-=length;
            }
            for (int i=-4;i<=4;i++) Shine(0xffa04e,new Vector3(i*2.9f,-7.75f,20.4f),.42f,3.6f);
            for (int s=-1;s<=1;s+=2)
                for (int i=0;i<3;i++) Shine(0xffa04e,new Vector3(s*14.1f,-6+i*4.6f,20.2f),.8f,4.6f);
            // Crest: a scallop shell between scrolls.
            Lathe(trim,gilt,Matrix4x4.TRS(new Vector3(0,9.6f,20.9f),Quaternion.Euler(-78,0,0),new Vector3(1,1,.92f)),40,
                new Vector2[]{new(1.5f,.1f),new(1.42f,.24f),new(.9f,.34f),new(.3f,.2f),new(0,.12f)},carve:(a,y)=>1+.07f*Mathf.Abs(Mathf.Sin(a*9)));
            Shine(0xffb469,new Vector3(0,8.9f,19.6f),1.1f,4.5f);

            // Moonlight pools over the stalls and the front of the balcony.
            for (int i=-1;i<=1;i++) Shine(0xffc48c,new Vector3(i*7.5f,-2.7f,2.6f),7,17);
            foreach (int s in new[]{-1,1}) Shine(0xa2b0e0,new Vector3(s*6,5,9),32,24);
            Shine(0xa2b0e0,new Vector3(0,6,-1),7,16);

            // Rear wall and the projection room.
            Sheet(plaster,24,14,(u,v)=>new Vector3((u-.5f)*32,Mathf.Lerp(-9.5f,5.4f,v),-9.6f),stone,Vector3.zero);
            for (int i=-1;i<=1;i++) Slab(night,0x5b4630,i*1.6f,3.55f,-9.52f,.62f,.42f,.12f);
            for (int s=-1;s<=1;s+=2) Lantern(new Vector3(s*6,2.6f,-9.1f),.3f,2.2f,7,night);
            Bake(.34f,new Vector3(.030f,.036f,.075f),new Vector3(.030f,.022f,.022f));
        }

        static List<Vector3> Opening(float half,float bottom,float side,float rise,int steps,float z=22.3f,float power=2)
        {
            var line=new List<Vector3>();
            for (int i=0;i<10;i++) line.Add(new Vector3(-half,Mathf.Lerp(bottom,side,i/10f),z));
            for (int i=0;i<=steps;i++)
            {
                float a=Mathf.PI*(1-i/(float)steps);
                float c=Mathf.Cos(a);
                line.Add(new Vector3(half*Mathf.Sign(c)*Mathf.Pow(Mathf.Abs(c),2/power),side+rise*Mathf.Pow(Mathf.Max(0,Mathf.Sin(a)),2/power),z));
            }
            for (int i=9;i>=0;i--) line.Add(new Vector3(half,Mathf.Lerp(bottom,side,i/10f),z));
            return line;
        }
    }
}
