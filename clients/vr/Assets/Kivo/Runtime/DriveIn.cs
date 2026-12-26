using System.Collections.Generic;
using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        // Summer night, parked backwards on the top terrace with blankets in the truck bed.
        void DriveIn()
        {
            var gravel=Surface(.7f,1.8f,pattern:3);
            var grass=Surface(.8f,.8f);
            var paint=Surface(.06f,1.9f,.7f,rough:1.2f);
            var glass=Surface(0,.2f,.8f,rough:.8f);
            var chrome=Surface(.05f,.6f,.75f,metal:.9f,rough:1.6f);
            var rubber=Surface(.2f,.6f);
            var wood=Surface(.3f,.9f,.06f,pattern:4,rough:3);
            var wool=Surface(.12f,1.4f,sheen:.6f,pattern:5);
            var cotton=Surface(.12f,1.4f,sheen:.7f);
            var corn=Surface(.1f,1.6f);
            corn.Open=true;
            var board=Surface(.25f,.12f);
            var bark=Surface(.4f,.5f);

            var sky=Own(new Material(Resources.Load<Shader>("Night")));
            Put(PrimitiveType.Sphere,sky,0,0,0,300,300,300);

            // Terraces: each row of cars noses up on a low berm.
            float Ground(float x,float z)
            {
                float fall=-1.72f-.13f*Mathf.Clamp(z-2,0,27);
                float berm=.16f*Mathf.Sin((z-1.4f)*Mathf.PI*2/7.2f)*Mathf.Clamp01((34-Mathf.Abs(x))/8)*Mathf.Clamp01((29-z)/5)*Mathf.Clamp01((z-3)/3);
                return fall+berm+.05f*Mathf.Sin(x*.31f+z*.17f)*Mathf.Clamp01((new Vector2(x,z).magnitude-4)/6);
            }
            Sheet(gravel,90,90,(u,v)=>{float x=Mathf.Pow(Mathf.Abs(u*2-1),1.35f)*Mathf.Sign(u-.5f)*46,z=Mathf.Lerp(-20,40,v); return new Vector3(x,Ground(x,z),z);},0x4b443d,new Vector3(0,400,0));
            Sheet(grass,40,40,(u,v)=>{float x=(u-.5f)*280,z=(v-.5f)*280; float d=Mathf.Clamp01((new Vector2(x,z-8).magnitude-34)/30); return new Vector3(x,-6.4f+d*(2.4f+1.8f*Mathf.Sin(x*.04f+1)*Mathf.Cos(z*.05f)),z);},0x1c2419,new Vector3(0,400,0));

            ScreenTower();
            Truck();

            // Neighbours, all facing the picture. The middle bays stay low enough to see over.
            int[] colours={0x3f8a8c,0xa33a30,0xd9c9a4,0x27364f,0x7ea07a,0xc87f3a,0x55575e,0x8a2f45,0x9fb6c4};
            int pick=0;
            for (int row=0;row<3;row++)
                for (int i=-5;i<=5;i++)
                {
                    float x=(i+(row%2==0?.5f:0))*4.1f,z=8.4f+row*7.2f;
                    if (R()<.16f && Mathf.Abs(i)>1) { pick++; continue; }
                    x+=(R()-.5f)*.5f; z+=(R()-.5f)*.5f;
                    Car(Matrix4x4.TRS(new Vector3(x,Ground(x,z),z),Quaternion.Euler(-1.5f,-x*.55f+(R()-.5f)*3,0),Vector3.one),colours[pick++%colours.Length],(i*7+row*3+77)%4);
                    if (i%2==0) Speaker(x+2.05f,z+.7f);
                }
            for (int s=-1;s<=1;s+=2)
                for (int i=0;i<2;i++)
                {
                    float x=s*(4.3f+i*4.2f),z=.3f;
                    Car(Matrix4x4.TRS(new Vector3(x,Ground(x,z),z),Quaternion.Euler(0,-x*.4f,0),Vector3.one),colours[(i+s+4)%colours.Length],i+(s<0?0:2));
                }
            Speaker(-2.2f,1.9f); Speaker(2.2f,1.9f);
            SnackBar();
            LawnChair(3.05f,3.9f,-6); LawnChair(3.95f,4.05f,-11);

            // A festoon of bulbs loops around the lot.
            Vector3 Pole(int i) { float a=(-155+i*31)*Mathf.Deg2Rad; float r=i==0||i==10?26:29; var p=new Vector3(Mathf.Sin(a)*r,0,4+Mathf.Cos(a)*r*.62f); p.y=Ground(p.x,p.z)+5.2f; return p; }
            for (int i=0;i<=10;i++)
            {
                if (i>=4 && i<=6) continue;
                var p=Pole(i);
                Lathe(bark,0x4a3a2d,At(p.x,p.y-5.4f,p.z),8,new Vector2[]{new(.12f,0),new(.09f,5.6f),new(0,5.62f)});
                if (i==3 || i==10) continue;
                var q=Pole(i+1);
                Festoon(p,q,1.1f,15,.062f,.13f);
            }

            // Dark pines close the view behind the fence.
            for (int i=0;i<120;i++)
            {
                float a=R()*Mathf.PI*2,r=39+R()*26;
                float x=Mathf.Sin(a)*r,z=6+Mathf.Cos(a)*r;
                if (z>26 && Mathf.Abs(x)<25) { z+=16; }
                float h=8+R()*9,seed=R()*8;
                Lathe(grass,0x131c17,At(x,-6,z),9,new Vector2[]{new(.5f,0),new(h*.2f,h*.14f),new(h*.1f,h*.36f),new(h*.155f,h*.38f),new(h*.07f,h*.6f),new(h*.105f,h*.62f),new(h*.03f,h*.84f),new(h*.05f,h*.85f),new(0,h)},
                    carve:(q,y)=>1+.22f*Mathf.Sin(q*4+seed+y));
            }
            for (int i=-22;i<=22;i++)
            {
                float a=i*7.2f*Mathf.Deg2Rad;
                if (Mathf.Abs(i)<4) continue;
                float x=Mathf.Sin(a)*36,z=5+Mathf.Cos(a)*27;
                Slab(wood,0x3a3029,x,Ground(x,z)+.9f,z,4.7f,1.8f,.06f,a*Mathf.Rad2Deg);
            }
            Bake(.42f,new Vector3(.034f,.042f,.068f),new Vector3(.008f,.008f,.010f));

            void Festoon(Vector3 a,Vector3 b,float sag,int bulbs,float size,float power)
            {
                var line=new List<Vector3>();
                for (int i=0;i<=bulbs;i++)
                {
                    float t=i/(float)bulbs;
                    var p=Vector3.Lerp(a,b,t)+Vector3.down*(sag*4*t*(1-t));
                    line.Add(p);
                    if (i==0 || i==bulbs) continue;
                    Put(PrimitiveType.Sphere,Paint(0xffbd6e,true),p.x,p.y-size,p.z,size,size*1.25f,size);
                    if (i%2==0) Shine(0xffa652,p+Vector3.down*size,power*2,Mathf.Clamp(Mathf.Sqrt(power)*18,2,8));
                }
                Moulding(rubber,0x0b0b0c,line,Vector3.up,new Vector2[]{new(-.006f,-.006f),new(0,.008f),new(.006f,-.006f)},a+Vector3.Cross(b-a,Vector3.up).normalized*50);
            }

            void Speaker(float x,float z)
            {
                float y=Ground(x,z);
                Lathe(chrome,0x8a8f94,At(x,y,z),8,new Vector2[]{new(.035f,0),new(.03f,1.12f),new(0,1.13f)});
                foreach (int s in new[]{-1,1})
                {
                    Soft(chrome,0xaab0b2,x+s*.13f,y+1.02f,z-.02f,.17f,.22f,.11f,.03f);
                    for (int i=0;i<4;i++) Slab(rubber,0x141416,x+s*.13f,y+.96f+i*.04f,z-.078f,.11f,.014f,.006f);
                }
                Put(PrimitiveType.Sphere,Paint(0xff5a3c,true),x,y+1.17f,z,.05f,.05f,.05f);
                Shine(0xff5a3c,new Vector3(x,y+1.22f,z),.02f,1.2f);
            }

            // Aluminium frame with woven webbing.
            void LawnChair(float x,float z,float yaw)
            {
                var m=At(x,Ground(x,z),z,yaw);
                void Bar(float ax,float ay,float az,float bx,float by,float bz)
                {
                    Vector3 a=new(ax,ay,az),b=new(bx,by,bz);
                    Lathe(chrome,0xb4b8bc,m*Matrix4x4.TRS(a,Quaternion.FromToRotation(Vector3.up,b-a),Vector3.one),8,new Vector2[]{new(.013f,0),new(.013f,(b-a).magnitude)});
                }
                foreach (float s in new[]{-.29f,.29f})
                {
                    Bar(s,0,.3f,s,.62f,-.22f); Bar(s,0,-.32f,s,.62f,.24f); Bar(s,.38f,.27f,s,.38f,-.2f); Bar(s,.38f,-.2f,s,1.0f,-.42f);
                    Slab(wood,0x8a6a48,m*Matrix4x4.Translate(new Vector3(s,.635f,.02f)),new Vector3(.055f,.025f,.5f));
                }
                Bar(-.29f,.38f,.27f,.29f,.38f,.27f); Bar(-.29f,1,-.42f,.29f,1,-.42f);
                for (int i=0;i<5;i++)
                {
                    int c=i%2==0?0x4f9a8c:0xe6dfc8;
                    float o=(i-2)*.105f;
                    Slab(cotton,c,m*Matrix4x4.Translate(new Vector3(o,.375f,.035f)),new Vector3(.085f,.008f,.48f));
                    Slab(cotton,c,m*Matrix4x4.TRS(new Vector3(o,.69f,-.31f),Quaternion.Euler(-19.5f,0,0),Vector3.one),new Vector3(.085f,.65f,.008f));
                    Slab(cotton,c,m*Matrix4x4.Translate(new Vector3(0,.385f,.035f+o*.95f)),new Vector3(.56f,.008f,.075f));
                    Slab(cotton,c,m*Matrix4x4.TRS(new Vector3(0,.69f+o*1.2f,-.31f-o*.43f),Quaternion.Euler(-19.5f,0,0),Vector3.one),new Vector3(.56f,.085f,.01f));
                }
            }

            void ScreenTower()
            {
                const float z=30.6f;
                Slab(board,0x8c8b88,0,6.7f,z,39.5f,23,.35f);
                Slab(rubber,0x0c0c0e,0,6.7f,z-.12f,31.2f,18.2f,.2f);
                foreach (int s in new[]{-1,1})
                {
                    Slab(board,0x6a3d33,s*19.95f,6.7f,z-.1f,.5f,23.6f,.7f);
                    for (int i=0;i<6;i++) Slab(bark,0x2c2a2a,s*(4+i*3),-5,z+1.6f,.35f,12,.35f,pitch:12);
                }
                Slab(board,0x6a3d33,0,18.4f,z-.1f,40.4f,.6f,.8f);
                Slab(wood,0x4c3a30,0,-5.0f,z-.4f,40,2.4f,.2f);
                for (int i=-26;i<=26;i++)
                {
                    float x=i*.76f;
                    Put(PrimitiveType.Sphere,Paint(0xffbd6e,true),x,18.85f,z-.4f,.13f,.13f,.13f);
                    if (i%4==0) Shine(0xffa652,new Vector3(x,18.7f,z-1),.55f,4);
                }
                for (int i=-3;i<=3;i++) Shine(0xffa652,new Vector3(i*5.6f,-5.5f,z-1.6f),.5f,4.5f);
            }

            void Truck()
            {
                const int teal=0x2c6a69,cream=0xcfc3a5;
                const float bed=-1f; // Low enough that the rails stay under the menu.
                // Planked bed with steel strips.
                for (int i=-4;i<=4;i++)
                {
                    Slab(wood,i%2==0?0x7a5638:0x6b4a31,i*.178f,bed-.03f,.55f,.17f,.05f,2.7f);
                    if (i<4) Slab(chrome,0x9a9c9e,(i+.5f)*.178f,bed+.0f,.55f,.022f,.012f,2.7f);
                }
                foreach (int s in new[]{-1,1})
                {
                    Soft(paint,teal,s*.86f,bed+.14f,.5f,.1f,.36f,2.66f,.04f);
                    Soft(paint,cream,s*.875f,bed+.335f,.5f,.17f,.07f,2.7f,.032f);
                    // Rounded fender over each rear wheel.
                    Lathe(paint,teal,Matrix4x4.TRS(new Vector3(s*.92f,bed-.32f,.75f),Quaternion.Euler(0,0,-90*s),Vector3.one),26,
                        new Vector2[]{new(.62f,0),new(.63f,.1f),new(.58f,.2f),new(.44f,.25f),new(0,.26f)});
                    Wheel(new Vector3(s*1.06f,bed-.42f,.75f),s);
                    Soft(chrome,0xb8bcc0,s*.86f,bed-.02f,1.93f,.12f,.2f,.05f,.02f);
                    Put(PrimitiveType.Cylinder,Paint(0xd8281c,true),s*.98f,bed+.12f,1.86f,.13f,.03f,.13f,0,90);
                    Shine(0xff3020,new Vector3(s*.98f,bed+.12f,2.1f),.03f,1.6f);
                }
                // Tailgate folded flat, chained at both corners.
                Soft(paint,teal,0,bed-.06f,2.24f,1.66f,.07f,.6f,.03f);
                Slab(chrome,0xa6aaae,0,bed-.02f,2.24f,1.5f,.012f,.035f);
                // Cab at our backs.
                Soft(paint,teal,0,-.42f,-1.55f,1.84f,1.1f,1.1f,.12f);
                Soft(glass,0x0c1116,0,.3f,-1.5f,1.6f,.5f,1.02f,.1f);
                Soft(paint,cream,0,.62f,-1.5f,1.7f,.2f,1.16f,.095f);
                // Quilts, cushions and supper.
                Sheet(wool,26,30,(u,v)=>
                {
                    float x=(u-.5f)*1.62f,z=Mathf.Lerp(-.72f,1.72f,v);
                    float fold=.022f*Mathf.Sin(x*7+z*3)+.016f*Mathf.Sin(z*9-x*4)+.012f*Mathf.Sin(x*17+z*2);
                    return new Vector3(x+.02f*Mathf.Sin(z*5),bed+.075f+fold+.05f*Mathf.Pow(Mathf.Abs(x)/.8f,4),z);
                },0x8c2f2a,new Vector3(0,50,0));
                for (int i=-1;i<=1;i++) Soft(cotton,i==0?0xcdbb98:i<0?0x35566b:0xb0703a,i*.52f,bed+.34f,-.72f,.5f,.46f,.2f,.095f,0,-19,i*3);
                Soft(cotton,0x4f6b52,.55f,bed+.17f,.02f,.42f,.17f,.4f,.08f,24);
                Soft(paint,0xa8322c,-.6f,bed+.18f,1.28f,.36f,.2f,.27f,.03f,9);
                Soft(paint,0xe0d8c4,-.6f,bed+.305f,1.28f,.375f,.06f,.285f,.03f,9);
                Lathe(paint,0xd9cdb4,At(.6f,bed+.08f,.93f),24,new Vector2[]{new(.085f,0),new(.115f,.2f),new(.12f,.205f),new(.11f,.205f)},carve:null);
                for (int i=0;i<110;i++)
                {
                    float a=R()*6.3f,r=Mathf.Sqrt(R())*.1f,k=.017f+R()*.013f;
                    Puff(i%3==0?0xe8cb80:0xefe2bd,.6f+Mathf.Cos(a)*r,bed+.29f+(.1f-r)*.45f+R()*.012f,.93f+Mathf.Sin(a)*r,k,R()*90);
                }
                void Puff(int c,float x,float y,float z,float k,float turn)
                {
                    var m=Matrix4x4.TRS(new Vector3(x,y,z),Quaternion.Euler(turn,turn*3,0),Vector3.one*k);
                    Soft(corn,c,m,Vector3.one,.45f,false);
                }
                for (int i=0;i<2;i++)
                    Lathe(glass,i==0?0x5a2a16:0x2d5a34,At(-.3f+i*.1f,bed+.08f,1.42f+i*.06f),14,new Vector2[]{new(.032f,0),new(.033f,.12f),new(.014f,.18f),new(.013f,.23f),new(0,.232f)});
                Lantern(new Vector3(.66f,bed+.22f,1.46f),.115f,.075f,2.4f,chrome);
                // A few bulbs along the cab, behind the viewer.
                Festoon(new Vector3(-.82f,.78f,-1.1f),new Vector3(.82f,.78f,-1.1f),.1f,8,.036f,.011f);
            }

            void Wheel(Vector3 p,int s)
            {
                var m=Matrix4x4.TRS(p,Quaternion.Euler(0,0,-90*s),Vector3.one);
                Lathe(rubber,0x131315,m,20,new Vector2[]{new(.34f,-.1f),new(.35f,.06f),new(.32f,.1f),new(.24f,.1f)});
                Lathe(paint,0xc9c2b2,m,20,new Vector2[]{new(.27f,.102f),new(.21f,.104f)});
                Lathe(chrome,0xa9adb1,m,16,new Vector2[]{new(.21f,.09f),new(.19f,.12f),new(.07f,.13f),new(0,.15f)});
            }

            // Fifties bodywork, lofted along its length. Nose toward the screen.
            void Car(Matrix4x4 m,int colour,int kind)
            {
                float length=kind==2?4.9f:5.15f;
                bool wagon=kind==1,truck=kind==3;
                float Smooth(float a,float b,float t) => Mathf.SmoothStep(0,1,Mathf.InverseLerp(a,b,t));
                // v: 0 tail, 1 nose.
                float Top(float v) => .56f+.37f*Smooth(0,.05f,v)*Smooth(1,.93f,v)+.05f*Smooth(.62f,.3f,v)-.05f*Smooth(.6f,.95f,v);
                float Half(float v) => .7f+.25f*Smooth(0,.09f,v)*Smooth(1,.9f,v);
                Vector3 Shell(float u,float v,float grow)
                {
                    float t=Mathf.PI*(1-u),c=Mathf.Cos(t),s=Mathf.Max(0,Mathf.Sin(t));
                    float w=Half(v)+grow,h=Top(v)-.3f+grow;
                    return m.MultiplyPoint3x4(new Vector3(w*Mathf.Sign(c)*Mathf.Pow(Mathf.Abs(c),.36f),.3f+h*Mathf.Pow(s,.42f),(v-.5f)*length));
                }
                var core=m.MultiplyPoint3x4(new Vector3(0,.5f,0));
                Sheet(paint,20,26,(u,v)=>Shell(u,v,0),colour,core,false,shade:(u,v)=>u<.06f||u>.94f?.4f:1);
                foreach (float end in new[]{0f,1f})
                    Sheet(paint,20,2,(u,v)=>Vector3.Lerp(Shell(u,end,0),m.MultiplyPoint3x4(new Vector3(0,.5f,(end-.5f)*length*1.012f)),v),colour,m.MultiplyPoint3x4(new Vector3(0,.5f,(end-.5f)*40)));
                // Cabin: dark glass with a painted roof.
                float from=wagon?.05f:truck?.44f:.24f,to=.66f,lift=.52f;
                Vector3 Cabin(float u,float v,float rise)
                {
                    float t=Mathf.PI*(1-u),c=Mathf.Cos(t),s=Mathf.Max(0,Mathf.Sin(t));
                    float ends=Smooth(0,wagon||truck?.12f:.36f,v)*Smooth(1,.66f,v);
                    float w=.8f-.13f*Mathf.Pow(s,.6f);
                    return m.MultiplyPoint3x4(new Vector3(w*Mathf.Sign(c)*Mathf.Pow(Mathf.Abs(c),.4f),.84f+(lift*Mathf.Pow(s,.45f)+rise)*ends,(Mathf.Lerp(from,to,v)-.5f)*length));
                }
                Sheet(glass,18,16,(u,v)=>Cabin(u,v,0),0x0d1218,core,false);
                float start=wagon||truck?.1f:.3f;
                Sheet(paint,14,10,(u,v)=>Cabin(Mathf.Lerp(.2f,.8f,u),Mathf.Lerp(start,.7f,v),.018f),kind==0?0xd8cdb2:colour,core,false);
                foreach (int s in new[]{-1,1})
                {
                    foreach (float z in new[]{-1.5f,1.55f})
                    {
                        var q=m*Matrix4x4.TRS(new Vector3(s*.85f,.34f,z),Quaternion.Euler(0,0,-90*s),Vector3.one);
                        Lathe(rubber,0x111113,q,16,new Vector2[]{new(.33f,-.1f),new(.34f,.07f),new(.31f,.11f),new(.2f,.11f)});
                        Lathe(chrome,0xa9adb1,q,14,new Vector2[]{new(.2f,.1f),new(.17f,.13f),new(0,.15f)});
                    }
                    if (!truck)
                        // Tail fins.
                        Sheet(paint,3,8,(u,v)=>{float a=Mathf.Pow(1-v,1.4f); float side=u<.34f?0:u>.66f?1:.5f; return m.MultiplyPoint3x4(new Vector3(s*(.84f+(side-.5f)*.1f),.8f+(side==.5f?.31f*a:0)+.05f,(v*.42f-.505f)*length));},colour,m.MultiplyPoint3x4(new Vector3(0,.6f,0)),false);
                    var lamp=m.MultiplyPoint3x4(new Vector3(s*.76f,.68f,-length*.5f+.03f));
                    float yaw=m.rotation.eulerAngles.y;
                    Put(PrimitiveType.Sphere,Paint(0x8a1712,true),lamp.x,lamp.y,lamp.z,.15f,.12f,.09f,0,0,yaw);
                    Soft(chrome,0xb4b8bc,m*Matrix4x4.Translate(new Vector3(s*.95f,.62f,.1f)),new Vector3(.03f,.035f,length*.72f),.012f,false);
                }
                Soft(chrome,0xb4b8bc,m*Matrix4x4.Translate(new Vector3(0,.42f,-length*.5f-.05f)),new Vector3(1.8f,.15f,.14f),.05f,false);
                Soft(chrome,0xb4b8bc,m*Matrix4x4.Translate(new Vector3(0,.42f,length*.5f+.05f)),new Vector3(1.8f,.15f,.14f),.05f,false);
                Slab(paint,0xd9d2ba,m*Matrix4x4.Translate(new Vector3(0,.6f,-length*.5f-.035f)),new Vector3(.32f,.14f,.01f));
            }

            void SnackBar()
            {
                const float x=-21.5f,z=1;
                float y=Ground(x,z);
                var m=Matrix4x4.TRS(new Vector3(x,y,z),Quaternion.Euler(0,72,0),Vector3.one);
                void Part(Batch b,int c,float px,float py,float pz,float w,float h,float d,float pitch=0) =>
                    Slab(b,c,m*Matrix4x4.TRS(new Vector3(px,py,pz),Quaternion.Euler(pitch,0,0),Vector3.one),new Vector3(w,h,d));
                Part(board,0xb9ad93,0,.55f,0,9,1.1f,3.4f);
                Part(board,0xb9ad93,0,2.75f,0,9,.5f,3.4f);
                Part(board,0x9c4a36,0,1.8f,-1.4f,9,1.6f,.3f);
                foreach (float px in new[]{-4.4f,-1.5f,1.5f,4.4f}) Part(board,0xb9ad93,px,1.8f,1.6f,.2f,1.6f,.2f);
                Part(wood,0x7a5638,0,1.12f,1.85f,9.2f,.07f,.6f);
                for (int i=0;i<12;i++) Part(cotton,i%2==0?0xb23a30:0xded3bb,-4.24f+i*.77f,2.4f,2.35f,.77f,.05f,1.5f,16);
                Part(board,0x74382c,0,3.1f,.1f,9.8f,.2f,4.3f);
                var turn=m.rotation.eulerAngles.y;
                void Neon(int c,float px,float py,float w,float h)
                {
                    var p=m.MultiplyPoint3x4(new Vector3(px,py,2.36f));
                    Put(PrimitiveType.Cube,Paint(c,true),p.x,p.y,p.z,w,h,.04f,0,0,turn);
                }
                Part(board,0x2a2430,0,3.95f,2.2f,5.2f,1.5f,.2f);
                Neon(0xff4f6e,0,4.6f,4.9f,.045f); Neon(0xff4f6e,0,3.3f,4.9f,.045f);
                Neon(0xff4f6e,-2.45f,3.95f,.045f,1.3f); Neon(0xff4f6e,2.45f,3.95f,.045f,1.3f);
                // SNACKS in bent tubing, on a 2 by 4 grid per letter.
                void Tube(float x0,float y0,float x1,float y1)
                {
                    var p=m.MultiplyPoint3x4(new Vector3((x0+x1)/2,(y0+y1)/2,2.37f));
                    var d=new Vector2(x1-x0,y1-y0);
                    Put(PrimitiveType.Cube,Paint(0x7df0e6,true),p.x,p.y,p.z,d.magnitude+.03f,.05f,.04f,Mathf.Atan2(d.y,d.x)*Mathf.Rad2Deg,0,turn);
                }
                var letters=new Dictionary<char,string>{['S']="2404 0402 0222 2220 2000",['N']="0004 0420 2024",['A']="0003 0314 1423 2320 0121",['C']="2404 0400 0020",['K']="0004 0224 0220"};
                string word="SNACKS";
                for (int i=0;i<word.Length;i++)
                    foreach (var bar in letters[word[i]].Split(' '))
                        Tube(2.02f-i*.72f-(bar[0]-'0')*.22f,3.58f+(bar[1]-'0')*.19f,2.02f-i*.72f-(bar[2]-'0')*.22f,3.58f+(bar[3]-'0')*.19f);
                for (int i=-1;i<=1;i++)
                {
                    var p=m.MultiplyPoint3x4(new Vector3(i*2.9f,2.42f,.3f));
                    Put(PrimitiveType.Sphere,Paint(0xffc27a,true),p.x,p.y,p.z,.28f,.2f,.28f);
                    Shine(0xffb060,p+Vector3.down*.25f,3.2f,9);
                }
                Shine(0xff4f6e,m.MultiplyPoint3x4(new Vector3(0,3.9f,3.2f)),.9f,6);
            }
        }
    }
}
