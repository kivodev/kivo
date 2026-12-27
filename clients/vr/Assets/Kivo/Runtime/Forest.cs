using System;
using System.Collections.Generic;
using UnityEngine;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    // Trees, logs, rock and undergrowth, shaped rather than textured.
    internal sealed partial class Rooms
    {
        readonly Dictionary<int,(Vector3[] at,int[] faces)> globes=new();

        // Leaves are single triangles seen from both sides.
        Batch Foliage(float mottle,float spill)
        {
            var b=Surface(mottle,spill);
            b.Open=true;
            b.Material.SetFloat("_Cull",0);
            return b;
        }

        static float Lumps(Vector3 p) =>
            (Mathf.PerlinNoise(p.x+41,p.y+17)+Mathf.PerlinNoise(p.y+63,p.z+29)+Mathf.PerlinNoise(p.z+11,p.x+83))/1.5f-1;

        // Moss, frost or soot settles on the faces turned toward it.
        static void Settle(Batch b,int start,int rgb,Vector3 toward,float from,float amount)
        {
            Color coat=Hex(rgb);
            for (int i=start;i<b.At.Count;i++)
            {
                float lie=Vector3.Dot(b.Normal[i],toward)+.55f*Lumps(b.At[i]*2.3f)+.25f*Lumps(b.At[i]*9);
                b.Tint[i]=Color.Lerp(b.Tint[i],coat,amount*Mathf.SmoothStep(0,1,(lie-from)/.35f));
            }
        }

        (Vector3[] at,int[] faces) Globe(int level)
        {
            if (globes.TryGetValue(level,out var known)) return known;
            float g=(1+Mathf.Sqrt(5))/2;
            var at=new List<Vector3>{new(-1,g,0),new(1,g,0),new(-1,-g,0),new(1,-g,0),new(0,-1,g),new(0,1,g),new(0,-1,-g),new(0,1,-g),new(g,0,-1),new(g,0,1),new(-g,0,-1),new(-g,0,1)};
            for (int i=0;i<at.Count;i++) at[i]=at[i].normalized;
            var faces=new List<int>{0,11,5,0,5,1,0,1,7,0,7,10,0,10,11,1,5,9,5,11,4,11,10,2,10,7,6,7,1,8,3,9,4,3,4,2,3,2,6,3,6,8,3,8,9,4,9,5,2,4,11,6,2,10,8,6,7,9,8,1};
            for (int k=0;k<level;k++)
            {
                var middle=new Dictionary<(int,int),int>();
                int Half(int a,int b)
                {
                    var key=a<b?(a,b):(b,a);
                    if (middle.TryGetValue(key,out int m)) return m;
                    at.Add((at[a]+at[b]).normalized);
                    return middle[key]=at.Count-1;
                }
                var next=new List<int>(faces.Count*4);
                for (int i=0;i<faces.Count;i+=3)
                {
                    int a=faces[i],b=faces[i+1],c=faces[i+2],d=Half(a,b),e=Half(b,c),f=Half(c,a);
                    next.AddRange(new[]{a,d,f,b,e,d,c,f,e,d,e,f});
                }
                faces=next;
            }
            return globes[level]=(at.ToArray(),faces.ToArray());
        }

        // A rock: a lumpy ball split along a few flat planes, its edges worn.
        void Boulder(Batch b,int rgb,Matrix4x4 m,Vector3 size,int level,int seed)
        {
            var dice=new System.Random(seed);
            float D() => (float)dice.NextDouble();
            var drift=new Vector3(D(),D(),D())*40;
            var cuts=new Vector4[11];
            for (int i=0;i<cuts.Length;i++)
            {
                float y=1-2*(i+D())/cuts.Length,r=Mathf.Sqrt(Mathf.Max(0,1-y*y)),a=i*2.4f+D()*1.3f;
                cuts[i]=new Vector4(r*Mathf.Cos(a),y,r*Mathf.Sin(a),.74f+.2f*D());
            }
            Vector3 Shape(Vector3 d)
            {
                var p=d*(1.02f+.2f*Lumps(d*1.3f+drift));
                foreach (var c in cuts)
                {
                    var n=new Vector3(c.x,c.y,c.z);
                    p-=n*(Mathf.Max(0,Vector3.Dot(p,n)-c.w)*.9f);
                }
                return Vector3.Scale(p*(1+.035f*Lumps(d*5+drift)+.015f*Lumps(d*13+drift)),size*.5f);
            }
            var (at,faces)=Globe(level);
            int start=b.At.Count;
            Color tint=Hex(rgb);
            float e=level>2?.05f:.12f;
            foreach (var d in at)
            {
                var u=Vector3.Cross(d,Mathf.Abs(d.y)<.9f?Vector3.up:Vector3.right).normalized; var v=Vector3.Cross(d,u);
                var n=(Vector3.Cross(Shape((d+u*e).normalized)-Shape((d-u*e).normalized),Shape((d+v*e).normalized)-Shape((d-v*e).normalized))*1e4f).normalized;
                if (Vector3.Dot(n,d)<0) n=-n;
                var c=tint*(.86f+.3f*Lumps(d*2.2f+drift)+.22f*Lumps(d*8+drift))*Mathf.Lerp(.55f,1,d.y+.9f);
                c.a=1;
                Add(b,m.MultiplyPoint3x4(Shape(d)),m.MultiplyVector(n).normalized,c,new Vector2(d.x+d.z*.7f,d.y)*size.x);
            }
            for (int i=0;i<faces.Length;i+=3) Tri(b,start+faces[i],start+faces[i+1],start+faces[i+2]);
        }

        // A sawn log: furrowed bark, stubs where limbs were, and growth rings at both ends.
        void Log(Batch bark,Batch cut,int rgb,int pale,Vector3 from,Vector3 to,float r,int around,int along,int knots=0,float bow=.04f)
        {
            float seed=R()*30,length=Vector3.Distance(from,to);
            var axis=(to-from)/length;
            var side=Vector3.Cross(axis,Mathf.Abs(axis.y)<.8f?Vector3.up:Vector3.right).normalized; var up=Vector3.Cross(side,axis);
            Vector3 Out(float a) => side*Mathf.Cos(a)+up*Mathf.Sin(a);
            Vector3 Spine(float v) => Vector3.Lerp(from,to,v)+side*(bow*length*(v*(1-v)*4-.5f)*.5f);
            float Furrow(float a,float v)
            {
                float s=v*length/r,x=Mathf.Cos(a)*4.2f+seed+s*.16f,y=Mathf.Sin(a)*4.2f+seed+s*.11f;
                float wander=Mathf.PerlinNoise(x*.5f+s*.5f,y*.5f+7);
                float plate=Mathf.Abs(Mathf.PerlinNoise(x*1.6f+wander*1.5f,y*1.6f+wander)-.5f)*2;
                float step=Mathf.Abs(Mathf.PerlinNoise(x*.8f+s*1.5f,y*.8f+20)-.5f)*2;
                return Mathf.Clamp01(Mathf.Min(plate*2.6f,.35f+step*2.6f));
            }
            float Girth(float a,float v) => r*(1.02f-.1f*v+.09f*(Mathf.PerlinNoise(Mathf.Cos(a)+seed+v*3,Mathf.Sin(a)+seed)-.5f)+.085f*(Furrow(a,v)-.7f));
            Sheet(bark,around,along,(u,v)=>{ float a=u*Mathf.PI*2; return Spine(v)+Out(a)*Girth(a,v); },rgb,(from+to)/2,false,
                shade:(u,v)=>Mathf.Lerp(.32f,1.15f,Furrow(u*Mathf.PI*2,v)));
            for (int end=0;end<2;end++)
            {
                float v0=end;
                var face=end==0?-axis:axis;
                Sheet(cut,around,14,(u,v)=>
                {
                    float a=u*Mathf.PI*2,t=Mathf.Lerp(.02f,1,v);
                    return Spine(v0)+Out(a)*(Girth(a,v0)*t)+face*(r*.03f*(1-t*t));
                },pale,Spine(v0)+face*20,shade:(u,v)=>
                {
                    float a=u*Mathf.PI*2,ring=v*(1+.07f*Mathf.Sin(a*2+seed));
                    float split=Mathf.Max(0,Mathf.Cos(a*2.5f+seed)-.965f)*14*Mathf.Clamp01(v*3);
                    return v>.93f?.22f:(.74f+.26f*Mathf.Cos(ring*42))*Mathf.Lerp(.72f,1.05f,v)*(1-Mathf.Min(.6f,split));
                });
            }
            for (int i=0;i<knots;i++)
            {
                float v=(i+.3f+.4f*R())/knots,a=R()*Mathf.PI*2,thick=r*(.13f+.12f*R());
                var root=Spine(v)+Out(a)*r*.86f; var tip=root+(Out(a)+axis*.35f)*(r*(.3f+.35f*R()));
                Lathe(bark,Shade(rgb,.7f),Matrix4x4.TRS(root,Quaternion.FromToRotation(Vector3.up,tip-root),Vector3.one),10,
                    new Vector2[]{new(thick*1.7f,0),new(thick*1.1f,thick*.7f),new(thick,(tip-root).magnitude)});
                Lathe(cut,pale,Matrix4x4.TRS(tip,Quaternion.FromToRotation(Vector3.up,tip-root),Vector3.one),10,new Vector2[]{new(thick,0),new(0,.004f)});
            }
        }

        // One limb: a drooping spine with leafy fingers to each side and hanging below.
        static void Bough(Batch b,Color deep,Color tip,Vector3 root,Vector3 dir,float length,float rise,float sag,float broad,float hang,int fingers)
        {
            var side=Vector3.Cross(Vector3.up,dir).normalized;
            Vector3 Spine(float s) => root+dir*(length*s)+Vector3.up*(length*(rise*s-sag*s*s*(1.35f-.55f*s)));
            int start=b.At.Count;
            var top=(Vector3.up*.8f+dir*.5f).normalized;
            for (int i=0;i<=fingers;i++)
            {
                float s=i/(float)fingers;
                Add(b,Spine(s),top,Color.Lerp(deep,tip,s*s*.7f),new Vector2(s*length*3,root.y*2));
            }
            for (int i=0;i<fingers;i++)
            {
                float s=(i+.5f)/fingers,w=length*broad*Mathf.Pow(1-s*.82f,.8f)*Mathf.Min(1,.45f+s*2.4f);
                // Fingers alternate in reach, so the edge never reads as a clean curve.
                w*=.82f+.36f*Mathf.Repeat(i*.618f+root.y*3.1f,1);
                var at=Spine(s);
                int near=start+Mathf.Max(0,i-1),far=start+i+1;
                for (int k=-1;k<=1;k++)
                {
                    var end=k==0?at+dir*(w*.35f)+Vector3.down*(length*hang*(1-s*.6f)):at+side*(k*w)+dir*(w*.75f)+Vector3.down*(w*.28f);
                    var normal=k==0?(dir+Vector3.up*.25f).normalized:(Vector3.up*.7f+dir*.35f+side*(k*.6f)).normalized;
                    b.Faces.Add(near); b.Faces.Add(far);
                    b.Faces.Add(Add(b,end,normal,k==0?Color.Lerp(deep,tip,.35f):tip,new Vector2(s*length*3+k,root.y*2+.6f)));
                }
            }
            int last=b.At.Count;
            Add(b,Spine(1)+dir*(length*.1f)+Vector3.down*(length*.02f),top,tip,new Vector2(length*3,root.y*2));
            Add(b,Spine(.9f)+side*(length*.05f),top,tip,default); Add(b,Spine(.9f)-side*(length*.05f),top,tip,default);
            b.Faces.Add(last); b.Faces.Add(last+1); b.Faces.Add(last+2);
        }

        // A spruce grown limb by limb around its trunk. Fewer, simpler limbs suit distance.
        void Spruce(Batch bark,Batch needles,Vector3 foot,float h,int green,int limbs,int fingers)
        {
            var dice=new System.Random((int)(R()*1e6f));
            float D() => (float)dice.NextDouble();
            float turn=R()*6.28f,bare=.05f+.05f*D(),lean=(D()-.5f)*.03f,slim=.17f+.05f*D();
            Color leaf=Hex(green);
            leaf*=.82f+.36f*D(); leaf.r*=.85f+.45f*D(); leaf.a=1;
            var m=Matrix4x4.TRS(foot,Quaternion.Euler(lean*57,turn*57,lean*40),Vector3.one);
            Lathe(bark,0x3d2e25,m,fingers>5?12:6,new Vector2[]{new(h*.026f,-.4f),new(h*.018f,h*.05f),new(h*.013f,h*.45f),new(h*.002f,h*.97f)},
                carve:(a,y)=>1+.1f*Mathf.Sin(a*5+y*2)+.06f*Mathf.Sin(a*9-y*3));
            // A dark heart stops the sky showing through the middle.
            Lathe(needles,Shade(green,.62f),m,7,new Vector2[]{new(h*slim*.08f,h*(bare+.06f)),new(h*slim*.17f,h*(bare+.14f)),new(h*.003f,h*.9f)});
            for (int i=0;i<limbs;i++)
            {
                float t=Mathf.Pow((i+D()*.8f)/limbs,.86f),y=Mathf.Lerp(bare,.985f,t),a=turn+i*2.39996f+D()*.5f;
                float length=h*(slim*Mathf.Pow(1-t,.82f)+.012f)*(.78f+.42f*D())*Mathf.Min(1,.72f+t*4);
                var dir=new Vector3(Mathf.Cos(a),0,Mathf.Sin(a));
                var root=m.MultiplyPoint3x4(new Vector3(0,h*y,0));
                float rise=Mathf.Lerp(-.08f,.75f,t*t),sag=Mathf.Lerp(.42f,.1f,t),bright=.75f+.45f*D();
                Color deep=leaf*(.5f*bright),tip=leaf*(1.3f*bright); deep.a=tip.a=1;
                Bough(needles,deep,tip,root,dir,length,rise,sag,fingers<5?.5f:.38f,Mathf.Lerp(.28f,.14f,t),fingers);
            }
        }

        // A snow-laden fir for the middle distance: tiers of ragged boughs, each under a thick pad of snow.
        void SnowFir(Batch bark,Batch needles,Batch snow,Vector3 foot,float h,int green,int tiers,int lobes)
        {
            var dice=new System.Random((int)(R()*1e6f));
            float D() => (float)dice.NextDouble();
            float slim=.19f+.05f*D(),turn=R()*6.28f;
            Lathe(bark,0x33271f,At(foot.x,foot.y,foot.z),6,new Vector2[]{new(h*.024f,-.4f),new(h*.016f,h*.3f)});
            Color leaf=Hex(green)*(.8f+.4f*D()),white=Hex(0xf6faff),blue=Hex(0xa9bfd6);
            var reach=new float[lobes*2]; var load=new float[lobes*2];
            for (int k=0;k<tiers;k++)
            {
                float t=k/(float)tiers,r=h*slim*Mathf.Pow(1-t,.8f)*(.9f+.2f*D()),drop=h*Mathf.Lerp(.115f,.075f,t),top=h*Mathf.Lerp(.2f,1,Mathf.Pow((k+1f)/tiers,.93f));
                var tilt=new Vector3(D()-.5f,0,D()-.5f)*.3f; float spin=turn+k*1.9f+D()*.5f;
                for (int i=0;i<lobes*2;i++) { reach[i]=i%2==0?.78f+.4f*D():.56f+.2f*D(); load[i]=i%2==0?.66f+.22f*D():.9f+.14f*D(); }
                // Boughs first, then the snow: fuller in the middle, with a soft lip where it ends.
                void Tier(Batch b,bool pad)
                {
                    int rows=pad && lobes>5?4:3,ring=lobes*2,start=b.At.Count;
                    for (int j=0;j<rows;j++)
                        for (int i=0;i<ring;i++)
                        {
                            float a=spin+(i+.5f*(load[i]-.8f))*Mathf.PI/lobes,span=reach[i]*(pad?load[i]:1);
                            float s=j==0?.05f:j==1?.55f*Mathf.Min(1,span+.25f):span;
                            var way=new Vector3(Mathf.Cos(a),0,Mathf.Sin(a));
                            float y=top-drop*(j==0?0:1.75f*Mathf.Pow(s,1.25f))+Vector3.Dot(tilt,way)*r*s;
                            if (pad) y+=h*(j==1?.017f:j==2?.010f:j==3?-.004f:.012f);
                            var n=(way*(j==3?1.2f:.55f)+Vector3.up*(j==3?.1f:.85f)).normalized;
                            Color c=pad?j==3?blue:Color.Lerp(white,blue,j==2?.18f:0):leaf*(j==0?.3f:j==1?.55f:i%2==0?1.25f:.7f);
                            c.a=1;
                            Add(b,foot+way*(r*s*(j==3?.97f:1))+Vector3.up*y,n,c,new Vector2(a*r,y));
                        }
                    for (int j=1;j<rows;j++)
                        for (int i=0;i<ring;i++)
                        {
                            int p=start+(j-1)*ring+i,q=start+(j-1)*ring+(i+1)%ring;
                            b.Faces.AddRange(new[]{p,q,p+ring,q,q+ring,p+ring});
                        }
                }
                Tier(needles,false); Tier(snow,true);
            }
        }

        // A clump of arching blades.
        void Tuft(Batch b,int rgb,Vector3 foot,float h,int blades)
        {
            for (int i=0;i<blades;i++)
            {
                float a=R()*6.283f,tall=h*(.55f+.55f*R()),lean=.25f+.6f*R(),w=.006f+.005f*R();
                Vector3 dir=new(Mathf.Cos(a),0,Mathf.Sin(a)),side=new(-dir.z,0,dir.x),root=foot+dir*(R()*h*.22f);
                Color tip=Hex(rgb); tip*=.7f+.6f*R(); tip.a=1; var low=tip*.35f; low.a=1;
                var n=(Vector3.up+dir*.4f).normalized;
                var bend=root+Vector3.up*(tall*.62f)+dir*(tall*lean*.35f);
                int k=Add(b,root-side*w,n,low,default); Add(b,root+side*w,n,low,default);
                Add(b,bend-side*w*.8f,n,Color.Lerp(low,tip,.6f),default); Add(b,bend+side*w*.8f,n,Color.Lerp(low,tip,.6f),default);
                Add(b,root+Vector3.up*(tall*.92f)+dir*(tall*lean),n,tip,default);
                b.Faces.AddRange(new[]{k,k+1,k+2,k+1,k+3,k+2,k+2,k+3,k+4});
            }
        }
        void Fern(Batch b,int rgb,Vector3 foot,float size)
        {
            int fronds=7+random.Next(4);
            float turn=R()*6;
            for (int i=0;i<fronds;i++)
            {
                float a=turn+i*6.283f/fronds+R()*.4f;
                Color tip=Hex(rgb); tip*=.75f+.5f*R(); tip.a=1; var deep=tip*.45f; deep.a=1;
                Bough(b,deep,tip,foot,new Vector3(Mathf.Cos(a),0,Mathf.Sin(a)),size*(.8f+.4f*R()),1.05f,.95f,.2f,0,9);
            }
        }

        // Log seats around a fire in a spruce clearing.
        void Campfire()
        {
            const float floor=-1.27f;
            var soil=Surface(.55f,1.1f); var distant=Surface(.55f,0); distant.Far=true;
            var bark=Surface(.35f,1); var cut=Surface(.18f,1.1f); var rock=Surface(.3f,1);
            var needles=Foliage(.25f,.35f); var under=Foliage(.2f,.8f);
            bool dusk=Pick("time")==1,lit=Pick("fire")==0;
            if (dusk) Vista(2);
            else
            {
                var night=Own(new Material(Resources.Load<Shader>("Dusk")));
                night.SetFloat("_Night",1);
                night.SetFloat("_Lake",0);
                Put(PrimitiveType.Sphere,night,0,0,0,250,250,250);
            }
            Stars(!dusk);

            var pit=new Vector3(0,floor,2.85f);
            float Ground(float x,float z)
            {
                float r=Mathf.Sqrt(x*x+z*z),wide=Mathf.Clamp01((Mathf.Abs(x)-4)/7)+Mathf.Clamp01((-z-4)/7);
                return floor+.05f*(Mathf.PerlinNoise(x*.8f+30,z*.8f+30)-.5f)+.018f*(Mathf.PerlinNoise(x*3.1f+9,z*3.1f+9)-.5f)
                    +Mathf.Min(1,wide)*1.1f*(Mathf.PerlinNoise(x*.16f+5,z*.16f+8)-.3f)-Mathf.Clamp01((r-45)/40)*2;
            }
            Land(soil,distant,Ground,0x6b5c45,40,110,200,84,12,(x,z,_)=>
            {
                float hearth=new Vector2(x,z-pit.z).magnitude,litter=Mathf.PerlinNoise(x*1.3f+3,z*1.3f+60);
                return Mathf.Lerp(.7f,1,litter)*Mathf.Lerp(.45f,1,(hearth-.5f)/.9f)*Mathf.Lerp(1,.6f,(Mathf.Sqrt(x*x+z*z)-6)/14);
            });

            for (int i=0;i<150;i++)
            {
                float a=R()*Mathf.PI*2,d=8.5f+R()*30,x=Mathf.Sin(a)*d,z=Mathf.Cos(a)*d;
                if (z>0 && Mathf.Abs(x)<z*.9f && d<23) continue;
                float h=z>15?4+R()*8:7+R()*11;
                x=Aside(x,z,.21f*h);
                d=Mathf.Sqrt(x*x+z*z);
                Spruce(bark,needles,new Vector3(x,Ground(x,z)-.1f,z),h,0x5a7a4c,d<17?120:d<27?76:50,d<12?12:d<17?8:d<27?4:3);
            }
            for (int i=0;i<60;i++)
            {
                float a=R()*Mathf.PI*2,d=5+R()*13,x=d*Mathf.Sin(a),z=d*Mathf.Cos(a),size=.22f+R()*(Mathf.Abs(x)>6?2.1f:.4f);
                int start=rock.At.Count;
                Boulder(rock,i%2==0?0x6e6a66:0x7d7770,Matrix4x4.TRS(new Vector3(x,Ground(x,z)+size*.12f,z),Quaternion.Euler(R()*20-10,R()*360,R()*20-10),Vector3.one),
                    new Vector3(size,size*(.6f+.2f*R()),size*(.7f+.3f*R())),size>1?3:2,random.Next());
                Settle(rock,start,0x46553a,Vector3.up,.62f,.85f);
                if (size<.5f) continue;
                for (int k=0;k<5;k++) { float b=R()*6.28f,o=size*(.48f+.2f*R()),gx=x+Mathf.Cos(b)*o,gz=z+Mathf.Sin(b)*o; Tuft(under,0x8d9658,new Vector3(gx,Ground(gx,gz)-.01f,gz),.18f+.16f*R(),11); }
            }
            for (int i=0;i<230;i++)
            {
                float a=R()*Mathf.PI*2,d=3.6f+R()*9,x=d*Mathf.Sin(a),z=d*Mathf.Cos(a);
                if (Mathf.PerlinNoise(x*.45f+70,z*.45f+12)<.44f) continue;
                Tuft(under,0x8d9658,new Vector3(x,Ground(x,z)-.01f,z),.13f+.17f*R(),13);
            }
            for (int i=0;i<44;i++)
            {
                float s=i%2==0?-1:1,z=-7+R()*17,x=s*(4.9f+R()*4+Mathf.Max(0,z)*.5f);
                Fern(under,0x6f9a52,new Vector3(x,Ground(x,z),z),.42f+.3f*R());
            }
            for (int i=0;i<36;i++)
            {
                float a=R()*6.28f,d=1.3f+R()*6,x=d*Mathf.Sin(a),z=1.5f+d*Mathf.Cos(a),b=R()*6.28f,l=.08f+.2f*R();
                Rod(bark,Shade(0x4a382a,.6f+.5f*R()),new Vector3(x,Ground(x,z)+.008f,z),new Vector3(x+Mathf.Cos(b)*l,Ground(x,z)+.012f+.02f*R(),z+Mathf.Sin(b)*l),.007f+.006f*R(),6);
            }

            // Fire ring: no two stones alike, blackened on the side that faces the flames.
            for (int i=0;i<14;i++)
            {
                float a=(i+.35f*(R()-.5f))*2*Mathf.PI/14,size=.25f+.1f*R(),ring=.64f+.05f*R();
                var way=new Vector3(Mathf.Sin(a),0,Mathf.Cos(a));
                int start=rock.At.Count;
                Boulder(rock,new[]{0x857a70,0x6f6963,0x94826f,0x7a6c64}[random.Next(4)],
                    Matrix4x4.TRS(pit+way*ring+Vector3.up*(size*.24f),Quaternion.Euler(R()*16-8,a*57.3f+R()*30-15,R()*16-8),Vector3.one),
                    new Vector3(size*1.1f,size*(.68f+.2f*R()),size*(.75f+.2f*R())),3,random.Next());
                Settle(rock,start,0x17120f,-way,.35f,.75f);
            }
            Lathe(rock,0x1a1411,At(pit.x,pit.y,pit.z),24,new Vector2[]{new(.58f,.02f),new(.3f,.05f),new(0,.06f)});
            for (int i=0;i<7;i++)
            {
                float a=i*.9f+.25f*R(),l=.42f+.1f*R();
                var way=new Vector3(Mathf.Cos(a),0,Mathf.Sin(a));
                int start=bark.At.Count;
                Log(bark,cut,0x5a3f2e,0xb08a5e,pit+way*l+Vector3.up*(.07f+.03f*R()),pit-way*.05f+Vector3.up*(.2f+.016f*i),.045f+.018f*R(),20,14,0,.02f);
                for (int k=start;k<bark.At.Count;k++) bark.Tint[k]=Color.Lerp(Hex(0x120c0a),bark.Tint[k],(new Vector2(bark.At[k].x-pit.x,bark.At[k].z-pit.z).magnitude-.16f)/.24f);
            }
            for (int i=0;i<26;i++)
            {
                float a=R()*6.28f,d=.3f*Mathf.Sqrt(R());
                var turn=new Vector3(R()*40,R()*40,R()*360);
                if (lit) Put(PrimitiveType.Sphere,Paint(i%3==0?0xff8a30:i%3==1?0xe0481a:0x8a2410,true),pit.x+Mathf.Cos(a)*d,pit.y+.07f,pit.z+Mathf.Sin(a)*d,.09f,.05f,.07f,turn.x,turn.y,turn.z);
            }
            if (lit)
            {
                Flames(pit+Vector3.up*.07f,.8f,.56f);
                Firelight(pit+Vector3.up*.8f,7.5f,20);
            }

            foreach (var seat in place.Seats) Bench(new Vector3(seat.Eye.x-1.36f,Ground(seat.Eye.x,seat.Eye.z)+.27f,seat.Eye.z),new Vector3(seat.Eye.x+1.36f,Ground(seat.Eye.x,seat.Eye.z)+.27f,seat.Eye.z),.27f);
            foreach (int s in new[]{-1,1})
            {
                var way=Quaternion.Euler(0,s*76,0)*Vector3.right*1.5f; var mid=new Vector3(s*3.46f,floor+.27f,2.45f);
                Bench(mid-way,mid+way,.28f);
            }
            if (dusk) Bake(.3f,new Vector3(.085f,.068f,.105f),new Vector3(.036f,.028f,.030f),new Vector3(.94f,.18f,.28f),new Vector3(.42f,.19f,.10f));
            else Bake(.3f,new Vector3(.055f,.070f,.115f),new Vector3(.022f,.024f,.034f),new Vector3(-.55f,.6f,-.5f),new Vector3(.15f,.19f,.27f));

            void Bench(Vector3 a,Vector3 b,float r)
            {
                int start=bark.At.Count;
                Log(bark,cut,0x7a5a43,0xc49a68,a,b,r,72,64,3);
                Settle(bark,start,0x4b5a36,new Vector3(0,.8f,.35f),.95f,.6f);
            }
        }
    }
}
