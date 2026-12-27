using System;
using System.Threading.Tasks;
using UnityEngine;
using UnityEngine.Rendering;

namespace Kivo.VR
{
    // Rooms that stay out of the film's way: dark and even around the picture, with
    // one thing worth finding when you look away from it.
    internal sealed partial class Rooms
    {
        void Vista(float kind,float water=-1.6f,float aurora=0) =>
            Dome("Vista",m=>{ m.SetFloat("_Kind",kind); m.SetFloat("_Water",water); m.SetFloat("_Aurora",aurora); });
        float Curtains => Pick("aurora") switch { 1=>.32f,2=>0,_=>1 };

        // Snow outside the apartment's glass, which now runs on behind the hearth.
        void Snowfall()
        {
            foreach (float z in new[]{3.96f,5.2f}) Box(Iron,-6.72f,1.282f,z,.097f,5.2f,.056f);
            Pad(0xb9c6d8,new Vector3(-7.72f,-1.17f,.45f),new Vector3(1.86f,.26f,10.1f),.12f);
            Pad(0xb9c6d8,new Vector3(0,-1.17f,-5.5f),new Vector3(17,.26f,1.9f),.12f);
            var flake=new Color(.34f,.39f,.47f);
            Drift(new Vector3(-15,-2.4f,-7),new Vector3(7.6f,7.4f,16),1100,.034f,flake,new Vector2(.05f,-.36f),.10f,false);
            Drift(new Vector3(-9,-2.4f,-13),new Vector3(17,7.4f,6.6f),760,.034f,flake,new Vector2(.05f,-.36f),.10f,false);
        }

        // Your planet with rings, and one small moon. The planet's night side faces the picture.
        // A distant world drawn on a card: turn and height in degrees, radius in degrees,
        // roll of the axis, outer edge of the rings in planet radii or 0, colours, sunlight.
        void Globe(float turn,float rise,float radius,float roll,float ring,Color dark,Color pale,Vector3 sun,bool dusk=false)
        {
            const float far=148;
            var m=Own(new Material(Resources.Load<Shader>("Ringed")));
            float reach=Mathf.Max(1.08f,ring+.04f);
            m.SetColor("_Dark",dark); m.SetColor("_Pale",pale);
            m.SetVector("_Sun",sun.normalized);
            m.SetVector("_Ring",new Vector4(ring,reach,dusk?1:0,0));
            var card=Dynamic(PrimitiveType.Quad,m);
            var toward=Quaternion.Euler(-rise,turn,0);
            card.localPosition=toward*Vector3.forward*far;
            card.localRotation=toward*Quaternion.Euler(0,0,roll);
            card.localScale=Vector3.one*(2*reach*far*Mathf.Tan(radius*Mathf.Deg2Rad));
        }

        void OpenOrbit()
        {
            Vista(3);
            Globe(97,-5,18.5f,-17,2.05f,new Color(.32f,.091f,.045f),new Color(.99f,.82f,.54f),new Vector3(.68f,.57f,.22f));
            Globe(141,17,2.6f,10,0,new Color(.10f,.26f,.34f),new Color(.52f,.74f,.80f),new Vector3(-.70f,.45f,.40f));
        }

        void StillLake()
        {
            const float floor=-1.2f,water=-1.62f;
            Vista(1,water,Curtains);
            var mirror=Own(new Material(Resources.Load<Shader>("Water")));
            mirror.SetFloat("_Blur",2.6f);
            var lake=Dynamic(PrimitiveType.Quad,mirror);
            lake.GetComponent<MeshFilter>().sharedMesh=Own(new Mesh{vertices=new Vector3[]{new(-145,water,-145),new(-145,water,145),new(145,water,145),new(145,water,-145)},
                triangles=new[]{0,1,2,0,2,3},bounds=new Bounds(Vector3.zero,Vector3.one*290)});
            var wood=Surface(.25f,1.1f,.06f,pattern:4,rough:3);
            var iron=Surface(.1f,.6f,.2f,metal:.4f,rough:2.5f);
            Boards(wood,new[]{0x5c5147,0x554b42,0x62574c,0x4f463e},new Vector3(-1.9f,floor,-12),new Vector3(3.8f,0,0),new Vector3(0,0,14.1f),76,new Vector3(0,9,0),10);
            foreach (int s in new[]{-1,1}) Beam(wood,0x3a332d,new Vector3(s*1.86f,floor-.12f,-12),new Vector3(s*1.86f,floor-.12f,2.1f),Vector3.up,.09f,.2f,20);
            Beam(wood,0x3a332d,new Vector3(-1.9f,floor-.12f,2.1f),new Vector3(1.9f,floor-.12f,2.1f),Vector3.up,.09f,.2f,12);
            // Lanterns lead back to the shore, all behind the seat.
            for (int i=0;i<4;i++) Lantern(new Vector3(i%2==0?-1.5f:1.5f,floor+.18f,-3.4f-i*2.1f),.17f,.5f,5,iron);
            Bake(.3f,new Vector3(.030f,.042f,.060f),new Vector3(.006f,.008f,.012f));
        }

