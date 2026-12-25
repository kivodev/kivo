using UnityEngine;
using UnityEngine.Rendering;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        void Moon()
        {
            var sun = LightAt(0xfff5e1,0,0,0,1.36f,100);
            sun.type=LightType.Directional;
            sun.transform.localRotation=Quaternion.Euler(21,-62,0);
            sun.shadows=LightShadows.Soft;

            const int edge=221;
            var vertices=new Vector3[edge*edge];
            var triangles=new int[6*(edge-1)*(edge-1)];
            int index=0;
            for (int i=0;i<edge;i++)
                for (int j=0;j<edge;j++)
                {
                    int a=i*edge+j;
                    float x=(i-edge/2)*.69f,z=(j-edge/2)*.69f;
                    float distance=new Vector2(x,z).magnitude;
                    float crater=new Vector2(x+9,z-8).magnitude;
                    float ridge=Mathf.PerlinNoise(x*.088f+31,z*.084f+17)*7+R()*.83f;
                    float height=-1.4f+ridge*Mathf.SmoothStep(0,1,(distance-7)/30)+.085f*R()
                        +.7f*Mathf.Exp(-Mathf.Pow(crater-4,2))-.72f*Mathf.Exp(-crater*crater/12);
                    vertices[a]=new Vector3(x,height,z);
                    if (j==0 || i==0) continue;
                    triangles[index++]=a-edge-1; triangles[index++]=a-edge; triangles[index++]=a;
                    triangles[index++]=a; triangles[index++]=a-1; triangles[index++]=a-edge-1;
                }
            var ground=Own(new Mesh {vertices=vertices,triangles=triangles});
            ground.RecalculateNormals();
            Draw(ground,Paint(0x858492));
            for (int i=0;i<450;i++)
            {
                float x=R()*30-15,z=R()*30-15,size=.04f+Mathf.Pow(R(),5)*.61f;
                if (x*x+z*z<1.6f) continue;
                Put(PrimitiveType.Cube,Paint(i%2==0?0x75737d:0x96959c),x,-1.36f,z,size,size*.75f,size*1.24f,46*R(),48*R(),170*R());
            }
            for (int i=0;i<3200;i++)
            {
                float azimuth=R()*Mathf.PI*2,y=R(),r=Mathf.Sqrt(1-y*y);
                float s=.047f+Mathf.Pow(R(),7)*.16f;
                Strip(i%3==0?0xa3c5ff:0xfff8e9,100*r*Mathf.Sin(azimuth),100*y,100*r*Mathf.Cos(azimuth),s,s,s);
            }
            var globe=Own(new Texture2D(1024,512,TextureFormat.RGB24,true));
            var pixels=new Color32[globe.width*globe.height];
            for (int y=0;y<globe.height;y++)
                for (int x=0;x<globe.width;x++)
                {
                    float u=x/1024f,v=y/512f;
                    float land=0;
                    for (int octave=1;octave<=32;octave*=2)
                        land+=(Mathf.PerlinNoise(u*14*octave,v*7*octave)-.5f)/octave;
                    float cloud=Mathf.PerlinNoise(u*40,v*58+land*2)+.24f*Mathf.PerlinNoise(u*183,v*152);
                    var c=land>.083f?Color.Lerp(Hex(0x427259),Hex(0xd3b18c),land*2):Hex(0x175ca5);
                    pixels[x+1024*y]=Color.Lerp(c,Color.white,(cloud-.48f)*2.4f+Mathf.Pow(Mathf.Abs(2*v-1),9));
                }
            globe.SetPixels32(pixels);
            globe.Apply(true,true);
            var earth=Own(new Material(Resources.Load<Shader>("Globe")) {mainTexture=globe});
            Put(PrimitiveType.Sphere,earth,22,14,29,12,12,12,-18,0,46);
        }
    }
}
