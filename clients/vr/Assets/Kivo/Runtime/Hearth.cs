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

        void SideTable(float x,float floor,float z)
        {
            var foot=new Vector3(x,floor,z);
            Turn(Paint(0x503e37),foot,new(.19f,0),new(.19f,.018f),new(.03f,.03f),new(.026f,.47f),new(.2f,.485f));
            Turn(Paint(Walnut,wood:true),foot,new(.235f,.485f),new(.25f,.5f),new(.245f,.52f),new(0,.522f));
        }

        void Lampshade(Vector3 at,float low,float high,float tall)
        {
            Turn(Paint(0xf0bd7c,true),at,new(low,0),new(high,tall));
            Turn(Paint(0xffddac,true),at,new(0,.012f),new(low-.006f,.012f));
            Turn(Paint(0xffddac,true),at,new(high-.006f,tall-.012f),new(0,tall-.012f));
        }

        // Down the right-hand wall: a reading lamp, a sideboard with a painting over it, and the way in.
        void LongWall()
        {
            var lamp=new Vector3(6.08f,-1.2f,3.62f);
            Turn(Paint(Iron),lamp,new(.17f,0),new(.17f,.02f),new(.018f,.034f),new(.016f,1.5f),new(0,1.5f));
            Lampshade(lamp+Vector3.up*1.38f,.235f,.165f,.29f);

            const float z=-.62f,top=-.45f;
            Box(0x2d1a13,6.4f,-1.13f,z,.36f,.14f,2.68f);
            Pad(Walnut,new Vector3(6.37f,-.765f,z),new Vector3(.5f,.59f,2.92f),.03f,wood:true);
            Pad(0x794f34,new Vector3(6.365f,-.462f,z),new Vector3(.53f,.034f,2.98f),.014f,wood:true);
            for (int i=0;i<4;i++)
            {
                float at=z+(i-1.5f)*.71f;
                Box(0x794f34,6.112f,-.77f,at,.02f,.52f,.694f,true);
                Box(Bronze,6.094f,-.6f,at+(i%2==0?.29f:-.29f),.016f,.17f,.014f);
            }
            var light=new Vector3(6.38f,top,.52f);
            Turn(Paint(0x455654),light,new(.075f,0),new(.125f,.07f),new(.13f,.13f),new(.07f,.23f),new(.02f,.27f),new(.015f,.34f));
            Lampshade(light+Vector3.up*.31f,.19f,.135f,.235f);
            Box(0x533725,6.36f,top+.055f,-1.38f,.37f,.09f,.46f,true);
            var deck=new Vector3(6.34f,top+.1f,-1.42f);
            Turn(Paint(0x29262a),deck,new(.158f,0),new(.158f,.014f),new(.055f,.016f));
            Turn(Paint(0xbb532c),deck,new(.055f,.0165f),new(0,.0165f));
            Box(0xa69885,6.32f,top+.13f,-1.225f,.2f,.009f,.011f,yaw:24);
            int[] cloth={0x8d5834,0xb1a187,0x526064,0x483e40,0x926245};
            for (int i=0;i<5;i++) Box(cloth[i],6.42f,top+.13f+(i%3)*.012f,-.12f-i*.047f,.2f,.26f+(i%3)*.024f,.042f);
            Turn(Paint(0xede2cd),new Vector3(6.4f,top,-.62f),new(.06f,0),new(.115f,.09f),new(.1f,.16f),new(.045f,.2f),new(.055f,.225f),new(.04f,.225f));

            // A low sun over water, in the colours of the cushions.
            Box(0x2d2523,6.6f,.72f,z,.07f,1.3f,2.1f);
            Box(0xd3c2ac,6.558f,.72f,z,.02f,1.2f,2f);
            Put(PrimitiveType.Cylinder,Paint(0x934328),6.548f,.79f,z+.34f,.52f,.012f,.52f,90);
            Box(0xab774b,6.542f,.42f,z,.012f,.6f,2f,true);
            Box(0x455654,6.535f,.32f,z,.012f,.4f,2f);
            Box(0x39434a,6.528f,.2f,z,.012f,.16f,2f);

            // Front door, with a mat and hooks beside it.
            const float door=-3.3f;
            Box(0xab774b,6.7f,-.12f,door,.05f,2.16f,1,true);
            for (int i=-2;i<=2;i++) Box(0x533725,6.672f,-.12f,door+i*.2f,.012f,2.14f,.01f,true);
            foreach (int s in new[]{-1,1}) Box(0x533725,6.62f,-.09f,door+s*.54f,.17f,2.22f,.075f,true);
            Box(0x533725,6.62f,1,door,.17f,.075f,1.155f,true);
            Box(0xa69885,6.62f,-.15f,door+.38f,.028f,.62f,.028f);
            foreach (int s in new[]{-1,1}) Box(0xa69885,6.65f,-.15f+s*.25f,door+.38f,.07f,.022f,.022f);
            Pad(0x372b2b,new Vector3(6,-1.19f,door),new Vector3(.62f,.022f,1),.03f);
            Pad(0xab774b,new Vector3(6.6f,.48f,-2.43f),new Vector3(.045f,.1f,.42f),.02f,wood:true);
            for (int i=-1;i<=1;i++)
            {
                Box(Iron,6.54f,.46f,-2.43f+i*.13f,.09f,.024f,.024f);
                Box(Iron,6.5f,.48f,-2.43f+i*.13f,.018f,.05f,.024f);
            }
        }

        void Hearth()
        {
            bool lit=Pick("fire")==0,winter=Pick("time")==2;
            if (Pick("time")==1) Dome("Night");
            else Put(PrimitiveType.Sphere,Own(new Material(Resources.Load<Shader>(winter?"Vista":"Dusk"))),0,0,0,200,200,200);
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
            {
                float z=-4.42f+i*.099f;
                bool door=z>-3.86f && z<-2.74f;
                Box(i%3==0?Walnut:0x794f34,6.67f,door?2.42f:1.31f,z,.083f,door?2.84f:5.06f,.068f,true);
            }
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
            if (lit) Turn(Paint(0xff6a27,true),origin,new(.77f,1.085f),new(.858f,1.12f));
            Post(0x2d1a13,origin.x,-.654f,origin.z,1.5f,.09f);
            var embers=Own(new Material(Resources.Load<Shader>("Embers")));
            for (int i=0;i<5;i++)
            {
                Post(0x3b231a,origin.x,-.595f+i*.027f,origin.z,.123f,1.14f,88,47*i);
                if (!lit) continue;
                var flame=Dynamic(PrimitiveType.Quad,embers);
                flame.localPosition=origin+new Vector3(0,.819f,0);
                flame.localScale=new Vector3(1.35f-i*.079f,.628f+i*.055f,1);
                flame.localRotation=Quaternion.Euler(0,i*37,0);
            }
            if (lit) fire=LightAt(0xff7833,origin.x,-.43f,origin.z,3.6f,4.6f);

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
            Sofa(0,-2.28f,.24f,0,3);
            SideTable(2.2f,-.96f,-2.36f);
            Sofa(5.45f,2.72f,0,-78,1);
            SideTable(5.72f,-1.2f,1.74f);
            LongWall();
            var table=new Vector3(.16f,-1.153f,2.91f);
            Turn(Paint(0x544239),table,new(.66f,0),new(.619f,.16f),new(.79f,.29f),new(1,.318f));
            Turn(Paint(Travertine),table,new(.98f,.314f),new(1.016f,.354f),new(.99f,.384f),new(0,.384f));
            for (int i=0;i<3;i++) Box(i%2==0?0x835944:0x39434a,-.18f,-.745f+i*.042f,2.92f,.412f,.039f,.292f,yaw:i*9);
            Turn(Paint(0x503e37),new Vector3(.618f,-.768f,3.048f),new(.125f,0),new(.247f,.109f),new(.235f,.12f),new(0,.034f));
            LightAt(0xffce93,5.15f,1.85f,4.32f,2.2f,4.9f);
            LightAt(0xffd8a4,1,2.89f,0,2.6f,7);
            LightAt(0xffb872,5.3f,.7f,-1.3f,1.9f,5.2f);
            LightAt(0xacc8ff,-4.75f,1.46f,-1.4f,1.81f,6);
        }
    }
}
