using System.Collections.Generic;
using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        const float SteepPitch=1.24f,SteepRise=.6f;

        // One enormous curved picture in a graphite room. Rippled fins catch whatever the film throws at them.
        void GiantHall()
        {
            const int graphite=0x4a4d55,leather=0x3d4048,ice=0xa9ccff;
            var fins=Surface(.12f,8.5f);
            fins.Open=true;
            var matte=Surface(.18f,.35f);
            var cloth=Surface(.12f,4.6f,.10f,1.1f,pattern:1,rough:3,fine:2);
            var body=Surface(.1f,.9f,.25f,rough:2.6f);
            var carpet=Surface(.3f,.7f);
            var gloss=Surface(.05f,.35f,.8f,rough:.8f);
            var mask=Surface(0,0);
            const float side=17.4f,roof=12.2f,front=16.6f,rear=-12.2f;

            Slab(mask,0x040405,0,2.4f,18.6f,40,22,.2f);
            Slab(gloss,0x101116,0,-7.35f,13.6f,34.8f,.3f,9);

            // Each fin is a tall blade whose depth follows two crossing waves.
            const float step=.36f;
            foreach (int s in new[]{-1,1})
            {
                Slab(matte,0x15161a,s*(side+.75f),2,2.2f,.2f,21,30);
                int n=0;
                for (float z=rear+.2f;z<front;z+=step,n++)
                {
                    float at=z;
                    float Depth(float y) => .14f+.62f*Mathf.Pow(.5f+.5f*Mathf.Sin(at*.46f+1.25f*Mathf.Sin(y*.33f+at*.11f)+y*.17f),1.6f);
                    Vector3 Wash(float y)
                    {
                        // Cool grazing light from the floor, plus a halo by each portal.
                        float portal=Mathf.Abs(Mathf.Repeat(at+12.1f+2.9f,5.8f)-2.9f);
                        return Linear(ice,.62f*Mathf.Exp(-(y+7.6f)*.30f)+.95f*Mathf.Exp(-portal*1.9f)+.03f);
                    }
                    Sheet(fins,1,22,(u,v)=>{float y=Mathf.Lerp(-8,roof,v); return new Vector3(s*(side+.62f-Depth(y)),y,at+(u-.5f)*.16f);},graphite,Vector3.zero,true,(u,v)=>Wash(Mathf.Lerp(-8,roof,v)));
                    foreach (int e in new[]{-1,1})
                        Sheet(fins,1,22,(u,v)=>{float y=Mathf.Lerp(-8,roof,v); return new Vector3(s*(side+.65f-Depth(y)*u),y,at+e*.08f);},Shade(graphite,.72f),new Vector3(s*side,0,at+e*40),true,(u,v)=>Wash(Mathf.Lerp(-8,roof,v))*(.25f+.6f*u));
                }
            }
            // Ceiling baffles repeat the ripple overhead.
            Slab(matte,0x101115,0,roof+1.1f,2.2f,37,.2f,30);
            for (float z=rear+.4f;z<front;z+=.72f)
            {
                float at=z;
                Sheet(matte,24,1,(u,v)=>{float x=(u*2-1)*side; return new Vector3(x,roof-.3f+.34f*Mathf.Sin(x*.32f+at*.4f),at+(v-.5f)*.3f);},0x24262c,Vector3.zero);
                Sheet(matte,24,1,(u,v)=>{float x=(u*2-1)*side; return new Vector3(x,roof-.3f+.34f*Mathf.Sin(x*.32f+at*.4f)+v*.8f,at-.15f);},0x191a1f,new Vector3(0,roof,-60));
            }
            // Hairline portals of light draw the eye down to the screen.
            for (int k=0;k<5;k++)
            {
                float z=-12.1f+5.8f*k+2.9f-2.9f;
                if (z<rear+.3f) continue;
                foreach (int s in new[]{-1,1}) Put(PrimitiveType.Cube,Paint(ice,true),s*(side-.18f),2.1f,z+step*.5f,.014f,20.2f,.022f);
                Put(PrimitiveType.Cube,Paint(ice,true),0,roof-.62f,z+step*.5f,side*2-.36f,.014f,.022f);
                for (int i=-3;i<=3;i++) Shine(ice,new Vector3(i*5,roof-1.2f,z),1.6f,9);
            }

            for (int row=-8;row<=8;row++)
            {
                float y=-1.2f-row*SteepRise,z=row*SteepPitch;
                Slab(carpet,0x24262d,0,y-2.5f,z,side*2+.4f,5,SteepPitch);
                Row(cloth,body,row==0?leather:Shade(leather,.95f+.05f*(row&1)),0x141519,400,400-z,y,16.6f,new[]{-7.4f,7.4f},.8f,true);
                foreach (int s in new[]{-1,1})
                {
                    // Half steps with an ice-blue nosing.
                    Slab(carpet,0x24262d,s*7.4f,y+SteepRise*.25f,z-SteepPitch*.36f,1.3f,SteepRise*.5f,SteepPitch*.28f);
                    foreach (float o in new[]{0f,.5f})
                    {
                        var p=new Vector3(s*7.4f,y+SteepRise*o+.004f-(o==0?0:.004f),z+SteepPitch*(o==0?.49f:-.215f));
                        Put(PrimitiveType.Cube,Paint(ice,true),p.x,p.y-.012f,p.z+.012f,1.24f,.014f,.012f);
                        Shine(ice,p+new Vector3(0,.05f,.12f),.045f,1.5f);
                    }
                }
            }
            Slab(matte,0x24262c,0,2,rear-.1f,36,22,.2f);
            Slab(mask,0x3a4350,0,7.2f,rear+.05f,1.5f,.5f,.1f);
            Bake(.36f,new Vector3(.075f,.088f,.12f),new Vector3(.02f,.023f,.03f));
        }

        // A gently wrapped picture, in the same unit space as the flat quad.
        Mesh Curve(float bend)
        {
            const int n=40;
            var at=new Vector3[(n+1)*2]; var uv=new Vector2[at.Length]; var faces=new List<int>();
            for (int i=0;i<=n;i++)
            {
                float u=i/(float)n;
                for (int j=0;j<2;j++)
                {
                    at[i*2+j]=new Vector3(u-.5f,j-.5f,-bend*(u-.5f)*(u-.5f)*4);
                    uv[i*2+j]=new Vector2(u,j);
                }
                if (i<n) faces.AddRange(new[]{i*2,i*2+1,i*2+3,i*2,i*2+3,i*2+2});
            }
            return Own(new Mesh{vertices=at,uv=uv,triangles=faces.ToArray()});
        }
    }
}
