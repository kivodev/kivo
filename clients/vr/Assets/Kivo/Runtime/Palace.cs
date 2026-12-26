using System.Collections.Generic;
using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        // Art deco: seven telescoping arches step down to the picture, each lit from a hidden cove.
        void Palace()
        {
            const int wine=0x7c2226,gold=0xc4913f,velvet=0x8a1520,shell=0x4a2a1c,rug=0x571318;
            var plaster=Surface(.3f,.3f,pattern:1);
            var smooth=Surface(.28f,.35f);
            var trim=Surface(.15f,.4f,.5f,metal:.8f,rough:2.4f);
            var cloth=Surface(.14f,3.4f,sheen:1.8f,pattern:1,fine:3);
            var wood=Surface(.2f,.9f,.35f,rough:2.2f);
            var carpet=Surface(.2f,.75f,pattern:2);
            var stage=Surface(.1f,.4f,.7f,pattern:4,rough:1);
            var mask=Surface(0,0);

            Stalls(cloth,wood,carpet,velvet,shell,rug,46,30.6f,18,-9.3f,.1f,17.5f,10);
            Balcony(cloth,wood,carpet,smooth,trim,velvet,shell,rug,wine,gold,60,7,17.5f);

            const int bands=7;
            const float depth=4.4f;
            float Wide(int k) => 20.4f-k*.85f;
            float High(int k) => 24.4f-k*.95f;
            Vector3 On(float u,float a,float h,float z)
            {
                float t=Mathf.PI*(1-u),c=Mathf.Cos(t),s=Mathf.Max(0,Mathf.Sin(t));
                return new Vector3(a*Mathf.Sign(c)*Mathf.Pow(Mathf.Abs(c),.56f),-9.5f+h*Mathf.Pow(s,.56f),z);
            }
            var cove=Linear(0xff8a3a,1);
            for (int k=0;k<bands;k++)
            {
                float a=Wide(k),h=High(k),z=-9.4f+k*depth;
                var middle=new Vector3(0,-2,z+depth/2);
                // Light spills back from the cove at the far end of every band.
                Sheet(plaster,96,9,(u,v)=>On(u,a+.12f*v,h+.12f*v,z+v*depth),k%2==0?wine:Shade(wine,.86f),middle,true,
                    (u,v)=>cove*(.95f*Mathf.Exp(-(1-v)*depth*1.25f)+.035f));
                // Slim gold ribs run round each band.
                for (int i=1;i<4;i++)
                {
                    var line=new List<Vector3>();
                    float v=i/4f;
                    for (int j=0;j<=72;j++) line.Add(On(j/72f,a+.12f*v,h+.12f*v,z+v*depth));
                    Moulding(trim,gold,line,Vector3.forward,new Vector2[]{new(.02f,-.05f),new(-.05f,-.03f),new(-.05f,.03f),new(.02f,.05f)},middle,
                        wash:cove*(.9f*Mathf.Exp(-(1-v)*depth*1.25f)+.02f));
                }
                if (k==bands-1) continue;
                float b=Wide(k+1),g=High(k+1),end=z+depth;
                // Stepped riser: three setbacks, each a little brighter toward the cove.
                for (int step=0;step<3;step++)
                {
                    float o=step/3f,q=(step+1)/3f,front=end-step*.17f;
                    float a0=Mathf.Lerp(a+.12f,b,o),a1=Mathf.Lerp(a+.12f,b,q),h0=Mathf.Lerp(h+.12f,g,o),h1=Mathf.Lerp(h+.12f,g,q);
                    Sheet(smooth,96,2,(u,v)=>On(u,Mathf.Lerp(a0,a1,v),Mathf.Lerp(h0,h1,v),front),step==1?0xa06a34:0x8a3a2c,new Vector3(0,-2,-90),true,
                        (u,v)=>cove*(1.7f*Mathf.Exp(-(step+v)*.95f)+.05f));
                    var lip=new List<Vector3>();
                    for (int j=0;j<=96;j++) lip.Add(On(j/96f,a1,h1,front));
                    Moulding(trim,gold,lip,Vector3.back,new Vector2[]{new(.06f,-.02f),new(.05f,.05f),new(-.01f,.07f),new(-.04f,.03f),new(-.04f,step==2?-.36f:-.2f)},new Vector3(0,-2,front),
                        wash:cove*(.16f*Mathf.Exp(-step*.9f)));
                }
                foreach (int s in new[]{-1,1}) Torch(new Vector3(s*(b+.42f),-2.4f+(k<2?1.6f:0),end-.55f));
            }

            // Fan sconces: stacked gilt blades around a bowl of light.
            void Torch(Vector3 p)
            {
                for (int i=-3;i<=3;i++)
                {
                    float height=1.5f-.15f*i*i;
                    Slab(trim,gold,p.x+i*.105f,p.y+height*.5f,p.z+Mathf.Abs(i)*.035f,.075f,height,.05f,roll:-i*3.4f);
                    Put(PrimitiveType.Cube,Paint(0xffa650,true),p.x+i*.105f+.05f,p.y+height*.42f,p.z+.05f+Mathf.Abs(i)*.035f,.028f,height*.72f,.02f,-i*3.4f);
                }
                Lathe(trim,gold,At(p.x,p.y,p.z),20,new Vector2[]{new(0,-.62f),new(.07f,-.5f),new(.09f,-.34f),new(.26f,-.16f),new(.42f,.02f),new(.44f,.1f),new(.38f,.1f)});
                Shine(0xff9a45,p+new Vector3(0,1.1f,-.45f),1.25f,5.2f);
            }

            // Gilded organ pipes either side of the screen, over a dark back wall.
            float back=-9.4f+bands*depth+.02f;
            Slab(mask,0x050405,0,-.4f,23.3f,34,20,.2f);
            foreach (int s in new[]{-1,1})
                for (int i=0;i<8;i++)
                {
                    float x=s*(12.0f+i*.31f),top=5.4f-i*i*.085f+(i%2==0?.4f:0);
                    Lathe(trim,gold,At(x,-8.1f,22.55f),10,new Vector2[]{new(.02f,0),new(.115f,.5f),new(.115f,top+7.6f),new(.13f,top+7.62f),new(.13f,top+7.75f),new(0,top+7.75f)},180,360);
                    Shine(0xff8a3a,new Vector3(x,-7.8f,21.9f),.12f,3.4f);
                }

            Slab(stage,0x2c1710,0,-8.4f,21.2f,31,.6f,4.4f);
            var edge=new[]{new Vector3(-16,-8.1f,19),new Vector3(-8,-8.1f,19),new Vector3(0,-8.1f,19),new Vector3(8,-8.1f,19),new Vector3(16,-8.1f,19)};
            Moulding(trim,gold,edge,Vector3.up,new Vector2[]{new(-.02f,.02f),new(.08f,.03f),new(.1f,-.06f),new(.03f,-.1f)},new Vector3(0,-8,60));
            Moulding(trim,gold,edge,Vector3.up,new Vector2[]{new(.02f,-.3f),new(.08f,-.31f),new(.08f,-.36f),new(.02f,-.37f)},new Vector3(0,-8,60));
            for (int i=-5;i<=5;i++) Shine(0xff8a3a,new Vector3(i*2.7f,-8.2f,18.5f),.16f,2.6f);

            Sheet(smooth,30,16,(u,v)=>new Vector3((u-.5f)*42,Mathf.Lerp(-9.5f,16,v),-9.3f),wine,Vector3.zero);
            for (int i=-1;i<=1;i++) Shine(0xffb880,new Vector3(i*8,-2.7f,2.6f),7,17);
            foreach (int s in new[]{-1,1}) Shine(0xffa868,new Vector3(s*6,7,9),24,24);
            Shine(0xffa868,new Vector3(0,7,-1),5,16);
            for (int s=-1;s<=1;s++) Slab(mask,0x4a3324,s*1.7f,4.2f,-9.2f,.62f,.42f,.12f);
            foreach (int s in new[]{-1,1}) Torch(new Vector3(s*7,2.9f,-8.8f));
            Bake(.36f,new Vector3(.030f,.021f,.022f),new Vector3(.030f,.016f,.013f));
        }
    }
}
