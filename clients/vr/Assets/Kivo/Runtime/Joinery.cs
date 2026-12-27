using System.Collections.Generic;
using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        // Reuse the same profiles for the edges of cushions, tables and lamp housings.
        readonly Dictionary<Vector4,Mesh> sections=new();

        Mesh Rounded(float width,float height,float depth,float edge)
        {
            var key=new Vector4(width,height,depth,edge);
            if (sections.TryGetValue(key,out var existing)) return existing;
            float w=width/2,d=depth/2,h=height/2;
            float r=Mathf.Min(edge,Mathf.Min(w,d)*.98f);
            float bevel=Mathf.Min(h*.78f,r*.75f);
            var vertices=new List<Vector3>();
            var faces=new List<int>();
            const int count=24;
            for (int j=0;j<=5;j++)
            {
                float a=(j<3?j-2:j-3)*Mathf.PI/4;
                float y=(j<3?bevel-h:h-bevel)+Mathf.Sin(a)*bevel;
                float radius=r-bevel*(1-Mathf.Cos(a));
                for (int i=0;i<count;i++)
                {
                    int corner=i/6;
                    float angle=(corner+(i%6)/5f)*Mathf.PI/2;
                    float x=(corner==0||corner==3?w-r:r-w)+radius*Mathf.Cos(angle);
                    float z=(corner<2?d-r:r-d)+radius*Mathf.Sin(angle);
                    vertices.Add(new Vector3(x,y,z));
                }
            }
            for (int j=0;j<5;j++)
                for (int i=0;i<count;i++)
                {
                    int b=j*count+i,n=j*count+(i+1)%count;
                    faces.AddRange(new[]{b,b+count,n,n,b+count,n+count});
                }
            for (int i=1;i<count-1;i++)
            {
                int t=count*5;
                faces.AddRange(new[]{0,i,i+1,t,t+i+1,t+i});
            }
            var mesh=Own(new Mesh());
            mesh.SetVertices(vertices);
            mesh.SetTriangles(faces,0);
            mesh.RecalculateNormals();
            sections[key]=mesh;
            return mesh;
        }

        void Piece(Mesh mesh,Material material,Vector3 pos,Quaternion rotation)
        {
            if (!groups.TryGetValue(material,out var pieces)) groups[material]=pieces=new List<CombineInstance>();
            pieces.Add(new CombineInstance{mesh=mesh,transform=Matrix4x4.TRS(pos,rotation,Vector3.one)});
        }

        void Pad(int color,Vector3 pos,Vector3 size,float radius,float yaw=0,float pitch=0,bool wood=false)
        {
            Piece(Rounded(size.x,size.y,size.z,radius),Paint(color,false,wood),pos,Quaternion.Euler(pitch,yaw,0));
        }

        // Turn a profile of (radius, height) points about the vertical axis.
        void Turn(Material finish,Vector3 origin,params Vector2[] rings)
        {
            const int sides=64;
            var points=new Vector3[rings.Length*sides];
            var faces=new List<int>();
            for (int j=0;j<rings.Length;j++)
                for (int i=0;i<sides;i++)
                {
                    float angle=2*Mathf.PI*i/sides;
                    int v=j*sides+i;
                    points[v]=new Vector3(Mathf.Cos(angle)*rings[j].x,rings[j].y,Mathf.Sin(angle)*rings[j].x);
                    if (j==0) continue;
                    int n=j*sides+(i+1)%sides;
                    faces.AddRange(new[]{v-sides,v,n,n,n-sides,v-sides});
                }
            var mesh=Own(new Mesh{vertices=points,triangles=faces.ToArray()});
            mesh.RecalculateNormals();
            Piece(mesh,finish,origin,Quaternion.identity);
        }
    }
}
