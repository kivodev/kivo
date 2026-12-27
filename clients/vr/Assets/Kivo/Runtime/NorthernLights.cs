using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        // The end of a dock on a lake so still that it doubles the aurora.
        void NorthernLights()
        {
            const float floor=-1.2f,water=-1.62f;
            var wood=Surface(.3f,1.2f,.07f,pattern:4,rough:3); var bark=Surface(.4f,.6f);
            var wool=Surface(.12f,1.4f,sheen:.7f,pattern:5); var cloth=Surface(.12f,1.4f,sheen:.5f);
            var iron=Surface(.1f,.8f,.2f,metal:.4f,rough:2.5f); var paint=Surface(.12f,1.2f,.25f,rough:1.8f); var fluff=Surface(.1f,1);
            var shore=Surface(.2f,.35f); var range=Surface(.3f,0); range.Far=true;
            var needles=Foliage(.25f,.2f); var caps=Foliage(.1f,.3f); var wild=Foliage(.25f,0); wild.Far=true; var tops=Foliage(.1f,0); tops.Far=true;
            var house=Surface(.3f,.4f,pattern:4);
            foreach (var b in new[]{shore,range,needles,caps,wild,tops,house}) b.Mirror=water;

            Dome("Aurora",m=>{ m.SetFloat("_Water",water); m.SetFloat("_Aurora",Curtains); });
            var lake=Dynamic(PrimitiveType.Quad,Own(new Material(Resources.Load<Shader>("Water"))));
            lake.GetComponent<MeshFilter>().sharedMesh=Own(new Mesh{vertices=new Vector3[]{new(-145,water,-145),new(-145,water,145),new(145,water,145),new(145,water,-145)},triangles=new[]{0,1,2,0,2,3},bounds=new Bounds(Vector3.zero,Vector3.one*290)});

            float Coast(float x,float z) => Mathf.Max(Mathf.Abs(x)-(17+Mathf.Max(0,z)*.36f+3.2f*Mathf.Sin(z*.13f+(x>0?1.5f:0))+1.3f*Mathf.Sin(z*.41f)),
                Mathf.Max(-(z+6.5f)+1.4f*Mathf.Sin(x*.33f),z-84+5*Mathf.Sin(x*.06f)));
            float Height(float x,float z)
            {
                float t=Coast(x,z);
                float y=water+(t<0?Mathf.Max(-1.2f,t*.25f):Mathf.Min(t*.22f,1.1f)+.05f*t);
                if (t>0) y+=.5f*Mathf.PerlinNoise(x*.17f+20,z*.17f+20)*Mathf.Clamp01(t/4)+Mathf.SmoothStep(0,1,(t-5)/46)*(5+52*Ridges(x*.0125f+5,z*.0125f+2));
                return y;
            }
            Land(shore,range,Height,0xd3dfec,40,146,260,46,72,(x,z,up)=>Coast(x,z)<9?1:Mathf.Lerp(.30f,1,Mathf.SmoothStep(0,1,(up-.46f)/.24f)));
            for (int i=0,made=0;i<2400 && made<140;i++)
            {
                float a=R()*Mathf.PI*2,r=11+R()*78,x=Mathf.Sin(a)*r,z=Mathf.Cos(a)*r,t=Coast(x,z);
                if (t<1.2f || t>17 || new Vector2(x+25,z-19).magnitude<6.5f) continue;
                bool near=r<34;
                SnowFir(near?bark:wild,near?needles:wild,near?caps:tops,new Vector3(x,Height(x,z)-.15f,z),3.6f+R()*6.5f,0x3c6355,near?9:7,near?7:5);
                made++;
            }
            for (int i=0;i<46;i++)
            {
                float z=-5+R()*46,s=i%2==0?-1:1,x=s*17;
                for (int k=0;k<40 && Coast(x,z)<-.2f;k++) x+=s*.5f;
                Stone(shore,0x5c6066,new Vector3(x,water+.05f,z),.4f+R()*1.1f,level:2);
            }

            // Dock.
            int[] grey={0x6a5a4a,0x5f5145,0x746453,0x57493d};
            Boards(wood,grey,new Vector3(-2.3f,floor,-9),new Vector3(4.6f,0,0),new Vector3(0,0,11.5f),56,new Vector3(0,9,0),12);
            foreach (int s in new[]{-1,1})
            {
                Beam(wood,0x43372d,new Vector3(s*2.24f,floor-.11f,-9),new Vector3(s*2.24f,floor-.11f,2.5f),Vector3.up,.1f,.2f,20);
                for (int i=0;i<5;i++)
                {
                    float z=2.35f-i*2.6f,top=i==0?.62f:.16f;
                    Lathe(bark,0x4d3d31,At(s*2.3f,floor,z),14,new Vector2[]{new(.115f,-1.3f),new(.11f,top),new(.09f,top+.02f),new(0,top+.02f)});
                    if (i>0) Lathe(fluff,0xe2ebf4,At(s*2.3f,floor+top+.01f,z),14,new Vector2[]{new(.12f,0),new(.115f,.05f),new(.06f,.09f),new(0,.1f)});
                }
                Lantern(new Vector3(s*2.3f,floor+.82f,2.35f),.17f,.95f,6,iron);
                Lantern(new Vector3(s*2.0f,floor+.2f,-3.4f),.19f,.8f,5,iron);
            }
            Beam(wood,0x43372d,new Vector3(-2.3f,floor-.11f,2.5f),new Vector3(2.3f,floor-.11f,2.5f),Vector3.up,.1f,.2f,14);
            // Snow swept to the sides.
            foreach (int s in new[]{-1,1})
                Sheet(fluff,6,40,(u,v)=>new Vector3(s*(2.24f-u*(.34f+.2f*Mathf.PerlinNoise(v*17,s+4))),floor+.004f+.085f*Mathf.Sin(u*Mathf.PI)*(.6f+.7f*Mathf.PerlinNoise(v*23,s+9)),Mathf.Lerp(-9,1.9f,v)),0xdbe6f0,new Vector3(0,40,0));

            foreach (var seat in place.Seats)
            {
                var m=At(seat.Eye.x,floor,seat.Eye.z,-seat.Eye.x*8);
                CampChair(m,wood,cloth,0x6d6452);
                int check=seat.Eye.x==0?0x9a342c:0x2f5a63;
                Sheet(wool,14,22,(u,v)=>m.MultiplyPoint3x4(new Vector3((u-.5f)*.62f+.01f*Mathf.Sin(v*12),v<.55f?.445f+.02f*Mathf.Sin(u*11+v*7)-.03f*Mathf.Sin(u*Mathf.PI):Mathf.Lerp(.45f,.09f,(v-.55f)/.45f),v<.55f?Mathf.Lerp(-.28f,.32f,v/.55f):.32f+.05f*Mathf.Sin(u*13)+.05f*(v-.55f))),check,m.MultiplyPoint3x4(new Vector3(0,3,3)));
            }
            // A small fire bowl.
            var bowl=new Vector3(-1.45f,floor,1.25f);
            Lathe(iron,0x2a2422,At(bowl.x,bowl.y,bowl.z),30,new Vector2[]{new(.18f,0),new(.12f,.1f),new(.3f,.2f),new(.42f,.36f),new(.44f,.37f),new(.4f,.35f),new(.26f,.22f),new(0,.2f)});
            for (int i=0;i<4;i++) { float a=i*1.4f; var d=new Vector3(Mathf.Cos(a),0,Mathf.Sin(a))*.24f; Rod(bark,0x2d1c13,bowl+d+Vector3.up*.27f,bowl-d*.4f+Vector3.up*.44f,.042f,9); }
            bool lit=Pick("fire")==0;
            if (lit)
            {
                Put(PrimitiveType.Sphere,Paint(0xff6a24,true),bowl.x,bowl.y+.26f,bowl.z,.42f,.08f,.42f);
                Flames(bowl+Vector3.up*.26f,.62f,.55f);
                Firelight(bowl+Vector3.up*.72f,1.25f,8);
            }
            Drift(bowl+new Vector3(-.3f,.4f,-.3f),new Vector3(.6f,1.5f,.6f),26,.012f,new Color(1.6f,.55f,.12f),new Vector2(0,.45f),.05f,true,lit);
            Soft(wood,0x6b5139,.98f,floor+.17f,.55f,.42f,.34f,.36f,.02f,12); Mug(paint,0xb8452f,new Vector3(.92f,floor+.34f,.5f)); Mug(paint,0xe3d9c4,new Vector3(1.05f,floor+.34f,.6f));

            Boat(Matrix4x4.TRS(new Vector3(3.55f,water+.02f,1.7f),Quaternion.Euler(0,9,2),Vector3.one));
            Cabin(-25,19);

            Bake(.32f,Vector3.Lerp(new Vector3(.028f,.038f,.058f),new Vector3(.030f,.078f,.070f),Curtains),Vector3.Lerp(new Vector3(.011f,.014f,.020f),new Vector3(.012f,.026f,.026f),Curtains),new Vector3(-.5f,.55f,-.62f),new Vector3(.085f,.125f,.165f));

            void Boat(Matrix4x4 m)
            {
                Vector3 Hull(float u,float v,float inset)
                {
                    float a=Mathf.PI*u,taper=Mathf.Pow(Mathf.Max(0,Mathf.Sin(Mathf.Clamp01(.13f+v*.87f)*Mathf.PI)),.55f)*(v<.5f?Mathf.Lerp(.72f,1,v*2):1);
                    float w=(.66f-inset)*taper,sheer=.42f+.3f*Mathf.Pow(Mathf.Abs(v-.45f)*1.8f,2.2f);
                    return m.MultiplyPoint3x4(new Vector3(-Mathf.Cos(a)*w,sheer-(sheer+.1f-inset)*Mathf.Pow(Mathf.Max(0,Mathf.Sin(a)),.62f),(v-.5f)*(3.5f-inset)));
                }
                var core=m.MultiplyPoint3x4(new Vector3(0,.5f,0));
                Sheet(paint,18,26,(u,v)=>Hull(u,v,0),0x9c3b2e,core,false); Sheet(wood,18,26,(u,v)=>Hull(u,v,.035f),0x8a6646,core);
                foreach (bool outer in new[]{true,false})
                    Sheet(outer?paint:wood,18,3,(u,v)=>Vector3.Lerp(Hull(u,0,outer?0:.035f),(Hull(0,0,.035f)+Hull(1,0,.035f))/2,v),outer?0x9c3b2e:0x8a6646,core,!outer);
                foreach (int s in new[]{0,1}) { var rim=new Vector3[25]; for (int i=0;i<25;i++) rim[i]=Hull(s,i/24f,.01f); Moulding(wood,0xb08a5c,rim,Vector3.up,new Vector2[]{new(-.03f,-.02f),new(.03f,-.02f),new(.03f,.02f),new(-.03f,.02f),new(-.03f,-.02f)},core); }
                foreach (float z in new[]{-1.05f,-.1f,.85f}) Slab(wood,0x9a7550,m*Matrix4x4.Translate(new Vector3(0,.27f,z)),new Vector3(1.02f,.035f,.24f));
                foreach (int s in new[]{-1,1})
                {
                    Vector3 a=m.MultiplyPoint3x4(new Vector3(s*.17f,.34f,-.95f)),b=m.MultiplyPoint3x4(new Vector3(s*.2f,.36f,1.0f));
                    Rod(wood,0xb08a5c,a,b,.02f); Soft(wood,0xb08a5c,m*Matrix4x4.TRS(new Vector3(s*.165f,.335f,-1.1f),Quaternion.Euler(-2,0,0),Vector3.one),new Vector3(.13f,.02f,.44f),.008f,false);
                }
                Rod(cloth,0xb7a684,m.MultiplyPoint3x4(new Vector3(-.1f,.68f,1.7f)),new Vector3(2.35f,floor+.4f,2.35f),.012f,6);
            }

            void Cabin(float x,float z)
            {
                float y=Mathf.Max(Height(x,z),water+.4f),yaw=Mathf.Atan2(-x,-z)*Mathf.Rad2Deg;
                var m=At(x,y,z,yaw);
                void Part(Batch b,int c,float px,float py,float pz,float w,float h,float d,float roll=0) =>
                    Slab(b,c,m*Matrix4x4.TRS(new Vector3(px,py,pz),Quaternion.Euler(0,0,roll),Vector3.one),new Vector3(w,h,d));
                for (int i=0;i<11;i++) Part(house,i%2==0?0x5b3d29:0x6a4830,0,-.4f+i*.28f,0,6.2f,.26f,4.4f);
                for (int i=0;i<8;i++) Part(house,0x5b3d29,0,2.75f+i*.25f,0,6.2f-i*.78f,.24f,4.2f);
                foreach (int s in new[]{-1,1}) { Part(house,0x3a2a20,s*1.9f,3.55f,0,4.5f,.12f,5.4f,-s*32.5f); Part(caps,0xd3e0ec,s*1.92f,3.74f,0,4.6f,.26f,5.5f,-s*32.5f); }
                Part(shore,0x6e6a66,1.7f,4.5f,-.8f,.8f,2.4f,.8f); Part(caps,0xd3e0ec,1.7f,5.75f,-.8f,.95f,.18f,.95f);
                void Pane(float px,float py,float w,float h)
                {
                    var p=m.MultiplyPoint3x4(new Vector3(px,py,2.24f));
                    Put(PrimitiveType.Cube,Paint(0xffb765,true),p.x,p.y,p.z,w,h,.05f,0,0,yaw);
                    Put(PrimitiveType.Cube,Paint(0x8a5a2a,true),p.x,water*2-p.y,p.z,w,h*1.25f,.05f,0,0,yaw);
                    Part(house,0x33241a,px,py,2.28f,.06f,h,.04f); Part(house,0x33241a,px,py,2.28f,w,.06f,.04f);
                    Shine(0xffa952,m.MultiplyPoint3x4(new Vector3(px,py-.2f,3.3f)),2.4f,9);
                }
                Pane(-1.9f,1.35f,1.1f,1.0f); Pane(1.9f,1.35f,1.1f,1.0f); Pane(0,3.45f,.8f,.7f);
                Part(house,0x7a3527,0,.95f,2.24f,.95f,2.0f,.08f);
            }
        }
    }
}
