using System.Collections.Generic;
using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        // An A-frame cabin high above a snowed-in valley. The picture hangs before the glass gable.
        void SnowedIn()
        {
            const float floor=-1.2f,half=7.6f,rise=9.4f,front=7.4f,back=-4.8f,deep=front-back,loft=1.75f;
            float Wide(float y) => half*(1-(y-floor)/rise);
            var pine=Surface(.22f,1.1f,.05f,pattern:4,rough:3);
            var polished=Surface(.2f,1.2f,.14f,pattern:4,rough:2.4f);
            var rock=Surface(.25f,1.2f); var bark=Surface(.35f,1); var cut=Surface(.12f,1.2f);
            var wool=Surface(.16f,1.5f,sheen:.7f);
            var knit=Surface(.1f,1.4f,sheen:.6f,pattern:5);
            var rug=Surface(.2f,1.3f,sheen:.4f,pattern:2);
            var iron=Surface(.1f,.8f,.25f,metal:.5f,rough:2.5f);
            var clay=Surface(.1f,1.2f,.3f,rough:2);
            var snow=Surface(.14f,.25f);
            var range=Surface(.3f,0); range.Far=true;
            var needles=Surface(.4f,.1f); needles.Far=true;
            var caps=Surface(.1f,.1f); caps.Far=true;

            // Outside: moonlit slopes, a village far below and slow, heavy snow.
            Dome("Night");
            Put(PrimitiveType.Sphere,Paint(0xe8edff,true),52,74,92,5,5,5);
            float Slope(float x,float z)
            {
                float r=Mathf.Sqrt(x*x+z*z);
                float y=-2-.35f*Mathf.Max(0,Mathf.Min(r,46)-9)+.5f*Mathf.PerlinNoise(x*.13f+9,z*.13f+4);
                return y+Mathf.SmoothStep(0,1,(r-50)/62)*(14+46*Ridges(x*.0135f,z*.0135f));
            }
            Land(snow,range,Slope,0xdce6f4,26,146,260,26,80,(x,z,up)=>new Vector2(x,z).magnitude<55?1:Mathf.Lerp(.34f,1,Mathf.SmoothStep(0,1,(up-.52f)/.22f)));
            for (int i=0;i<150;i++)
            {
                float a=R()*Mathf.PI*2,r=15+R()*R()*44,x=Mathf.Sin(a)*r,z=Mathf.Cos(a)*r;
                if (Mathf.Abs(x)<z*.55f && r<34) continue;
                Fir(needles,caps,x,Slope(x,z)-.2f,z,5+R()*7,0x35503f);
            }
            for (int i=0;i<34;i++)
            {
                float x=-6+R()*44-22,z=43+R()*12,y=Slope(x,z);
                Slab(range,0x2a2322,x,y+.4f,z,1.5f,1.3f,1.3f); Slab(caps,0xe4ecf6,x,y+1.15f,z,1.8f,.3f,1.6f);
                Put(PrimitiveType.Cube,Paint(0xffbe6a,true),x,y+.6f,z-.7f,.5f,.36f,.05f);
            }
            Drift(new Vector3(-16,-5,front+.5f),new Vector3(32,18,20),1500,.1f,new Color(.40f,.45f,.56f),new Vector2(.12f,-.62f),.16f,false,Pick("snow")==0);

            // Shell.
            var inside=new Vector3(0,1,1);
            int[] oak={0x7a5233,0x86593a,0x6e4a30,0x8f6340},cedar={0x8a5c38,0x7c5232,0x96673f,0x734b2e};
            Boards(polished,oak,new Vector3(-half,floor,back),new Vector3(0,0,deep),new Vector3(half*2,0,0),58,inside,26);
            foreach (int s in new[]{-1,1})
            {
                Boards(pine,cedar,new Vector3(s*half,floor,back),new Vector3(0,0,deep),new Vector3(-s*half,rise,0),44,inside,20);
                for (int i=0;i<=5;i++)
                {
                    float z=back+.1f+i*(deep-.2f)/5;
                    var up=new Vector3(-s*rise,-half,0).normalized;
                    Beam(pine,0x5a3a24,new Vector3(s*half,floor,z)+up*.13f,new Vector3(0,floor+rise,z)+up*.13f,up,.17f,.27f,18);
                }
            }
            Beam(pine,0x4d3220,new Vector3(0,floor+rise-.42f,back),new Vector3(0,floor+rise-.42f,front),Vector3.up,.22f,.36f,14);
            for (int i=0;i<62;i++)
            {
                float x=-half+(i+.5f)*half*2/62,h=rise*(1-Mathf.Abs(x)/half);
                int tone=Shade(cedar[i%4],.8f+.2f*R());
                void Upright(float from,float to) => Board(pine,tone,new Vector3(x-half/62,floor+from,back),new Vector3(0,to-from,0),new Vector3(half*2/62,0,0),inside,12);
                if (x>1.55f && x<3.25f) { Upright(0,.95f); Upright(2.15f,h); } else Upright(0,h);
            }
            // Glass gable of slim steel bars.
            for (int i=-3;i<=3;i++)
                Beam(iron,0x191a1d,new Vector3(i*1.9f,floor,front),new Vector3(i*1.9f,floor+rise*(1-Mathf.Abs(i*1.9f)/half),front),Vector3.forward,.075f,.12f,12);
            foreach (float y in new[]{floor+.06f,.7f,2.6f,4.5f,6.3f})
                Beam(iron,0x191a1d,new Vector3(-Wide(y),y,front),new Vector3(Wide(y),y,front),Vector3.up,.12f,.075f,20);

            Fireplace(new Vector3(-4.75f,floor,4.5f));

            // Seats in a loose half circle on a woven rug.
            Lathe(rug,0x6b2a22,At(0,floor,1.15f),56,new Vector2[]{new(3.1f,0),new(3.08f,.016f),new(2.86f,.018f)});
            Lathe(rug,0x8f7a5c,At(0,floor,1.15f),56,new Vector2[]{new(2.86f,.019f),new(2.7f,.02f)});
            Lathe(rug,0x5a2622,At(0,floor,1.15f),56,new Vector2[]{new(2.7f,.018f),new(0,.018f)});
            Couch(At(0,floor,0),wool,pine,0x4b5a4c,2.5f,3);
            Couch(At(-2.3f,floor,.9f,24),wool,pine,0x8a4a2c,1.02f,1);
            Couch(At(2.3f,floor,.9f,-24),wool,pine,0x7c6d58,1.02f,1);
            Soft(knit,0x9a3a30,.78f,floor+.74f,-.2f,.46f,.44f,.17f,.08f,-14,-18);
            Soft(wool,0xd9ccb2,-.8f,floor+.74f,-.2f,.46f,.44f,.17f,.08f,16,-18);
            Sheet(knit,10,22,(u,v)=>new Vector3(2.62f+(u-.5f)*.5f,floor+(v<.45f?1.0f-.02f*Mathf.Sin(u*9):Mathf.Lerp(1.0f,.18f,(v-.45f)/.55f))+.012f*Mathf.Sin(u*14+v*9),(v<.45f?.42f+v*.2f:.51f+(v-.45f)*.1f)),0x2f5560,new Vector3(3.4f,2,3));
            // A slice of trunk for a table, with cocoa.
            var table=new Vector3(0,floor,2.0f);
            float Bark(float a,float _) => 1+.05f*Mathf.Sin(a*3+1)+.025f*Mathf.Sin(a*9);
            Lathe(pine,0x4a3122,At(table.x,table.y,table.z),36,new Vector2[]{new(.58f,.02f),new(.56f,.2f),new(.6f,.36f)},carve:Bark);
            Lathe(polished,0xb58354,At(table.x,table.y,table.z),36,new Vector2[]{new(.6f,.36f),new(.585f,.378f),new(0,.378f)},carve:Bark);
            Mug(clay,0xb8452f,table+new Vector3(-.2f,.378f,-.18f)); Mug(clay,0xe3d9c4,table+new Vector3(.12f,.378f,-.28f));
            Slab(clay,0x2f4a56,table.x+.22f,table.y+.395f,table.z+.08f,.27f,.034f,.2f,20); Slab(clay,0xa9763c,table.x+.21f,table.y+.427f,table.z+.08f,.24f,.03f,.18f,9);
            Candle(table+new Vector3(-.2f,.378f,.2f),.09f);

            // Firewood, skis and a lamp by the glass on the right.
            Woodpile(bark,cut,4.05f,6.0f,floor+.09f,floor+1.42f,5.6f);
            foreach (float z in new[]{5.44f,5.76f})
            {
                foreach (float x in new[]{4.02f,6.03f}) Beam(iron,0x1b1b1d,new Vector3(x,floor,z),new Vector3(x,floor+1.5f,z),Vector3.forward,.035f,.035f,6);
                Beam(iron,0x1b1b1d,new Vector3(4.02f,floor+.07f,z),new Vector3(6.03f,floor+.07f,z),Vector3.up,.035f,.035f,8);
            }
            foreach (float x in new[]{4.02f,6.03f}) Beam(iron,0x1b1b1d,new Vector3(x,floor+1.48f,5.44f),new Vector3(x,floor+1.48f,5.76f),Vector3.up,.035f,.035f,3);
            for (int i=0;i<2;i++) Soft(clay,0xb9382c,3.55f+i*.13f,floor+.98f,6.4f,.085f,2.0f,.02f,.009f,0,9,i*3-2);
            var lamp=new Vector3(3.75f,floor,3.55f);
            Rod(iron,0x26211c,lamp,lamp+Vector3.up*1.5f,.013f);
            Lathe(iron,0x26211c,At(lamp.x,lamp.y,lamp.z),24,new Vector2[]{new(.17f,0),new(.17f,.02f),new(0,.03f)});
            Lathe(wool,0xd9b98a,At(lamp.x,lamp.y+1.38f,lamp.z),28,new Vector2[]{new(.2f,0),new(.135f,.27f)});
            Put(PrimitiveType.Cylinder,Paint(0xffc88a,true),lamp.x,lamp.y+1.5f,lamp.z,.25f,.22f,.25f);
            Shine(0xffb872,lamp+new Vector3(0,1.32f,0),1.7f,6);
            Shine(0xffb872,lamp+new Vector3(0,1.75f,0),.7f,4);

            // Sleeping loft above and behind.
            Boards(pine,cedar,new Vector3(-Wide(loft),loft-.03f,back),new Vector3(Wide(loft)*2,0,0),new Vector3(0,0,-1.6f-back),14,new Vector3(0,-9,0),14);
            Boards(polished,oak,new Vector3(-Wide(loft),loft,back),new Vector3(Wide(loft)*2,0,0),new Vector3(0,0,-1.6f-back),14,new Vector3(0,9,0),14);
            Beam(pine,0x4d3220,new Vector3(-Wide(loft-.1f),loft-.1f,-1.62f),new Vector3(Wide(loft-.1f),loft-.1f,-1.62f),Vector3.up,.18f,.3f,16);
            Beam(pine,0x5a3a24,new Vector3(-1.7f,loft+.66f,-1.62f),new Vector3(3.7f,loft+.66f,-1.62f),Vector3.up,.07f,.06f,16);
            for (int i=-4;i<=9;i++) Rod(iron,0x1d1b1a,new Vector3(i*.4f,loft,-1.62f),new Vector3(i*.4f,loft+.64f,-1.62f),.009f,6);
            Soft(wool,0xcfc3ae,0,loft+.2f,-3.1f,2.2f,.32f,1.9f,.12f);
            Soft(knit,0x35566b,0,loft+.33f,-2.7f,2.26f,.16f,1.15f,.07f);
            Bulbs(iron,new Vector3(-2.7f,4.75f,-1.4f),new Vector3(2.7f,4.75f,-1.4f),.3f,14,.036f,.035f,2.6f);
            foreach (int s in new[]{-1,1}) Beam(pine,0x4d3220,new Vector3(s*2.9f,floor,-1.62f),new Vector3(s*2.9f,loft-.2f,-1.62f),Vector3.forward,.2f,.2f,10);

            Entrance(pine,polished,wool,knit,iron,clay,floor,back,loft);

            // One bank of snow against the glass: a rounded face from the ground up, rolling away
            // and dropping out of sight behind. It is deeper toward the corners, and lit by the sky alone.
            Sheet(caps,96,26,(u,v)=>
            {
                float x=(u*2-1)*half,side=Mathf.Abs(x)/half,away=Mathf.Max(0,(v-.4f)/.6f);
                float deep=.40f+.42f*side*side+.26f*(Mathf.PerlinNoise(x*.5f+30,2)-.5f);
                float turn=Mathf.Min(1,v/.4f)*Mathf.PI/2;
                float roll=.3f*(Mathf.PerlinNoise(x*.45f+7,away*2.4f+5)-Mathf.PerlinNoise(x*.45f+7,5))+.22f*away-2.6f*away*away*away;
                return new Vector3(x,floor-.1f+deep*Mathf.Sin(turn)+roll,front+.07f+.42f*(1-Mathf.Cos(turn))+3.4f*away);
            },0xe4ecf6,new Vector3(0,9,0));
            Drift(new Vector3(-9,-2.4f,front+.35f),new Vector3(18,11,5),1300,.05f,new Color(.44f,.49f,.59f),new Vector2(.10f,-.55f),.14f,false,Pick("snow")==0);

            Bake(.24f,new Vector3(.034f,.036f,.052f),new Vector3(.046f,.030f,.020f),new Vector3(.44f,.62f,.78f),new Vector3(.17f,.22f,.36f));

            void Candle(Vector3 p,float tall)
            {
                Lathe(wool,0xefe2c6,At(p.x,p.y,p.z),14,new Vector2[]{new(.032f,0),new(.032f,tall),new(0,tall-.006f)});
                Put(PrimitiveType.Sphere,Paint(0xffd08a,true),p.x,p.y+tall+.022f,p.z,.014f,.042f,.014f);
                Firelight(p+Vector3.up*(tall+.05f),.045f,1.8f);
            }

            void Fireplace(Vector3 p)
            {
                float yaw=Mathf.Atan2(-p.x,-p.z)*Mathf.Rad2Deg;
                var m=At(p.x,p.y,p.z,yaw);
                Vector3 P(float x,float y,float z) => m.MultiplyPoint3x4(new Vector3(x,y,z));
                Matrix4x4 M(float x,float y,float z,float turn=0) => m*Matrix4x4.TRS(new Vector3(x,y,z),Quaternion.Euler(0,turn,0),Vector3.one);
                // Mortar core, then stone laid over every face that shows.
                const int mortar=0x4d4740; const float wide=1.16f,breast=.8f,deep_=.4f;
                foreach (int s in new[]{-1,1}) Slab(rock,mortar,M(s*.88f,.75f,0),new Vector3(.56f,1.5f,deep_*2));
                Slab(rock,mortar,M(0,1.26f,0),new Vector3(1.3f,.5f,deep_*2)); Slab(rock,0x1c1917,M(0,.6f,-.41f),new Vector3(1.3f,1.3f,.06f));
                Slab(rock,mortar,M(0,3.5f,-.05f),new Vector3(breast*2,4.2f,.62f)); Slab(rock,mortar,M(0,1.5f,0),new Vector3(wide*2,.04f,deep_*2));
                int[] tones={0x857a6e,0x978a7a,0x6f6a66,0xa08d76,0x86705f,0x67625f,0x7b7f80};
                var face=m*Matrix4x4.Translate(new Vector3(0,0,deep_));
                Masonry(rock,face,new Rect(-wide,.17f,.56f,.84f),.25f,tones); Masonry(rock,face,new Rect(.6f,.17f,.56f,.84f),.25f,tones);
                Masonry(rock,face,new Rect(-wide,1.01f,.32f,.32f),.26f,tones); Masonry(rock,face,new Rect(.84f,1.01f,.32f,.32f),.26f,tones);
                // One long stone carries the opening, blackened underneath by years of smoke.
                int lintel=rock.At.Count;
                Block(rock,face,new List<Vector2>{new(-.83f,1.02f),new(.83f,1.02f),new(.82f,1.31f),new(-.8f,1.32f)},.085f,0x93877a,.013f);
                Settle(rock,lintel,0x1a1512,Vector3.down,.1f,.7f);
                Masonry(rock,m*Matrix4x4.Translate(new Vector3(0,0,.26f)),new Rect(-breast,1.52f,breast*2,3.4f),.27f,tones);
                foreach (int s in new[]{-1,1})
                {
                    var turn=Quaternion.Euler(0,s*90,0);
                    Masonry(rock,m*Matrix4x4.TRS(new Vector3(s*wide,0,0),turn,Vector3.one),new Rect(-deep_,.0f,deep_*2,1.5f),.26f,tones);
                    Masonry(rock,m*Matrix4x4.TRS(new Vector3(s*breast,0,0),turn,Vector3.one),new Rect(s>0?-.26f:-.36f,1.52f,.62f,3.4f),.26f,tones);
                    Brickwork(rock,m*Matrix4x4.TRS(new Vector3(s*.6f,0,0),Quaternion.Euler(0,-s*90,0),Vector3.one),new Rect(s>0?-.38f:-.4f,.17f,.78f,.84f),0x4a352c);
                }
                Brickwork(rock,m*Matrix4x4.Translate(new Vector3(0,0,-.37f)),new Rect(-.6f,.17f,1.2f,.84f),0x4a352c);
                Slab(rock,0x241d1a,M(0,.085f,0),new Vector3(1.24f,.17f,.8f));
                // Raised hearth of broad flags.
                Slab(rock,mortar,M(0,.07f,.88f),new Vector3(2.66f,.14f,.94f));
                Masonry(rock,m*Matrix4x4.TRS(new Vector3(0,.13f,.88f),Quaternion.Euler(-90,0,0),Vector3.one),new Rect(-1.34f,-.48f,2.68f,.96f),.46f,tones,.014f,.035f,1.1f);
                Masonry(rock,m*Matrix4x4.Translate(new Vector3(0,0,1.34f)),new Rect(-1.33f,0,2.66f,.14f),.34f,tones,.014f,.03f,1.2f);
                foreach (int s in new[]{-1,1}) Masonry(rock,m*Matrix4x4.TRS(new Vector3(s*1.32f,0,.88f),Quaternion.Euler(0,s*90,0),Vector3.one),new Rect(-.47f,0,.94f,.14f),.34f,tones,.014f,.03f,1.2f);
                foreach (int s in new[]{-1,1}) Hewn(pine,0x5a3a24,P(s*.98f,1.18f,.46f),P(s*.98f,1.34f,.6f),m.MultiplyVector(Vector3.forward),.13f,.16f,8);
                Hewn(polished,0x7a5032,P(-1.36f,1.42f,.52f),P(1.36f,1.42f,.52f),Vector3.up,.34f,.17f,44);
                foreach (float x in new[]{-1.02f,-.86f,.95f}) Candle(P(x,1.51f,.5f),.12f+.07f*Mathf.Abs(x*7%1));
                Lathe(clay,0x4f6f72,M(.62f,1.51f,.48f),22,new Vector2[]{new(.06f,0),new(.1f,.1f),new(.07f,.22f),new(.035f,.27f),new(.045f,.31f)});
                Slab(polished,0x3a2a1e,m*Matrix4x4.TRS(new Vector3(-.1f,1.78f,.36f),Quaternion.Euler(-6,0,0),Vector3.one),new Vector3(.66f,.5f,.03f));
                Slab(clay,0x7d95a6,m*Matrix4x4.TRS(new Vector3(-.1f,1.78f,.378f),Quaternion.Euler(-6,0,0),Vector3.one),new Vector3(.56f,.4f,.01f));
                // Logs on a grate.
                for (int i=0;i<5;i++)
                {
                    float x=(i%3-1)*.05f,y=.255f+(i/3)*.13f,z=.0f+(i%3)*.135f+(i/3)*.06f; int first=bark.At.Count;
                    Log(bark,cut,0x5a3f2e,0xa87e54,P(-.4f+x,y,z),P(.4f+x,y+(i%2==0?.05f:-.02f),z+.04f),.058f+.014f*R(),22,18,i%2,.02f);
                    Settle(bark,first,0x120c0a,Vector3.down,-.2f,.8f);
                }
                foreach (float x in new[]{-.3f,.3f}) Rod(iron,0x101010,P(x,.17f,-.1f),P(x,.17f,.45f),.014f);
                bool lit=Pick("fire")==0;
                if (lit)
                {
                    Put(PrimitiveType.Sphere,Paint(0xff6a24,true),P(0,.2f,.12f).x,P(0,.2f,.12f).y,P(0,.2f,.12f).z,.62f,.06f,.24f,0,0,yaw);
                    Flames(P(0,.2f,.1f),1.0f,.82f);
                    Firelight(P(0,.62f,.72f),4.6f,11);
                    Firelight(P(0,.45f,.12f),.5f,1.5f);
                }
                Drift(P(0,.3f,.1f)-new Vector3(.3f,0,.2f),new Vector3(.6f,.9f,.4f),26,.012f,new Color(1.6f,.55f,.12f),new Vector2(0,.5f),.02f,true,lit);
            }
        }
    }
}