        void LongShadow()
        {
            Vista(3);
            Globe(76,25,3.6f,-24,2.1f,new Color(.06f,.20f,.30f),new Color(.50f,.80f,.82f),new Vector3(-.80f,.30f,.35f));
            float Height(float x,float z)
            {
                float r=Mathf.Sqrt(x*x+z*z),near=Mathf.SmoothStep(0,1,(r-3)/16);
                float P(float f,float o) => Mathf.PerlinNoise(x*f+o,z*f+o*1.7f)-.5f;
                float y=-1.2f+near*(1.5f*P(.043f,20)+.42f*P(.15f,41));
                y+=Basin(x-8.5f,z-10,4.2f)*.75f+Basin(x+7.5f,z-6.5f,2.3f)*.7f+Basin(x-5.2f,z-3.4f,.95f)*.6f+Basin(x-21,z-25,9)*.7f
                  +Basin(x-17,z+3,5.5f)*.75f+Basin(x+4,z-24,6.5f)*.6f+Basin(x+6,z+8,3.6f)*.7f+Basin(x-9,z+9,2.8f)*.7f+Basin(x-34,z-6,11)*.7f;
                // A long ridge on the left keeps the sun off the seat and the picture.
                y+=7.2f*Mathf.SmoothStep(0,1,(-x-17)/24)*(.78f+.7f*Mathf.PerlinNoise(z*.027f+9,4));
                float ahead=r<1?0:z/r,rise=Mathf.SmoothStep(0,1,(r-46)/80)*Mathf.Lerp(1,.05f,Mathf.SmoothStep(0,1,(ahead-.22f)/.42f));
                return y+rise*(4+26*Mathf.PerlinNoise(x*.017f+50,z*.017f+31)+11*Mathf.PerlinNoise(x*.045f+7,z*.045f+70)+3.5f*Mathf.PerlinNoise(x*.12f+3,z*.12f+9));
            }
            Expanse(Height,new Vector3(-.970f,.165f,-.18f),m=>
            {
                m.SetVector("_Tone",new Vector4(.36f,.345f,.33f));
                m.SetVector("_Sun",new Vector4(1.34f,1.00f,.70f));
                m.SetVector("_Sky",new Vector4(.012f,.014f,.020f));
                m.SetVector("_Fill",new Vector4(.070f,.110f,.215f));
            });
        }

        void Dunes()
        {
            bool night=Pick("time")==1;
            if (night) Dome("Night");
            else Vista(2);
            Globe(100,19,1.7f,0,0,new Color(.62f,.56f,.50f),new Color(.95f,.88f,.78f),new Vector3(-.62f,-.42f,-.52f),true);
            float Height(float x,float z)
            {
                float r=Mathf.Sqrt(x*x+z*z);
                float t=(x*.30f+z*.95f+30*Mathf.PerlinNoise(x*.016f+5,z*.013f+8)+7*Mathf.PerlinNoise(x*.05f+15,z*.03f+2))/37+.18f;
                float f=t-Mathf.Floor(t);
                // A long windward slope, a crisp crest and a short slip face.
                float up=Mathf.Pow(f/.70f,1.55f),down=Mathf.Pow((1-f)/.30f,1.45f),soft=Mathf.Clamp(.05f+r*.0034f,.05f,.42f);
                float meet=Mathf.Clamp01(.5f+.5f*(down-up)/soft);
                float shape=Mathf.Lerp(down,up,meet)-soft*meet*(1-meet);
                float tall=7.5f*(.18f+1.15f*Mathf.PerlinNoise(x*.019f+11,z*.015f+27));
                float sweep=.9f*(Mathf.PerlinNoise(x*.03f+60,z*.03f+44)-.5f);
                return -1.2f+Mathf.SmoothStep(0,1,(r-5)/30)*(shape*tall+sweep-1.1f)+.10f*(Mathf.PerlinNoise(x*.21f+3,z*.21f+3)-.5f);
            }
            Expanse(Height,new Vector3(.93f,.135f,.20f),m=>
            {
                m.SetVector("_Tone",new Vector4(.52f,.335f,.225f));
                m.SetVector("_Sun",new Vector4(1.25f,.52f,.26f));
                m.SetVector("_Sky",new Vector4(.044f,.040f,.078f));
                m.SetVector("_Fill",new Vector4(.030f,.022f,.062f));
                m.SetVector("_Haze",new Vector4(.070f,.034f,.050f,.0075f));
                m.SetFloat("_Sand",1);
                if (!night) return;
                m.SetVector("_Sun",new Vector4(.25f,.33f,.52f));
                m.SetVector("_Sky",new Vector4(.020f,.027f,.050f));
                m.SetVector("_Fill",new Vector4(.012f,.016f,.034f));
                m.SetVector("_Haze",new Vector4(.012f,.016f,.032f,.0075f));
            });
        }

