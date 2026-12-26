using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        const int Travertine=0xdccbb0, Linen=0xc7b8a8, Bronze=0x745037;

        void Sofa(float x,float z,float height,float yaw,int sections)
        {
            var facing=Quaternion.Euler(0,yaw,0);
            Vector3 At(float u,float y,float v) => new Vector3(x,height-1.2f,z)+facing*new Vector3(u,y,v);
            float span=sections*.925f;
            Pad(0x372b2b,At(0,.166f,0),new Vector3(span+.24f,.2f,1.04f),.105f,yaw);
            Pad(0x99816f,At(0,.279f,0),new Vector3(span+.37f,.2f,1.15f),.136f,yaw);
            Pad(0xaa917c,At(0,.63f,-.49f),new Vector3(span+.36f,.73f,.2f),.086f,yaw,-10);
            foreach (int side in new[]{-1,1})
                Pad(Linen,At(side*(span/2+.092f),.466f,0),new Vector3(.186f,.42f,1.065f),.09f,yaw);
            for (int i=0;i<sections;i++)
            {
                float u=(i-(sections-1)*.5f)*.925f;
                Pad(Linen,At(u,.46f,.087f),new Vector3(.92f,.21f,.928f),.094f,yaw);
                Pad(0xd3c2ac,At(u,.79f,-.315f),new Vector3(.92f,.566f,.254f),.113f,yaw,-13);
                if (sections>2 && (i==0||i==sections-1))
                    Pad(i==0?0x934328:0x455654,At(u,.786f,-.055f),new Vector3(.525f,.478f,.193f),.093f,yaw+(i==0?22:-22),-21);
            }
        }

        void Hearth(bool winter=false)
        {
            var sky=Own(new Material(Resources.Load<Shader>(winter?"Vista":"Dusk")));
            Put(PrimitiveType.Sphere,sky,0,0,0,200,200,200);
            for (int i=-21;i<=21;i++)
                Box(i%3==0?0x604536:0x725442,i*.32f,-1.255f,.65f,.319f,.11f,10.4f,true);
            Box(0x61524a,-7.65f,-1.34f,.45f,1.9f,.21f,10);
            Box(0x594d46,0,-1.34f,-5.45f,17,.21f,2);
            for (int i=-3;i<=3;i++)
            {
                Box(Iron,-6.72f,1.282f,i*1.6f+.36f,.097f,5.2f,.056f);
                Box(Iron,i*2.2f,1.282f,-4.47f,.062f,5.2f,.092f);
            }
            if (winter) Snowfall();
            else for (int i=0;i<24;i++)
                Box(0x73513a,-6.54f,1.3f,4.99f-i*.095f,.214f,5.2f,.052f,true);
            Box(0x403a39,0,1.3f,5.38f,13.7f,5.3f,.19f);
            for (int i=-4;i<=4;i++)
                Box(0x322f31,i*.81f,1.29f,5.18f,.804f,5.1f,.14f);
            Box(0x533725,6.8f,1.3f,.51f,.13f,5.22f,10.1f,true);
            for (int i=0;i<99;i++)
                Box(i%3==0?Walnut:0x794f34,6.67f,1.31f,-4.42f+i*.099f,.083f,5.06f,.068f,true);
            Box(Travertine,0,3.92f,.49f,13.7f,.2f,10.3f);
            for (int i=0;i<58;i++)
                Box(0x624435,-6.65f+i*.234f,3.73f,.45f,.085f,.165f,10.05f,true);
            var ceiling=new Vector3(0,3.54f,.48f);
            Turn(Paint(0xb8a892),ceiling,new(0,0),new(3.71f,0),new(3.79f,.025f),new(3.83f,.11f));
            Turn(Paint(0xffddac,true),ceiling,new(3.78f,.02f),new(3.83f,.05f));
            Turn(Paint(Bronze),ceiling,new(3.85f,.05f),new(3.85f,.17f),new(0,.17f));

            // A hearth suspended just outside the widest screen.
            var origin=new Vector3(-4.48f,-1.2f,3.45f);
            Turn(Paint(0x2d2523),origin,new(.42f,0),new(.54f,.26f),new(.89f,.38f),new(.91f,.44f),new(.88f,.51f),new(0,.51f));
            Turn(Paint(0xbb532c),origin,new(.9f,1.17f),new(.89f,1.27f),new(.75f,1.36f),new(.49f,1.63f),new(.29f,1.95f),new(.211f,2.23f),new(.2f,5.22f));
            Turn(Paint(0x331c19),origin,new(.88f,1.11f),new(.902f,1.17f));
            Turn(Paint(0xff6a27,true),origin,new(.77f,1.085f),new(.858f,1.12f));
            Post(0x2d1a13,origin.x,-.654f,origin.z,1.5f,.09f);
            var embers=Own(new Material(Resources.Load<Shader>("Embers")));
            for (int i=0;i<5;i++)
            {
                Post(0x3b231a,origin.x,-.595f+i*.027f,origin.z,.123f,1.14f,88,47*i);
                var flame=Dynamic(PrimitiveType.Quad,embers);
                flame.localPosition=origin+new Vector3(0,.819f,0);
                flame.localScale=new Vector3(1.35f-i*.079f,.628f+i*.055f,1);
                flame.localRotation=Quaternion.Euler(0,i*37,0);
            }
            fire=LightAt(0xff7833,origin.x,-.43f,origin.z,3.6f,4.6f);

            // Built-in shelves, downlights and a floating media console.
            Box(0xab774b,5.09f,.76f,5.06f,3.12f,3.88f,.14f,true);
            for (int i=0;i<5;i++)
            {
                float y=-.63f+i*.741f;
                Box(0x57402f,5.1f,y,4.792f,3.17f,.064f,.488f,true);
                Strip(0xffd294,5.1f,y-.04f,4.646f,3.02f,.016f,.016f);
                if (i==4) break;
                int[] cloth={0x29262a,0x483e40,0x926245,0x526064,0xb1a187,0x8d5834};
                for (int j=0;j<14;j++)
                {
                    float x=(i%2==0?3.68f:5.19f)+j*.099f;
                    float h=.287f+R()*.204f;
                    Box(cloth[random.Next(cloth.Length)],x,y+.034f+h/2,4.789f,.096f,h,.282f);
                    Box(Bronze,x,y+.129f,4.643f,.079f,.012f,.008f);
                }
                float center=i%2==0?5.884f:4.332f;
                Turn(Paint(i%2==0?0x46352f:0xede2cd),new Vector3(center,y+.033f,4.783f),
                    new(.09f,0),new(.16f,.175f),new(.152f,.24f),new(.064f,.32f),new(.064f,.45f),new(.042f,.45f));
            }
            for (int i=0;i<9;i++) Box(Walnut,3.62f+i*.36f,3.02f,4.87f,.047f,1.48f,.23f,true);
            Pad(Walnut,new Vector3(0,-1.02f,4.8f),new Vector3(6.53f,.224f,.611f),.079f,wood:true);
            Strip(Amber,0,-1.148f,4.59f,6.23f,.019f,.018f);

            Post(0x938878,0,-1.188f,1.16f,6.75f,.015f);
            Post(0x69605c,0,-1.177f,1.16f,6.56f,.012f);
            Post(0xa69885,0,-1.17f,1.16f,6.49f,.011f);
            Sofa(0,0,0,0,3);
            Sofa(-2.45f,.72f,0,32,1);
            Sofa(2.45f,.72f,0,-32,1);
            Box(Walnut,0,-1.08f,-2.93f,6.48f,.24f,2.67f,true);
            Strip(Amber,0,-1.002f,-1.587f,6.29f,.02f,.021f);
            Sofa(0,-2.28f,.24f,0,5);
            for (int i=0;i<4;i++)
                Sofa(5.55f-Mathf.Abs(i-1.5f)*.281f,-2.15f+i*1.39f,0,-112+i*15,1);
            var table=new Vector3(.16f,-1.153f,2.91f);
            Turn(Paint(0x544239),table,new(.66f,0),new(.619f,.16f),new(.79f,.29f),new(1,.318f));
            Turn(Paint(Travertine),table,new(.98f,.314f),new(1.016f,.354f),new(.99f,.384f),new(0,.384f));
            for (int i=0;i<3;i++) Box(i%2==0?0x835944:0x39434a,-.18f,-.745f+i*.042f,2.92f,.412f,.039f,.292f,yaw:i*9);
            Turn(Paint(0x503e37),new Vector3(.618f,-.768f,3.048f),new(.125f,0),new(.247f,.109f),new(.235f,.12f),new(0,.034f));
            LightAt(0xffce93,5.15f,1.85f,4.32f,2.2f,4.9f);
            LightAt(0xffd8a4,1,2.89f,0,2.6f,7);
            LightAt(0xacc8ff,-4.75f,1.46f,-1.4f,1.81f,6);
        }
    }
}
