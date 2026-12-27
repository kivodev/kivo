using System.Collections.Generic;
using UnityEngine;
using UnityEngine.Rendering;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        static float Basin(float x,float z,float radius)
        {
            float r=Mathf.Sqrt(x*x+z*z)/radius;
            if (r>1.85f) return 0;
            float rim=r-1;
            return radius*(.095f*Mathf.Exp(-rim*rim*29)-.26f*Mathf.Max(0,1-r*r));
        }

        // One on the ground between the seats and the picture, fading to zero around it.
        static float Stage(float x,float z) => (1-Mathf.SmoothStep(0,1,(Mathf.Abs(x)-5.5f)/2.2f))
            *(1-Mathf.SmoothStep(0,1,(z-6.5f)/2.2f))*Mathf.SmoothStep(0,1,(z+2)/2);

        static float LunarHeight(float x,float z)
        {
            float r=Mathf.Sqrt(x*x+z*z);
            float flats=Mathf.SmoothStep(0,1,(r-3)/9);
            float hills=Mathf.SmoothStep(0,1,(r-19)/62);
            float n=Mathf.PerlinNoise(12+x*.034f,21+z*.034f);
            float detail=Mathf.PerlinNoise(22+x*.31f,33+z*.31f);
            float h=-1.34f+.12f*(detail-.5f)+.05f*Mathf.PerlinNoise(x*2+31,z*2+49);
            h+=flats*(.78f*(n-.5f)+.32f*detail);
            h+=hills*(2+11*n+3*Mathf.PerlinNoise(x*.12f+11,z*.12f+33)+1.2f*detail);
            h+=Basin(x+10,z-9,6.4f)+Basin(x-16,z-5,7.4f)+Basin(x-3,z-26,13);
            h+=Basin(x+5,z+7,3.8f)+Basin(x-6,z+4,2.3f)+Basin(x+2,z-3,.84f);
            h+=Basin(x-1.7f,z-2,.62f)+Basin(x+3,z-1,.42f);
            // Keep crater rims below the largest picture and in front of it.
            const float cap=-1.22f,soft=.07f;
            float under=-soft*Mathf.Log(Mathf.Exp(-h/soft)+Mathf.Exp(-cap/soft));
            return Mathf.Lerp(h,under,Stage(x,z));
        }

        void Moon()
        {
            var regolith=Own(new Material(Resources.Load<Shader>("Regolith")));
            // Spend most vertices on the first few metres. Cast shadows along the
            // height field once, including the silhouettes of rocks, without a shadow map.
            const int side=241, mid=side/2;
            var axis=new float[side];
            for(int i=0;i<side;i++)
            {
                float d=Mathf.Abs(i-mid);
                axis[i]=Mathf.Sign(i-mid)*(.084f*d+101*Mathf.Pow(d/mid,4));
            }
            var ground=new Vector3[side*side];
            var occluders=new float[ground.Length];
            var colors=new Color[ground.Length];
            var faces=new int[6*(side-1)*(side-1)];
            int f=0;
            for(int j=0;j<side;j++)
                for(int i=0;i<side;i++)
                {
                    int k=i+side*j;
                    var p=new Vector3(axis[i],LunarHeight(axis[i],axis[j]),axis[j]);
                    ground[k]=p;
                    occluders[k]=p.y;
                    if (i==0 || j==0) continue;
                    faces[f++]=k-side-1; faces[f++]=k-1; faces[f++]=k;
                    faces[f++]=k; faces[f++]=k-side; faces[f++]=k-side-1;
                }
            var rocks=new List<Vector3>();
            var tint=new List<Color>();
            var indices=new List<int>();
            for(int b=0;b<570;b++)
            {
                float x=R()*35-17.5f,z=R()*34-17;
                float r=.028f+.38f*Mathf.Pow(R(),5);
                if (x*x+z*z<1.3f || Mathf.Abs(z+1.8f)<1 && Mathf.Abs(Mathf.Abs(x)-2.5f)<1) continue;
                if (Mathf.Abs(x)>6 && b%11==0) r*=2.8f;
                float y=LunarHeight(x,z)-r*.13f,h=r*(.5f+.52f*R());
                if (Stage(x,z)>.5f) h=Mathf.Min(h,Mathf.Max(.04f,-1.16f-y));
                float shade=.46f+.47f*R();
                var center=new Vector3(x,y,z);
                var peak=center+new Vector3((R()-.5f)*r,h,(R()-.5f)*r);
                var rim=new Vector3[7];
                var foot=new Vector3[7];
                for(int k=0;k<7;k++)
                {
                    float angle=(k+R()*.36f)*2*Mathf.PI/7;
                    var dir=new Vector3(Mathf.Sin(angle),0,Mathf.Cos(angle))*(r*(.7f+.4f*R()));
                    foot[k]=center+dir-Vector3.up*r*.35f;
                    rim[k]=center+dir*(.51f+.38f*R())+Vector3.up*(h*(.38f+.48f*R()));
                }
                void Face(Vector3 a,Vector3 c,Vector3 d)
                {
                    foreach(var p in new[]{a,c,d})
                    {
                        indices.Add(rocks.Count);
                        rocks.Add(p);
                        tint.Add(new Color(1,shade,0));
                    }
                }
                for(int k=0;k<7;k++)
                {
                    int next=(k+1)%7;
                    Face(peak,rim[k],rim[next]);
                    Face(rim[k],foot[k],foot[next]);
                    Face(rim[k],foot[next],rim[next]);
                }
                for(int j=0;j<side;j++)
                {
                    if (Mathf.Abs(axis[j]-z)>r) continue;
                    for(int i=0;i<side;i++)
                    {
                        float u=(axis[i]-x)/r,v=(axis[j]-z)/r;
                        float silhouette=1-u*u-v*v;
                        if (silhouette>0) occluders[i+side*j]=Mathf.Max(occluders[i+side*j],y+h*silhouette);
                    }
                }
            }
            for (int j=0;j<side;j++)
            {
                float shadow=-1000;
                for (int i=0;i<side;i++)
                {
                    int k=i+j*side;
                    if(i>0) shadow-=.225f*(axis[i]-axis[i-1]);
                    colors[k]=new Color(Mathf.Clamp01(.95f+(ground[k].y-shadow)*18),1,0);
                    shadow=Mathf.Max(shadow,occluders[k]);
                }
            }
            void Surface(Vector3[] points,int[] triangles,Color[] albedo)
            {
                var mesh=Own(new Mesh {indexFormat=IndexFormat.UInt32,vertices=points,triangles=triangles,colors=albedo});
                mesh.RecalculateNormals();
                Draw(mesh,regolith);
            }
            Surface(ground,faces,colors);
            Surface(rocks.ToArray(),indices.ToArray(),tint.ToArray());

            Stars();
        }

        void Stars(bool show=true)
        {
            // Distant pinpoints use one mesh. Vary brightness more than angular size.
            var stars=new List<Vector3>();
            var starlight=new List<Color>();
            var order=new List<int>();
            for (int i=0;i<1560;i++)
            {
                float az=R()*Mathf.PI*2,y=R(),r=Mathf.Sqrt(1-y*y);
                Vector3 d=new Vector3(Mathf.Sin(az)*r,y,Mathf.Cos(az)*r);
                float m=Mathf.Pow(R(),5);
                Vector3 right=Vector3.Cross(d,Vector3.up).normalized*(.076f+.104f*m);
                Vector3 up=Vector3.Cross(right,d);
                var c=new Color(.69f,.8f,1)*(.15f+.8f*m);
                int n=stars.Count;
                foreach(var v in new[]{-right-up,-right+up,right+up,right-up})
                {
                    stars.Add(d*154+v);
                    starlight.Add(c);
                }
                order.AddRange(new[]{n,n+1,n+2,n,n+2,n+3});
            }
            if (!show) return;
            var sky=Own(new Mesh {vertices=stars.ToArray(),triangles=order.ToArray(),colors=starlight.ToArray()});
            Draw(sky,Own(new Material(Resources.Load<Shader>("Globe"))));
        }
    }
}