        // Rings of open ground out to the horizon, with soft-edged shadows cast along one low sun.
        void Expanse(Func<float,float,float> height,Vector3 toward,Action<Material> look)
        {
            const int around=360,rings=190,side=280;
            const float edge=146,close=24;
            toward.Normalize();
            // Heights on a coarse grid for the distance and a fine one near the seat.
            float[] Grid(float reach)
            {
                var g=new float[side*side];
                for (int j=0;j<side;j++) for (int i=0;i<side;i++)
                    g[j*side+i]=height((i/(side-1f)*2-1)*reach,(j/(side-1f)*2-1)*reach);
                return g;
            }
            float[] wide=Grid(edge),fine=Grid(close);
            float Sample(float x,float z)
            {
                bool near=Mathf.Abs(x)<close-.2f && Mathf.Abs(z)<close-.2f;
                var g=near?fine:wide; float reach=near?close:edge;
                float u=(x/reach+1)*.5f*(side-1),v=(z/reach+1)*.5f*(side-1);
                if (u<0 || v<0 || u>=side-1 || v>=side-1) return -99;
                int i=(int)u,j=(int)v; u-=i; v-=j; int k=j*side+i;
                return Mathf.Lerp(Mathf.Lerp(g[k],g[k+1],u),Mathf.Lerp(g[k+side],g[k+side+1],u),v);
            }
            int count=(rings+1)*(around+1);
            var at=new Vector3[count]; var normal=new Vector3[count]; var uv=new Vector2[count];
            for (int j=0;j<=rings;j++)
                for (int i=0;i<=around;i++)
                {
                    float a=(i%around)*2*Mathf.PI/around,r=edge*Mathf.Pow(j/(float)rings,2.15f),x=Mathf.Sin(a)*r,z=Mathf.Cos(a)*r;
                    float y=height(x,z),e=.05f+.008f*r;
                    int k=j*(around+1)+i;
                    at[k]=new Vector3(x,y,z);
                    normal[k]=new Vector3(height(x-e,z)-height(x+e,z),2*e,height(x,z-e)-height(x,z+e)).normalized;
                }
            float flat=new Vector2(toward.x,toward.z).magnitude,climb=toward.y/flat,dx=toward.x/flat,dz=toward.z/flat;
            Parallel.For(0,count,k=>
            {
                var p=at[k];
                float lit=1;
                for (float t=.35f;t<150 && lit>0;t*=1.09f)
                    lit=Mathf.Min(lit,.5f+(p.y+.03f+t*climb-Sample(p.x+dx*t,p.z+dz*t))/(.05f+t*.030f));
                uv[k]=new Vector2(Mathf.Clamp01(lit),0);
            });
            var faces=new int[rings*around*6];
            for (int j=0,n=0;j<rings;j++)
                for (int i=0;i<around;i++)
                {
                    int k=j*(around+1)+i;
                    faces[n++]=k; faces[n++]=k+around+1; faces[n++]=k+around+2;
                    faces[n++]=k; faces[n++]=k+around+2; faces[n++]=k+1;
                }
            var ground=Own(new Material(Resources.Load<Shader>("Expanse")));
            ground.SetVector("_Toward",toward);
            look(ground);
            Draw(Own(new Mesh{indexFormat=IndexFormat.UInt32,vertices=at,normals=normal,uv=uv,triangles=faces}),ground);
        }
    }
}
