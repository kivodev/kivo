using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        const int Walnut=0x966344, Felt=0x292930, Iron=0x191a20, Amber=0xffc077;

        void Theater()
        {
            Box(Felt,0,2,13,21,13,.22f);
            Box(Felt,0,2,-7.6f,21,13,.22f);
            Box(0x19191e,0,8,2,21,.15f,21);
            Box(0x302e32,0,-3.65f,2,21,.14f,21);
            for (int i=-10;i<=10;i++)
            {
                Box(i%2==0?0x25252b:0x303036,i,.82f,-7.4f,.988f,6.9f,.19f);
                Box(Iron,i,5.96f,-7.4f,.988f,3.28f,.19f);
            }
            for (int i=-2;i<=2;i++)
            {
                Box(Iron,0,7.86f,2+i*4,17,.22f,3.95f);
                Strip(0xefad72,0,7.72f,3.98f+i*4,16,.028f,.029f);
            }
            Box(Iron,0,-3.28f,11,18,.6f,3.6f);
            Strip(Amber,0,-3.25f,9.18f,17,.028f,.02f);
            foreach (int s in new[]{-1,1})
            {
                Box(0x352421,10.13f*s,2,2,.14f,12.1f,21);
                for (int i=0;i<205;i++)
                {
                    float z=-7.54f+i*.1f;
                    int shade=i%4==0?0x805236:i%3==0?0xb2784c:Walnut;
                    Box(shade,10*s,2,z,.117f,12,.075f,true);
                    Box(shade,9.21f*s,7.82f,z,1.58f,.19f,.075f,true);
                }
                Strip(Amber,s*9.91f,7.61f,2,.045f,.046f,20);
                for (int i=-2;i<=3;i++)
                {
                    float z=i*3.24f, y=1.7f-i*Rise*2;
                    Pad(Iron,new Vector3(9.79f*s,y,z),new Vector3(.29f,.47f,1.06f),.08f);
                    foreach (int sign in new[]{-1,1})
                        Strip(Amber,9.8f*s,y+.237f*sign,z,.135f,.016f,.8f);
                }
                for (int i=0;i<12;i++)
                    Box(0x343039,s*(8.1f+i*.18f),2,12.53f,.14f,12,.4f);
            }
            for (int row=-4;row<=4;row++)
            {
                float floor=-1.2f-row*Rise,z=row*RowPitch;
                Box(0x353039,0,floor-2.5f,z,19.65f,5,RowPitch);
                foreach (int s in new[]{-1,1})
                {
                    for (int j=0;j<3;j++)
                    {
                        float step=floor+Rise*(1-j)/3;
                        float depth=z+(j-1)*RowPitch/3;
                        Box(0x51413c,5.25f*s,step-.12f,depth,1.42f,.24f,.54f);
                        Strip(Amber,5.25f*s,step-.035f,depth+.275f,1.22f,.023f,.015f);
                    }
                    // Guard rails run alongside the outside banks.
                    Post(Iron,6*s,floor+.34f,z-.65f,.048f,.68f);
                    Put(PrimitiveType.Cylinder,Paint(Iron),6*s,floor+.48f,z,.052f,1.693f,.052f,0,107);
                }
                for (int i=-8;i<=8;i++)
                {
                    if (Mathf.Abs(i)==5) continue;
                    float x=i*SeatPitch;
                    int cloth=(i+row)%2==0?0x53535a:0x504f56;
                    Box(Iron,x,floor+.23f,z,.82f,.39f,.78f);
                    Pad(cloth,new Vector3(x,floor+.44f,z+.06f),new Vector3(.883f,.205f,.88f),.119f);
                    Pad(0x292931,new Vector3(x,floor+.72f,z-.385f),new Vector3(.921f,.82f,.19f),.079f,0,-11);
                    Pad(cloth,new Vector3(x,floor+.687f,z-.226f),new Vector3(.85f,.275f,.18f),.088f,0,-11);
                    Pad(cloth,new Vector3(x,floor+.974f,z-.281f),new Vector3(.85f,.325f,.183f),.082f,0,-11);
                    Pad(Iron,new Vector3(x+.519f,floor+.41f,z),new Vector3(.16f,.512f,.84f),.064f);
                    Pad(0x38373e,new Vector3(x+.519f,floor+.692f,z),new Vector3(.161f,.09f,.846f),.065f);
                }
            }
        }
    }
}
