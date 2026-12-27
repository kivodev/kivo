using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        // Red rock country: a fire, a tent and an old camper under the Milky Way.
        void CanyonCamp()
        {
            const float floor=-1.2f;
            var sand=Surface(.35f,1.3f); var dunes=Surface(.5f,0); dunes.Far=true;
            var cliff=Surface(.25f,1.1f,pattern:6); var mesa=Surface(.25f,0,pattern:6); mesa.Far=true;
            var rock=Surface(.4f,1.2f); var bark=Surface(.35f,1); var plant=Surface(.3f,.8f); var cut=Surface(.18f,1.1f);
            var paint=Surface(.05f,1.6f,.35f,rough:1.8f); var glass=Surface(0,.2f,.6f,rough:1); var chrome=Surface(.05f,.6f,.7f,metal:.9f,rough:1.8f);
            var rubber=Surface(.2f,.6f); var canvas=Surface(.14f,1.2f,sheen:.2f); var wool=Surface(.12f,1.4f,sheen:.6f,pattern:5); var iron=Surface(.1f,.8f,.2f,metal:.4f,rough:2.5f);

            bool dusk=Pick("time")==1,lit=Pick("fire")==0;
            if (dusk) Vista(2);
            else Dome("Night");
            float Ground(float x,float z)
            {
                float r=Mathf.Sqrt(x*x+z*z);
                return floor+.03f*(Mathf.PerlinNoise(x*.9f+30,z*.9f+30)-.5f)+Mathf.Clamp01((r-4)/9)*(.7f*(Mathf.PerlinNoise(x*.11f+5,z*.11f+5)-.42f)+.05f*Mathf.Sin(x*2.1f+z*.7f+3*Mathf.PerlinNoise(x*.2f,z*.2f)))
                    -Mathf.Clamp01((r-46)/40)*2;
            }
            Land(sand,dunes,Ground,0xa87a5a,46,146,240,64,16);

            // Walls: a wide mouth ahead, closing behind the camp.
            for (int k=0;k<2;k++)
            {
                int s=k*2-1;
                float seed=k*13+2;
                Vector3 Wall(float u,float v)
                {
                    float z=Mathf.Lerp(-19,45,u);
                    float x=9.6f+Mathf.Max(0,z)*.20f+2.4f*Mathf.Sin(z*.17f+seed)-Mathf.Pow(Mathf.Clamp01(-(z-1)/20),2)*10.5f;
                    float tall=(12.5f+4.5f*Mathf.PerlinNoise(z*.13f+seed,3)+2*Mathf.PerlinNoise(z*.6f,seed))*Mathf.SmoothStep(.12f,1,(46-z)/15);
                    float y=v*tall;
                    // Alcoves, fins and a stepped, leaning profile.
                    float relief=2.6f*Ridges(z*.07f+seed,y*.045f)+.9f*Mathf.PerlinNoise(z*.55f+seed,y*.32f)+.35f*Mathf.PerlinNoise(z*1.7f,y*1.5f+seed);
                    float ledge=.55f*Mathf.PerlinNoise(y*.8f+seed,1.5f)+.28f*Mathf.PerlinNoise(y*2.6f,seed);
                    x+=y*.16f-relief-ledge+1.9f+Mathf.Pow(Mathf.Clamp01((v-.86f)/.14f),2)*4.5f;
                    return new Vector3(s*Mathf.Max(z<-13?0:4.6f,x),floor-.5f+y,z);
                }
                Sheet(cliff,170,72,Wall,0xb0583a,new Vector3(0,3,6));
            }
            // A natural arch and distant buttes, washed by the moon.
            Sheet(mesa,34,90,(u,v)=>
            {
                float a=Mathf.PI*(v*1.04f-.02f),t=u*Mathf.PI*2;
                float thick=4.4f+4.5f*Mathf.Pow(Mathf.Abs(v-.52f)*2,3)+1.7f*Mathf.PerlinNoise(v*7+3,2)+.7f*Mathf.PerlinNoise(v*23,Mathf.Cos(t)+4);
                var spine=new Vector3(-31+Mathf.Cos(a)*14.5f,-5+Mathf.Pow(Mathf.Max(0,Mathf.Sin(a)),.62f)*22,82);
                return spine+new Vector3(Mathf.Cos(a)*Mathf.Cos(t),Mathf.Sin(a)*Mathf.Cos(t),Mathf.Sin(t)*1.2f)*thick*.72f;
            },0xa9553a,new Vector3(-31,5,82));
            foreach (var b in new[]{new Vector4(24,118,19,21),new Vector4(52,96,12,15),new Vector4(-72,104,20,17),new Vector4(2,136,10,28)})
            {
                float seed=b.x;
                float Worn(float a,float y) => 1+.13f*Mathf.Sin(a*3+seed)+.07f*Mathf.Sin(a*7+seed*2)+.035f*Mathf.Sin(a*19+y);
                Lathe(mesa,0xa9553a,At(b.x,-4,b.y),46,new Vector2[]{new(b.z*1.75f,0),new(b.z*1.12f,b.w*.36f),new(b.z*.92f,b.w*.42f),new(b.z*.88f,b.w*.66f),new(b.z*.8f,b.w*.69f),new(b.z*.77f,b.w),new(0,b.w*1.02f)},carve:Worn);
            }

            // Fire ring. Flames and sparks stay below the bottom of the picture from every seat.
            var pit=new Vector3(-1.9f,floor,2.5f);
            for (int i=0;i<13;i++) { float a=i*Mathf.PI*2/13; Stone(rock,0x7b5747,pit+new Vector3(Mathf.Sin(a)*.6f,.06f,Mathf.Cos(a)*.6f),.27f+.07f*R()); }
            Lathe(rock,0x1d1512,At(pit.x,pit.y,pit.z),24,new Vector2[]{new(.55f,.035f),new(0,.05f)});
            for (int i=0;i<6;i++) { float a=i*1.05f; var d=new Vector3(Mathf.Cos(a),0,Mathf.Sin(a)); Log(bark,cut,0x4a3226,0xa67c52,pit+d*.46f+Vector3.up*.06f,pit-d*.03f+Vector3.up*(.23f+.015f*i),.05f,20,14,0,.02f); }
            if (lit)
            {
                Put(PrimitiveType.Sphere,Paint(0xff5f1e,true),pit.x,pit.y+.07f,pit.z,.6f,.12f,.6f);
                Flames(pit+Vector3.up*.05f,.95f,.66f);
                Firelight(pit+Vector3.up*.95f,6.2f,17);
            }
            Drift(pit+new Vector3(-.4f,.3f,-.4f),new Vector3(.8f,.45f,.8f),18,.013f,new Color(1.8f,.6f,.13f),new Vector2(0,.24f),.05f,true,lit);

            // Clear of the largest picture.
            Tent(-7.8f,4.9f); Camper(7.3f,4.1f);
            foreach (var seat in place.Seats) CampChair(At(seat.Eye.x,Ground(seat.Eye.x,seat.Eye.z),seat.Eye.z,-seat.Eye.x*7),bark,canvas,seat.Eye.x==0?0x3f6a62:0xb9813f);
            var lie=Quaternion.Euler(0,24,0)*Vector3.right*.95f; var bench=new Vector3(-3.9f,floor+.2f,2.2f);
            Log(bark,cut,0x7a553c,0xc49a68,bench-lie,bench+lie,.21f,64,44,2);
            Soft(wool,0x9c3a2e,-3.9f,floor+.41f,2.2f,.5f,.05f,.62f,.02f,24);
            Soft(paint,0xb5402f,1.02f,floor+.18f,.52f,.46f,.32f,.3f,.03f,-12); Soft(paint,0xe4dcc8,1.02f,floor+.36f,.52f,.48f,.06f,.32f,.025f,-12);
            Mug(paint,0x4a7f8a,new Vector3(.93f,floor+.39f,.5f)); Mug(paint,0xe8e0cf,new Vector3(1.08f,floor+.39f,.56f));

            for (int i=0;i<70;i++)
            {
                float s=i%2==0?-1:1,z=-9+R()*44,x=s*(5.2f+R()*5+Mathf.Max(0,z)*.17f),size=.16f+R()*R()*1.3f;
                if (new Vector2(x-7.3f,z-4.1f).magnitude<3.6f || new Vector2(x+7.8f,z-4.9f).magnitude<3) continue;
                Stone(rock,0x94604a,new Vector3(x,Ground(x,z)+size*.12f,z),size);
            }
            foreach (var p in new[]{new Vector3(-8.2f,3.1f,14),new Vector3(9.4f,3.7f,13),new Vector3(-4.9f,2.4f,-6.2f),new Vector3(12.5f,2.6f,23),new Vector3(-13,3.2f,27)}) Saguaro(p.x,p.z,p.y);
            for (int i=0;i<44;i++)
            {
                float s=i%2==0?-1:1,z=-6+R()*36,x=s*(4.4f+R()*6+Mathf.Max(0,z)*.13f);
                if (new Vector2(x-7.3f,z-4.1f).magnitude<3.4f || new Vector2(x+7.8f,z-4.9f).magnitude<2.8f) continue;
                for (int k=0;k<13;k++) { float a=R()*6.3f,h=.2f+.28f*R(); Vector3 foot=new(x,Ground(x,z),z); Rod(plant,Shade(0x7a7a52,.7f+.5f*R()),foot,foot+new Vector3(Mathf.Cos(a)*h*.65f,h,Mathf.Sin(a)*h*.65f),.007f,3); }
            }
            if (dusk) Bake(.3f,new Vector3(.060f,.046f,.080f),new Vector3(.034f,.020f,.018f),new Vector3(.94f,.16f,.28f),new Vector3(.40f,.17f,.085f));
            else Bake(.3f,new Vector3(.026f,.032f,.058f),new Vector3(.016f,.010f,.009f),new Vector3(-.42f,.66f,-.40f),new Vector3(.085f,.105f,.165f));

            void Saguaro(float x,float z,float h)
            {
                float y=Ground(x,z);
                float Rib(float a,float _) => 1+.09f*Mathf.Cos(a*13);
                Vector2[] Shaft(float r,float t) => new Vector2[]{new(r*.85f,-.2f),new(r,t*.4f),new(r*.96f,t*.85f),new(r*.7f,t*.96f),new(0,t)};
                Lathe(plant,0x4c6a4a,At(x,y,z),39,Shaft(h*.075f,h),carve:Rib);
                foreach (int s in new[]{-1,1})
                {
                    float at=h*(s<0?.42f:.55f),o=h*.2f*s;
                    Rod(plant,0x4c6a4a,new Vector3(x,y+at,z),new Vector3(x+o,y+at+h*.03f,z),h*.045f,12);
                    Lathe(plant,0x4c6a4a,At(x+o,y+at,z),33,Shaft(h*.05f,h*(s<0?.36f:.28f)),carve:Rib);
                }
            }

            // A bell tent, lit from within.
            void Tent(float x,float z)
            {
                float y=Ground(x,z),yaw=Mathf.Atan2(-x,-z)*Mathf.Rad2Deg;
                var m=At(x,y,z,yaw);
                var warm=Linear(0xffa04a,1);
                const float r=2.1f,wall=.62f,peak=2.75f;
                Vector3 Skin(float u,float v)
                {
                    float a=Mathf.Lerp(24,336,u)*Mathf.Deg2Rad,ease=1-.055f*Mathf.Pow(Mathf.Abs(Mathf.Sin(a*5)),1.4f);
                    float w=v<.22f?r*(1+.03f*v):r*Mathf.Pow(Mathf.Max(0,1-(v-.22f)/.78f),1.12f),h=v<.22f?wall*v/.22f:Mathf.Lerp(wall,peak,(v-.22f)/.78f);
                    return m.MultiplyPoint3x4(new Vector3(Mathf.Sin(a)*(w*ease+.03f),h,Mathf.Cos(a)*(w*ease+.03f)));
                }
                var core=m.MultiplyPoint3x4(new Vector3(0,.8f,0));
                Sheet(canvas,80,26,Skin,0xd8c29a,core,false,wash:(u,v)=>warm*(.52f*Mathf.Exp(-Mathf.Pow((v-.30f)*2.6f,2))+.05f));
                Sheet(canvas,80,26,(u,v)=>Vector3.Lerp(Skin(u,v),core,.012f),0xe0c698,core,wash:(u,v)=>warm*.62f);
                Rod(bark,0x6a4a30,m.MultiplyPoint3x4(Vector3.zero),m.MultiplyPoint3x4(new Vector3(0,peak+.22f,0)),.03f);
                foreach (int s in new[]{-1,1})
                    Sheet(canvas,6,14,(u,v)=>m.MultiplyPoint3x4(Vector3.Lerp(new Vector3(s*(.86f+u*.16f),0,1.95f+u*.22f+.04f*Mathf.Sin(v*9)),new Vector3(s*.05f,2.55f,.12f),v)),0xc9b189,core,false,wash:(u,v)=>warm*.12f);
                Lathe(wool,0x8c3a2c,m,30,new Vector2[]{new(1.8f,.02f),new(0,.025f)});
                Soft(wool,0x40606a,m*Matrix4x4.TRS(new Vector3(-.5f,.17f,-.5f),Quaternion.Euler(0,20,0),Vector3.one),new Vector3(.8f,.26f,1.8f),.1f,true);
                for (int i=0;i<10;i++)
                {
                    float a=(24+i*34.6f)*Mathf.Deg2Rad;
                    Rod(iron,0x9b8a6c,m.MultiplyPoint3x4(new Vector3(Mathf.Sin(a)*r,wall,Mathf.Cos(a)*r)),m.MultiplyPoint3x4(new Vector3(Mathf.Sin(a)*3.15f,.02f,Mathf.Cos(a)*3.15f)),.006f,4);
                }
                var lamp=m.MultiplyPoint3x4(new Vector3(.25f,1.45f,.3f));
                Lantern(lamp,.15f,1.7f,7,iron);
            }

            // Sixties camper, side door open to the fire.
            void Camper(float x,float z)
            {
                float y=Ground(x,z)-.02f,yaw=-104;
                var m=At(x,y,z,yaw); // Local x runs along the van; local z faces the camp.
                var core=m.MultiplyPoint3x4(new Vector3(0,1.1f,0));
                Vector3 P(float a,float b,float c) => m.MultiplyPoint3x4(new Vector3(a,b,c));
                Matrix4x4 M(float a,float b,float c,float turn=0,float roll=0) => m*Matrix4x4.TRS(new Vector3(a,b,c),Quaternion.Euler(0,turn,roll),Vector3.one);
                // Cross-section swept nose to tail; u runs from sill over the roof to the far sill.
                Vector3 Body(float u,float v,float grow)
                {
                    float a=Mathf.PI*u,c=Mathf.Cos(a),s=Mathf.Sin(a),end=Mathf.Min(v,1-v);
                    float round=Mathf.Pow(1-Mathf.Pow(1-Mathf.Clamp01(end/.12f),2.4f),1/2.4f);
                    float w=(.84f+grow)*Mathf.Sign(c)*Mathf.Pow(Mathf.Abs(c),.30f),h=1.56f*Mathf.Pow(Mathf.Max(0,s),.34f);
                    w*=1-.13f*Mathf.Clamp01((h-.75f)/.8f);
                    return P((v-.5f)*(4.3f+grow*2),.38f+(h+grow)*Mathf.Lerp(.45f,1,round),w*Mathf.Lerp(.55f,1,round));
                }
                // Lower half in teal, upper in cream, leaving the doorway open.
                void Skin(float u0,float u1,float v0,float v1,int c,int nu,int nv,float grow=0,Batch b=null) =>
                    Sheet(b??paint,nu,nv,(u,v)=>Body(Mathf.Lerp(u0,u1,u),Mathf.Lerp(v0,v1,v),grow),c,core,false);
                const int teal=0x2f7f7a,cream=0xe0d6bd;
                const float belt=.0265f;
                Skin(0,belt,0,.42f,teal,8,30); Skin(0,belt,.66f,1,teal,8,26); Skin(1-belt,1,0,1,teal,8,60);
                Skin(belt,.2f,0,.42f,cream,16,30); Skin(belt,.2f,.66f,1,cream,16,26); Skin(.2f,1-belt,0,1,cream,36,60);
                Sheet(paint,24,1,(u,v)=>Vector3.Lerp(Body(u,0,0),P(-2.15f,.9f,0),v),cream,P(9,1,0),false); Sheet(paint,24,1,(u,v)=>Vector3.Lerp(Body(u,1,0),P(2.15f,.9f,0),v),cream,P(-9,1,0),false);
                // Windows stand a hair proud of the body, glowing on the camp side.
                foreach (int s in new[]{-1,1})
                    foreach (var (a,w) in new[]{(-1.36f,.72f),(-.6f,.62f),(1.28f,.86f)})
                    {
                        if (s<0 && a>1) continue;
                        Soft(chrome,0xb9bcbd,M(a,1.42f,s*.765f),new Vector3(w+.07f,.49f,.05f),.022f,true);
                        Soft(glass,0x15110e,M(a,1.42f,s*.78f),new Vector3(w,.42f,.05f),.02f,true);
                        if (s>0) { var g=P(a,1.42f,.808f); Put(PrimitiveType.Cube,Paint(0x9c5f2a,true),g.x,g.y,g.z,w-.05f,.36f,.008f,0,0,yaw); }
                    }
                // Interior seen through the door.
                Slab(bark,0x7a5236,M(.17f,.42f,.1f),new Vector3(1.2f,.05f,1.3f)); Slab(bark,0xa0714a,M(.17f,.72f,-.45f),new Vector3(1.15f,.55f,.45f)); Soft(wool,0xa8452f,M(.17f,1.04f,-.45f),new Vector3(1.1f,.14f,.5f),.05f,true);
                Slab(canvas,0xcdb58a,M(.17f,1.35f,-.72f),new Vector3(1.2f,1.1f,.03f));
                foreach (int s in new[]{-1,1}) Slab(bark,0x8a6040,M(.17f+s*.55f,1.1f,-.05f),new Vector3(.03f,1.4f,1.2f));
                Slab(canvas,0xcdb58a,M(.17f,1.82f,.05f),new Vector3(1.2f,.03f,1.3f));
                var bulb=P(.17f,1.72f,.1f); Put(PrimitiveType.Sphere,Paint(0xffcf8c,true),bulb.x,bulb.y,bulb.z,.15f,.07f,.15f); Shine(0xffb35e,P(.17f,1.55f,.12f),1.1f,3); Shine(0xffb35e,P(.17f,1.35f,1.05f),1.9f,6);
                Soft(paint,teal,M(1.0f,.72f,.9f),new Vector3(1.04f,.62f,.05f),.03f,true); Soft(paint,cream,M(1.0f,1.36f,.86f),new Vector3(1.04f,.66f,.05f),.03f,true); Soft(glass,0x15110e,M(1.0f,1.42f,.89f),new Vector3(.8f,.4f,.03f),.02f,true);
                foreach (int s in new[]{-1,1})
                    foreach (float a in new[]{-1.36f,1.36f})
                    {
                        var q=m*Matrix4x4.TRS(new Vector3(a,.33f,s*.72f),Quaternion.Euler(90*s,0,0),Vector3.one);
                        Lathe(rubber,0x141416,q,26,new Vector2[]{new(.32f,-.1f),new(.34f,.07f),new(.3f,.11f),new(.21f,.11f)}); Lathe(paint,0xe0d6bd,q,22,new Vector2[]{new(.21f,.1f),new(.19f,.12f),new(.1f,.12f)}); Lathe(chrome,0xb9bcbd,q,18,new Vector2[]{new(.12f,.12f),new(.1f,.16f),new(0,.18f)});
                    }
                foreach (int s in new[]{-1,1})
                {
                    Soft(chrome,0xb9bcbd,M(s*2.17f,.46f,0),new Vector3(.1f,.14f,1.6f),.04f,true);
                    foreach (int t in new[]{-1,1}) { var lampAt=P(-2.12f,.86f,t*.52f); if (s<0) Lathe(chrome,0xd8d8d4,m*Matrix4x4.TRS(new Vector3(-2.1f,.86f,t*.5f),Quaternion.Euler(0,0,90),Vector3.one),20,new Vector2[]{new(.13f,0),new(.12f,.05f),new(0,.07f)}); }
                }
                // Roof rack, boards and a striped awning strung with bulbs.
                foreach (int s in new[]{-1,1}) Rod(chrome,0xb9bcbd,P(-1.4f,2.08f,s*.5f),P(1.4f,2.08f,s*.5f),.016f);
                for (int i=-2;i<=2;i++) Rod(chrome,0xb9bcbd,P(i*.6f,2.08f,-.55f),P(i*.6f,2.08f,.55f),.014f);
                Soft(paint,0xd9853b,M(-.1f,2.14f,-.2f),new Vector3(2.5f,.06f,.5f),.028f,true); Soft(bark,0x7a5236,M(.9f,2.2f,.3f),new Vector3(.7f,.24f,.42f),.04f,true);
                for (int i=0;i<10;i++)
                {
                    float a=-1.25f+i*.28f; int c=i%2==0?0xd8c9a6:0xc26a35;
                    foreach (bool top in new[]{true,false}) Sheet(canvas,2,12,(u,v)=>P(a+(u-.5f)*.28f,Mathf.Lerp(2.0f,1.86f,v)-.16f*Mathf.Sin(v*Mathf.PI)*.6f-(top?0:.006f),.78f+v*1.75f),c,P(0,top?30:-30,1.6f));
                }
                foreach (float a in new[]{-1.36f,1.38f}) Rod(bark,0x8a6a48,P(a,-.05f,2.52f),P(a,1.88f,2.52f),.018f);
                Bulbs(iron,P(-1.36f,1.84f,2.54f),P(1.38f,1.84f,2.54f),.12f,11,.045f,.09f,4);
                // Rug and a little table under the awning.
                Slab(wool,0x9c3a2e,M(.1f,.045f,1.7f),new Vector3(2.1f,.015f,1.2f));
                Lathe(bark,0x9a6f48,M(-.85f,.0f,1.75f),24,new Vector2[]{new(.05f,0),new(.05f,.5f),new(.3f,.51f),new(.3f,.54f),new(0,.54f)}); Lantern(P(-.85f,.71f,1.75f),.13f,.35f,3.4f,iron);
            }
        }
    }
}
