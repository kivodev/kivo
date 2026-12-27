using System;
using System.Collections.Generic;
using UnityEngine;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    // Laid stone, split firewood and the entrance wall of the A-frame.
    internal sealed partial class Rooms
    {
        static List<Vector2> Clip(List<Vector2> shape,Vector2 normal,float limit)
        {
            var kept=new List<Vector2>();
            for (int i=0;i<shape.Count;i++)
            {
                Vector2 a=shape[i],b=shape[(i+1)%shape.Count];
                float da=Vector2.Dot(a,normal)-limit,db=Vector2.Dot(b,normal)-limit;
                if (da<=0) kept.Add(a);
                if (da<0!=db<0 && Mathf.Abs(da-db)>1e-6f) kept.Add(Vector2.Lerp(a,b,da/(da-db)));
            }
            return kept;
        }

        // One laid stone, seen from local +z: eased corners, a chipped edge and an uneven face.
        void Block(Batch b,Matrix4x4 m,List<Vector2> shape,float proud,int rgb,float rough)
        {
            if (shape.Count<3) return;
            var eased=new List<Vector2>();
            for (int i=0;i<shape.Count;i++)
            {
                Vector2 p=shape[i],q=shape[(i+1)%shape.Count];
                float length=Vector2.Distance(p,q),cut=Mathf.Min(.022f,length*.3f);
                if (length<.004f) continue;
                int steps=1+(int)((length-cut*2)/.06f);
                for (int k=0;k<=steps;k++) eased.Add(Vector2.Lerp(p,q,Mathf.Lerp(cut,length-cut,k/(float)steps)/length));
            }
            if (eased.Count<3) return;
            var middle=Vector2.zero;
            foreach (var p in eased) middle+=p/eased.Count;
            var lean=new Vector2(R()-.5f,R()-.5f)*(rough*9);
            float seed=R()*50;
            float Face(Vector2 p) => proud+Vector2.Dot(p-middle,lean)+rough*Lumps(new Vector3(p.x*7+seed,p.y*7,seed))+rough*.4f*Lumps(new Vector3(p.x*19,p.y*19+seed,seed));
            Color tint=Hex(rgb);
            int start=b.At.Count,ring=eased.Count;
            for (int j=0;j<5;j++)
                for (int i=0;i<ring;i++)
                {
                    var p=eased[i];
                    var side=(eased[(i+1)%ring]-eased[(i+ring-1)%ring]).normalized; var way=new Vector2(side.y,-side.x);
                    if (Vector2.Dot(way,p-middle)<0) way=-way;
                    float chip=.010f+rough*(.5f+.5f*Mathf.Sin(i*2.3f+seed));
                    if (j==2) p-=way*chip*.5f; else if (j==3) p-=way*(chip*1.5f+.006f); else if (j==4) p=Vector2.Lerp(middle,p,.45f);
                    float z=j==0?-.03f:j==1?Face(p)*.45f:j==2?Face(p)*.86f:Face(p);
                    var n=new Vector3(-(Face(p+Vector2.right*.02f)-Face(p-Vector2.right*.02f))/.04f,-(Face(p+Vector2.up*.02f)-Face(p-Vector2.up*.02f))/.04f,1).normalized;
                    n=(n+(Vector3)way*(j<2?4:j==2?1.1f:j==3?.25f:0)).normalized;
                    var c=tint*(1+.35f*Lumps(new Vector3(p.x*5+seed,p.y*5,1))+.2f*Lumps(new Vector3(p.x*23,p.y*23+seed,2)))*(j<2?.6f:1);
                    c.a=1;
                    Add(b,m.MultiplyPoint3x4(new Vector3(p.x,p.y,z)),m.MultiplyVector(n).normalized,c,p);
                }
            int hub=Add(b,m.MultiplyPoint3x4(new Vector3(middle.x,middle.y,Face(middle))),m.MultiplyVector(Vector3.forward),tint,middle);
            for (int j=0;j<5;j++)
                for (int i=0;i<ring;i++)
                {
                    int k=start+j*ring,l=(i+1)%ring;
                    if (j<4) Quad(b,k+i,k+l,k+ring+l,k+ring+i); else Tri(b,k+i,k+l,hub);
                }
        }

        // Fieldstone fitted together like a puzzle, lying flat, with recessed mortar between.
        void Masonry(Batch b,Matrix4x4 m,Rect area,float size,int[] tones,float gap=.016f,float proud=.045f,float flat=1.7f)
        {
            var sites=new List<Vector2>();
            int rows=Mathf.Max(1,Mathf.RoundToInt(area.height*flat/size/1.05f)),across=Mathf.Max(1,Mathf.RoundToInt(area.width/size/1.1f));
            for (int j=0;j<rows;j++)
                for (int i=0;i<=across;i++)
                {
                    float x=(i+(j%2)*.5f+(across==1?0:.62f*(R()-.5f)))/across,y=(j+.5f+(rows==1?0:.55f*(R()-.5f)))/rows;
                    if (x>-.02f && x<1.02f) sites.Add(new Vector2(area.x+area.width*x,(area.y+area.height*y)*flat));
                }
            for (int i=0;i<sites.Count;i++)
            {
                float g=gap/2;
                var cell=new List<Vector2>{new(area.xMin+g,area.yMin+g),new(area.xMax-g,area.yMin+g),new(area.xMax-g,area.yMax-g),new(area.xMin+g,area.yMax-g)};
                for (int k=0;k<sites.Count && cell.Count>2;k++)
                {
                    if (k==i || (sites[k]-sites[i]).sqrMagnitude>size*size*16) continue;
                    // The dividing line, measured with stones stretched along their beds.
                    var d=sites[k]-sites[i]; var n=new Vector2(d.x,d.y*flat);
                    float limit=(sites[k].sqrMagnitude-sites[i].sqrMagnitude)/2,l=n.magnitude;
                    if (l>1e-4f) cell=Clip(cell,n/l,limit/l-g);
                }
                Block(b,m,cell,proud*(.75f+.5f*R()),Shade(tones[random.Next(tones.Length)],.85f+.3f*R()),.009f);
            }
        }

        // Firebrick in running bond.
        void Brickwork(Batch b,Matrix4x4 m,Rect area,int rgb)
        {
            const float w=.215f,h=.072f;
            for (int j=0;j*h<area.height;j++)
                for (float x=area.xMin-(j%2)*w/2;x<area.xMax;x+=w)
                {
                    float x0=Mathf.Max(area.xMin,x),x1=Mathf.Min(area.xMax,x+w-.01f),y=area.y+j*h,y1=Mathf.Min(area.yMax,y+h-.01f);
                    if (x1-x0<.02f || y1-y<.02f) continue;
                    Block(b,m,new List<Vector2>{new(x0,y),new(x1,y),new(x1,y1),new(x0,y1)},.012f,Shade(rgb,.7f+.6f*R()),.002f);
                }
        }

        // An axe-squared timber, never quite straight.
        void Hewn(Batch b,int rgb,Vector3 from,Vector3 to,Vector3 up,float w,float h,int cuts=30)
        {
            var along=(to-from).normalized; var side=Vector3.Cross(up,along).normalized;
            float seed=R()*40,length=Vector3.Distance(from,to);
            Vector3 Skin(float u,float v)
            {
                float a=u*Mathf.PI*2,c=Mathf.Cos(a),s=Mathf.Sin(a);
                float x=Mathf.Sign(c)*Mathf.Pow(Mathf.Abs(c),.28f)*w/2,y=Mathf.Sign(s)*Mathf.Pow(Mathf.Abs(s),.28f)*h/2;
                float bite=1+.10f*Lumps(new Vector3(x*9+seed,y*9,v*length*3.5f))+.045f*Lumps(new Vector3(x*20,y*20+seed,v*length*11));
                return Vector3.Lerp(from,to,v)+side*(x*bite)+up*(y*bite);
            }
            Sheet(b,40,cuts,Skin,rgb,(from+to)/2,false,shade:(u,v)=>.88f+.24f*Mathf.PerlinNoise(u*9+seed,v*length*2));
            for (int e=0;e<2;e++)
            {
                var end=e==0?from:to; var out_=e==0?-along:along;
                Sheet(b,40,5,(u,v)=>Vector3.Lerp(end,Skin(u,e),Mathf.Lerp(.03f,1,v))+out_*(.004f*(1-v)),Shade(rgb,1.25f),end+out_*20,shade:(u,v)=>.8f+.2f*Mathf.Cos(v*24));
            }
        }

        // One piece of firewood lying along z: whole, halved or quartered, bark on the round side only.
        void Billet(Batch bark,Batch cut,Vector3 p,float r,int split,float length)
        {
            float turn=R()*Mathf.PI*2,seed=R()*30,lump=.05f+.05f*R();
            int around=22;
            Color rind=Hex(Shade(0x6a4e3a,.7f+.6f*R())),wood=Hex(Shade(0xc79a66,.78f+.34f*R()));
            float Edge(float a,out bool raw)
            {
                float round=1+lump*Mathf.Sin(a*2+seed)+.04f*Mathf.Sin(a*5+seed*2),limit=round;
                for (int k=0;k<(split==0?0:split==1?1:2);k++)
                {
                    float face=k==0?0:1.75f,c=Mathf.Cos(a-face);
                    if (c>.02f) limit=Mathf.Min(limit,(split==1?.18f:.34f)*(1+.09f*Mathf.Sin(a*9+seed))/c);
                }
                raw=limit<round*.985f;
                return r*limit*(raw?1:1+.05f*Mathf.Sin(a*13+seed)*Mathf.Sin(a*7));
            }
            // Growth rings centre on the heart of the tree, which split pieces have at their edge.
            var heart=split==0?new Vector2(.1f,.06f)*r:split==1?new Vector2(.18f,0)*r:new Vector2(.34f,.40f)*r;
            Vector2 Rim(int i,out bool raw,out Vector2 n)
            {
                float a=i*Mathf.PI*2/around,r0=Edge(a,out raw),r1=Edge(a+.03f,out _),r2=Edge(a-.03f,out _);
                var t=new Vector2(Mathf.Cos(a+.03f),Mathf.Sin(a+.03f))*r1-new Vector2(Mathf.Cos(a-.03f),Mathf.Sin(a-.03f))*r2;
                n=new Vector2(t.y,-t.x).normalized;
                return new Vector2(Mathf.Cos(a),Mathf.Sin(a))*r0;
            }
            var spin=Quaternion.Euler(0,0,turn*57.3f);
            float near=p.z-length/2;
            for (int i=0;i<around;i++)
            {
                Vector2 a=Rim(i,out bool rawA,out var na),c=Rim(i+1,out bool rawC,out var nc);
                bool raw=rawA&&rawC; var b=raw?cut:bark;
                Color32 tone=raw?wood*.85f:rind; int start=b.At.Count;
                for (int e=0;e<2;e++)
                {
                    var z=new Vector3(p.x,p.y,near+e*length);
                    Add(b,z+spin*a,spin*na,tone,new Vector2(i*.02f,e*length)); Add(b,z+spin*c,spin*nc,tone,new Vector2(i*.02f+.02f,e*length));
                }
                Quad(b,start,start+1,start+3,start+2);
            }
            const int rings=7;
            int face0=cut.At.Count;
            for (int j=0;j<=rings;j++)
                for (int i=0;i<around;i++)
                {
                    var q=Rim(i,out bool raw,out _)*Mathf.Lerp(.02f,1,j/(float)rings);
                    float d=(q-heart).magnitude/r,split_=Mathf.PerlinNoise(q.x*60+seed,q.y*60);
                    var c=j==rings&&!raw?rind*.7f:wood*(.84f+.13f*Mathf.Cos(d*34)+.12f*(split_-.5f))*Mathf.Lerp(.8f,1.04f,d);
                    c.a=1;
                    Add(cut,new Vector3(p.x,p.y,near-.004f*(1-j/(float)rings))+spin*q,Vector3.back,c,q);
                }
            for (int j=0;j<rings;j++)
                for (int i=0;i<around;i++) { int k=face0+j*around,l=(i+1)%around; Quad(cut,k+i,k+l,k+around+l,k+around+i); }
        }

        // Each piece rolls to the lowest gap left by those below it, as a real stack settles.
        void Woodpile(Batch bark,Batch cut,float left,float right,float foot,float top,float z)
        {
            var laid=new List<Vector3>();
            for (int n=0;n<260;n++)
            {
                float r=.056f+.05f*R(); var best=new Vector2(0,1e9f);
                for (int k=0;k<=60;k++)
                {
                    float x=Mathf.Lerp(left+r,right-r,k/60f),y=foot+r;
                    foreach (var o in laid)
                    {
                        float reach=(r+o.z)*.97f,d=Mathf.Abs(x-o.x);
                        if (d<reach) y=Mathf.Max(y,o.y+Mathf.Sqrt(reach*reach-d*d));
                    }
                    if (y+r*.3f<best.y+r*.3f) best=new Vector2(x,y);
                }
                if (best.y+r>top) { if (n>60) break; continue; }
                laid.Add(new Vector3(best.x,best.y,r));
                float pick=R();
                int split=pick<.42f?0:pick<.72f?1:2;
                Billet(bark,cut,new Vector3(best.x,best.y,z+(R()-.5f)*.07f),split==0?r:r*(split==1?1.2f:1.32f),split,.46f+.05f*R());
            }
        }

        // The wall behind the seats: front door, coats, a window bench, books, a kitchen corner and the way up.
        void Entrance(Batch pine,Batch polished,Batch wool,Batch knit,Batch iron,Batch clay,float floor,float back,float loft)
        {
            var inside=new Vector3(0,floor+1,1);
            int[] plank={0x7b4a2e,0x6f4129,0x855234};
            const int trim=0x4d3220;
            void Frame(float x0,float x1,float y0,float y1,float w,float d,bool sill)
            {
                foreach (float x in new[]{x0-w/2,x1+w/2}) Beam(pine,trim,new Vector3(x,floor+y0,back+d/2),new Vector3(x,floor+y1,back+d/2),Vector3.forward,w,d,10);
                Beam(pine,trim,new Vector3(x0-w*1.4f,floor+y1+w/2,back+d/2+.01f),new Vector3(x1+w*1.4f,floor+y1+w/2,back+d/2+.01f),Vector3.up,d+.03f,w,10);
                if (sill) Beam(pine,trim,new Vector3(x0-w*1.4f,floor+y0-w/2,back+d/2+.03f),new Vector3(x1+w*1.4f,floor+y0-w/2,back+d/2+.03f),Vector3.up,d+.08f,w,10);
            }

            // Plank door with strap hinges and four small panes.
            float face=back+.06f;
            Boards(pine,plank,new Vector3(-.5f,floor+.02f,face),new Vector3(0,2.08f,0),new Vector3(1.0f,0,0),6,inside,12);
            Frame(-.5f,.5f,0,2.1f,.14f,.12f,false);
            foreach (float y in new[]{.32f,1.02f,1.9f}) Beam(pine,0x5d3823,new Vector3(-.47f,floor+y,face+.022f),new Vector3(.47f,floor+y,face+.022f),Vector3.up,.04f,.15f,8);
            foreach (float y in new[]{.32f,1.9f})
            {
                Slab(iron,0x17171a,-.2f,floor+y,face+.047f,.6f,.05f,.012f);
                foreach (float x in new[]{-.42f,-.2f,.04f}) Lathe(iron,0x2a2a2e,Matrix4x4.TRS(new Vector3(x,floor+y,face+.05f),Quaternion.Euler(90,0,0),Vector3.one),10,new Vector2[]{new(.014f,0),new(.010f,.010f),new(0,.013f)});
            }
            Put(PrimitiveType.Cube,Paint(0x2c3f5e,true),0,floor+1.47f,face+.012f,.46f,.5f,.02f);
            foreach (float x in new[]{-.25f,0,.25f}) Slab(pine,trim,x,floor+1.47f,face+.03f,x==0?.03f:.05f,.56f,.035f);
            foreach (float y in new[]{1.2f,1.47f,1.74f}) Slab(pine,trim,0,floor+y,face+.031f,.54f,y==1.47f?.03f:.05f,.035f);
            Slab(iron,0x17171a,.41f,floor+1.0f,face+.05f,.05f,.22f,.012f);
            Rod(iron,0x3a3a40,new Vector3(.41f,floor+1.03f,face+.05f),new Vector3(.41f,floor+1.03f,face+.11f),.011f); Rod(iron,0x3a3a40,new Vector3(.42f,floor+1.03f,face+.11f),new Vector3(.29f,floor+1.03f,face+.11f),.012f);
            Soft(wool,0x5a4a36,0,floor+.012f,back+.62f,.95f,.024f,.55f,.01f);
            Lantern(new Vector3(.86f,floor+1.86f,back+.2f),.16f,.85f,5.5f,iron);
            Beam(iron,0x17171a,new Vector3(.86f,floor+2.06f,back),new Vector3(.86f,floor+2.06f,back+.22f),Vector3.up,.025f,.025f,3);

            // Pegs, coats and boots.
            Beam(polished,0x8f6340,new Vector3(-2.35f,floor+1.72f,back+.03f),new Vector3(-.82f,floor+1.72f,back+.03f),Vector3.up,.03f,.14f,8);
            int[] cloth={0x7c2f28,0x3b4f3c,0xb98a3e};
            for (int i=0;i<5;i++)
            {
                float x=-2.2f+i*.31f,fold=R()*9;
                Rod(polished,0xa9774a,new Vector3(x,floor+1.71f,back+.04f),new Vector3(x,floor+1.74f,back+.14f),.012f);
                if (i==3) continue;
                bool scarf=i==4; float long_=scarf?.95f:.82f+.12f*R();
                Sheet(scarf?knit:wool,18,20,(u,v)=>
                {
                    float w=scarf?.075f:Mathf.Lerp(.05f,.20f,Mathf.SmoothStep(0,1,v*3.2f))+.02f*v,a=(u*2-1);
                    float bulk=(scarf?.03f:.10f)*Mathf.Sqrt(Mathf.Max(0,1-a*a))+.018f*Mathf.Sin(u*17+fold+v*2)*v;
                    return new Vector3(x+a*w,floor+1.72f-v*long_-.05f*a*a*(v<.3f?1:.2f),back+.05f+bulk+.03f*v);
                },scarf?0xc9b48c:cloth[i],new Vector3(x,floor+1.2f,3),shade:(u,v)=>.8f+.2f*Mathf.Sin(u*17+fold+v*2));
            }
            foreach (var (x,c,yaw) in new[]{(-2.12f,0x3a2a20,6f),(-1.9f,0x3a2a20,-4f),(-1.45f,0x7a5a38,9f),(-1.23f,0x7a5a38,2f)})
            {
                var m=At(x,floor,back+.24f,yaw);
                Soft(clay,c,m*Matrix4x4.Translate(new Vector3(0,.055f,.05f)),new Vector3(.10f,.10f,.28f),.045f,true);
                Lathe(clay,c,m*Matrix4x4.Translate(new Vector3(0,.07f,-.04f)),16,new Vector2[]{new(.052f,0),new(.05f,.1f),new(.062f,.25f),new(.055f,.255f),new(.048f,.2f)});
            }

            // Window onto the snow, with a bench of cushions beneath.
            Frame(1.55f,3.25f,.95f,2.15f,.12f,.14f,true);
            foreach (float x in new[]{2.117f,2.683f}) Beam(pine,trim,new Vector3(x,floor+.95f,back+.05f),new Vector3(x,floor+2.15f,back+.05f),Vector3.forward,.045f,.05f,8);
            Beam(pine,trim,new Vector3(1.55f,floor+1.55f,back+.05f),new Vector3(3.25f,floor+1.55f,back+.05f),Vector3.up,.05f,.045f,8);
            Boards(pine,plank,new Vector3(1.4f,floor,back+.6f),new Vector3(0,.42f,0),new Vector3(2.0f,0,0),10,new Vector3(2,floor+.3f,9),4);
            foreach (float x in new[]{1.4f,3.4f}) Slab(pine,0x5d3823,x,floor+.21f,back+.3f,.04f,.42f,.6f);
            Slab(polished,0x8f6340,2.4f,floor+.435f,back+.31f,2.08f,.035f,.66f);
            Soft(wool,0x55614f,2.4f,floor+.50f,back+.31f,1.98f,.11f,.58f,.045f);
            Soft(knit,0x9a3a30,1.68f,floor+.74f,back+.17f,.44f,.42f,.15f,.07f,8,-14); Soft(wool,0xd9ccb2,3.1f,floor+.74f,back+.17f,.46f,.42f,.15f,.07f,-10,-14);

            // Books beneath the slope of the roof.
            const float shelf0=3.85f,shelf1=5.05f;
            foreach (float x in new[]{shelf0,shelf1}) Slab(pine,0x6b4229,x,floor+1.0f,back+.17f,.04f,2.0f,.32f);
            Slab(pine,0x3a2418,(shelf0+shelf1)/2,floor+1.0f,back+.02f,1.2f,2.0f,.02f);
            int[] spine={0x7c2f28,0x2f4a56,0x8a6a35,0x3b4f3c,0x5b3a52,0xb9a98a,0x2a2c33};
            for (int k=0;k<6;k++)
            {
                float y=floor+.05f+k*.385f;
                Slab(pine,0x7a4d30,(shelf0+shelf1)/2,y,back+.17f,1.18f,.03f,.31f);
                if (k==5) break;
                for (float x=shelf0+.05f;x<shelf1-.1f;)
                {
                    float w=.022f+.034f*R(),h=.2f+.1f*R();
                    if (R()<.07f) { x+=.12f; continue; }
                    Slab(clay,Shade(spine[random.Next(7)],.7f+.5f*R()),x+w/2,y+.015f+h/2,back+.17f+.03f*R(),w-.002f,h,.19f,0,0,R()<.1f?7:0);
                    x+=w;
                }
            }

            // Kitchen corner: cupboards, a kettle, and mugs on an open shelf under a small lamp.
            const float k0=-5.1f,k1=-2.75f;
            for (int i=0;i<4;i++)
            {
                float x=Mathf.Lerp(k0,k1,(i+.5f)/4),w=(k1-k0)/4;
                Slab(pine,0x4c5a50,x,floor+.46f,back+.30f,w-.012f,.80f,.56f);
                Slab(pine,0x5a6a5e,x,floor+.46f,back+.59f,w-.07f,.72f,.022f);
                Lathe(iron,0x8a7a58,Matrix4x4.TRS(new Vector3(x+(i%2==0?1:-1)*(w*.32f),floor+.68f,back+.60f),Quaternion.Euler(90,0,0),Vector3.one),12,new Vector2[]{new(.008f,0),new(.016f,.018f),new(0,.026f)});
            }
            Soft(polished,0xa9774a,(k0+k1)/2,floor+.89f,back+.32f,k1-k0+.06f,.05f,.68f,.015f);
            var pot=At(-3.3f,floor+.915f,back+.3f,25);
            Lathe(iron,0x2f5560,pot,24,new Vector2[]{new(.10f,0),new(.125f,.03f),new(.12f,.1f),new(.07f,.15f),new(.05f,.158f),new(0,.165f)});
            Rod(iron,0x2f5560,pot.MultiplyPoint3x4(new Vector3(.1f,.07f,0)),pot.MultiplyPoint3x4(new Vector3(.2f,.14f,0)),.016f);
            Moulding(iron,0x17171a,Array.ConvertAll(new[]{0,1,2,3,4,5,6,7,8},i=>pot.MultiplyPoint3x4(new Vector3(-Mathf.Cos(i*Mathf.PI/8)*.095f,.12f+Mathf.Sin(i*Mathf.PI/8)*.12f,0))),pot.MultiplyVector(Vector3.forward),new Vector2[]{new(-.008f,-.008f),new(.008f,-.008f),new(.008f,.008f),new(-.008f,.008f),new(-.008f,-.008f)},pot.MultiplyPoint3x4(new Vector3(0,.1f,0)));
            Slab(polished,0x8f6340,-3.75f,floor+1.52f,back+.14f,1.5f,.035f,.26f);
            foreach (float x in new[]{-4.35f,-3.15f}) Slab(iron,0x17171a,x,floor+1.44f,back+.1f,.02f,.15f,.18f);
            int[] glaze={0xb8452f,0xe3d9c4,0x4a7f8a,0xc99a3f,0xe3d9c4};
            for (int i=0;i<5;i++) Mug(clay,glaze[i],new Vector3(-4.3f+i*.16f,floor+1.54f,back+.15f));
            for (int i=0;i<3;i++) Lathe(clay,glaze[(i+2)%5],At(-3.4f+i*.15f,floor+1.54f,back+.14f),18,new Vector2[]{new(.05f,0),new(.055f,.02f),new(.055f,.13f+.03f*i),new(.045f,.15f+.03f*i),new(.045f,.17f+.03f*i),new(0,.175f+.03f*i)});
            Lantern(new Vector3(-3.95f,floor+1.12f,back+.3f),.14f,.55f,4,iron);

            // Ship's ladder to the loft.
            const float lx=-2.05f; float up=loft-floor;
            Vector3 low=new(lx,floor,-.52f),high=new(lx,loft+.02f,-1.58f);
            var step=(high-low).normalized; var normal=Vector3.Cross(Vector3.right,step).normalized;
            foreach (int s in new[]{-1,1}) Beam(polished,0x7a4d30,low+Vector3.right*(s*.29f),high+Vector3.right*(s*.29f)+step*.75f,normal,.045f,.13f,16);
            for (int i=1;i<=9;i++) { var at=Vector3.Lerp(low,high,i/10f); Slab(polished,0xa06c44,at.x,at.y,at.z,.55f,.035f,.15f); }
        }
    }
}
