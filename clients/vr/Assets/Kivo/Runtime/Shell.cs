using System;
using System.Collections.Generic;
using System.Threading.Tasks;
using UnityEngine;
using UnityEngine.Rendering;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    // The large auditoriums are drawn as a few big meshes. Lamp light and soft occlusion are
    // baked into their vertices while the room loads, so only the film is lit per pixel.
    internal sealed partial class Rooms
    {
        sealed class Batch
        {
            public Material Material;
            public bool Open; // Repeating relief finer than the occlusion grid.
            public bool Far; // Distant country: lit by the sky and sun only.
            public float? Mirror; // Height of still water that shows this batch upside down.
            public readonly List<Vector3> At=new(), Normal=new();
            public readonly List<Color32> Tint=new();
            public readonly List<Vector3> Uv=new(); // z holds firelight, which flickers.
            public readonly List<Vector4> Light=new();
            public readonly List<int> Faces=new();
        }

        struct Glow { public Vector3 At; public Vector3 Power; public float Reach; public bool Fire; }

        readonly List<Batch> batches=new();
        readonly List<Glow> glows=new();
        readonly Dictionary<Mesh,(Vector3[] at,Vector3[] normal,int[] faces)> stock=new();
        readonly Dictionary<Vector4,Mesh> cushions=new();

        // mottle: painted unevenness. spill: how strongly the film lights it. shine: polish. sheen: velvet edge.
        Batch Surface(float mottle,float spill,float shine=0,float sheen=0,float metal=0,int pattern=0,float rough=2,float fine=1)
        {
            var material=Own(new Material(Resources.Load<Shader>("Hall")));
            material.SetVector("_Look",new Vector4(mottle,spill,shine,sheen));
            material.SetVector("_Feel",new Vector4(metal,pattern,rough,fine));
            var batch=new Batch{Material=material};
            batches.Add(batch);
            return batch;
        }

        static Vector3 Linear(int rgb,float power)
        {
            var c=Hex(rgb).linear;
            return new Vector3(c.r,c.g,c.b)*power;
        }

        void Shine(int rgb,Vector3 at,float power,float reach) =>
            glows.Add(new Glow{At=at,Power=Linear(rgb,power),Reach=reach});

        void Firelight(Vector3 at,float power,float reach) =>
            glows.Add(new Glow{At=at,Power=Vector3.one*power,Reach=reach,Fire=true});

        static int Add(Batch b,Vector3 p,Vector3 n,Color32 tint,Vector2 uv,Vector3 wash=default)
        {
            b.At.Add(p); b.Normal.Add(n); b.Tint.Add(tint); b.Uv.Add(uv);
            b.Light.Add(new Vector4(wash.x,wash.y,wash.z,1));
            return b.At.Count-1;
        }

        // Faces always turn toward their normals, so shapes can be written in any direction.
        static void Tri(Batch b,int i,int j,int k)
        {
            var side=Vector3.Cross(b.At[j]-b.At[i],b.At[k]-b.At[i]);
            if (side.sqrMagnitude<1e-12f) return;
            bool turned=Vector3.Dot(side,b.Normal[i]+b.Normal[j]+b.Normal[k])<0;
            b.Faces.Add(i); b.Faces.Add(turned?k:j); b.Faces.Add(turned?j:k);
        }
        static void Quad(Batch b,int i,int j,int k,int l) { Tri(b,i,j,k); Tri(b,i,k,l); }

        // A smooth surface over u,v in 0..1. Its front faces toward the pivot, or away from it.
        void Sheet(Batch b,int nu,int nv,Func<float,float,Vector3> f,int rgb,Vector3 pivot,bool toward=true,
            Func<float,float,Vector3> wash=null,Func<float,float,float> shade=null)
        {
            float lu=0,lv=0;
            for (int i=0;i<8;i++)
            {
                lu+=Vector3.Distance(f(i/8f,.5f),f((i+1)/8f,.5f));
                lv+=Vector3.Distance(f(.5f,i/8f),f(.5f,(i+1)/8f));
            }
            int start=b.At.Count;
            float facing=0;
            Color tint=Hex(rgb);
            const float e=.0015f;
            for (int j=0;j<=nv;j++)
                for (int i=0;i<=nu;i++)
                {
                    float u=i/(float)nu,v=j/(float)nv;
                    var p=f(u,v);
                    var n=Vector3.Cross(f(Mathf.Min(1,u+e),v)-f(Mathf.Max(0,u-e),v),
                        f(u,Mathf.Min(1,v+e))-f(u,Mathf.Max(0,v-e)));
                    // Narrow boards give a cross product small enough for Unity to round to zero.
                    n=(n*1e6f).normalized;
                    facing+=Vector3.Dot(n,(pivot-p).normalized);
                    var c=tint*(shade?.Invoke(u,v)??1);
                    c.a=1;
                    Add(b,p,n,c,new Vector2(u*lu,v*lv),wash?.Invoke(u,v)??default);
                }
            if (facing>0!=toward) for (int i=start;i<b.At.Count;i++) b.Normal[i]=-b.Normal[i];
            for (int j=0;j<nv;j++)
                for (int i=0;i<nu;i++)
                {
                    int k=start+j*(nu+1)+i;
                    Quad(b,k,k+1,k+nu+2,k+nu+1);
                }
        }

        void Slab(Batch b,int rgb,Matrix4x4 m,Vector3 size,float foot=1)
        {
            Color32 top=Hex(rgb),low=(Color)Hex(rgb)*foot;
            for (int axis=0;axis<3;axis++)
                for (int s=-1;s<=1;s+=2)
                {
                    Vector3 n=default,a=default,c=default;
                    n[axis]=s; a[(axis+1)%3]=1; c[(axis+2)%3]=1;
                    var normal=m.MultiplyVector(n).normalized;
                    int start=b.At.Count;
                    for (int k=0;k<4;k++)
                    {
                        var q=n+a*(k==1||k==2?1:-1)+c*(k>1?1:-1);
                        var uv=new Vector2(Vector3.Dot(Vector3.Scale(q,size),a),Vector3.Dot(Vector3.Scale(q,size),c))*.5f;
                        Add(b,m.MultiplyPoint3x4(Vector3.Scale(q,size)*.5f),normal,q.y<0?low:top,uv);
                    }
                    Quad(b,start,start+1,start+2,start+3);
                }
        }
        void Slab(Batch b,int rgb,float x,float y,float z,float w,float h,float d,float yaw=0,float pitch=0,float roll=0) =>
            Slab(b,rgb,Matrix4x4.TRS(new Vector3(x,y,z),Quaternion.Euler(pitch,yaw,roll),Vector3.one),new Vector3(w,h,d));

        void Stamp(Batch b,Mesh mesh,Matrix4x4 m,int rgb,float foot=1)
        {
            if (!stock.TryGetValue(mesh,out var part)) stock[mesh]=part=(mesh.vertices,mesh.normals,mesh.triangles);
            int start=b.At.Count;
            Color tint=Hex(rgb);
            float low=mesh.bounds.min.y,tall=mesh.bounds.size.y;
            for (int i=0;i<part.at.Length;i++)
            {
                var c=tint*Mathf.Lerp(foot,1,(part.at[i].y-low)/tall);
                c.a=1;
                Add(b,m.MultiplyPoint3x4(part.at[i]),m.MultiplyVector(part.normal[i]).normalized,c,
                    new Vector2(part.at[i].x+part.at[i].z,part.at[i].y));
            }
            for (int i=0;i<part.faces.Length;i+=3) Tri(b,start+part.faces[i],start+part.faces[i+1],start+part.faces[i+2]);
        }
        void Soft(Batch b,int rgb,Matrix4x4 m,Vector3 size,float edge,bool near,float foot=1) =>
            Stamp(b,near?Rounded(size.x,size.y,size.z,edge):Cushion(size,edge),m,rgb,foot);
        void Soft(Batch b,int rgb,float x,float y,float z,float w,float h,float d,float edge,float yaw=0,float pitch=0,float roll=0) =>
            Soft(b,rgb,Matrix4x4.TRS(new Vector3(x,y,z),Quaternion.Euler(pitch,yaw,roll),Vector3.one),new Vector3(w,h,d),edge,true);

        // A 32-corner cushion for the hundreds of seats beyond arm's reach.
        Mesh Cushion(Vector3 size,float edge)
        {
            var key=new Vector4(size.x,size.y,size.z,edge);
            if (cushions.TryGetValue(key,out var mesh)) return mesh;
            var points=new List<Vector3>();
            var faces=new List<int>();
            var half=size/2;
            float r=Mathf.Min(edge,Mathf.Min(half.x,Mathf.Min(half.y,half.z))*.9f);
            for (int j=0;j<4;j++)
            {
                float inset=j==0||j==3?r*.7f:0,y=j==0?-half.y:j==1?r-half.y:j==2?half.y-r:half.y;
                float x=half.x-inset,z=half.z-inset;
                for (int k=0;k<4;k++)
                {
                    int sx=k<2?1:-1,sz=k%2==0?1:-1;
                    points.Add(new Vector3(sx*x,y,sz*(z-r)));
                    points.Add(new Vector3(sx*(x-r),y,sz*z));
                }
            }
            // Put each ring in order around the cushion.
            for (int j=0;j<4;j++)
                points.Sort(j*8,8,Comparer<Vector3>.Create((p,q)=>Mathf.Atan2(p.z,p.x).CompareTo(Mathf.Atan2(q.z,q.x))));
            for (int j=0;j<3;j++)
                for (int i=0;i<8;i++)
                {
                    int a=j*8+i,c=j*8+(i+1)%8;
                    faces.AddRange(new[]{a,a+8,c,c,a+8,c+8});
                }
            for (int i=1;i<7;i++) faces.AddRange(new[]{0,i,i+1,24,24+i+1,24+i});
            mesh=Own(new Mesh{vertices=points.ToArray(),triangles=faces.ToArray()});
            mesh.RecalculateNormals();
            mesh.RecalculateBounds();
            return cushions[key]=mesh;
        }

        // Turned work: columns, urns, bowls. Points are (radius, height); corners over 35 degrees stay crisp.
        void Lathe(Batch b,int rgb,Matrix4x4 m,int sides,Vector2[] rings,float from=0,float to=360,
            Func<float,float,float> carve=null)
        {
            Color32 tint=Hex(rgb);
            for (int j=1;j<rings.Length;j++)
            {
                Vector2 Side(int k) { var d=rings[k]-rings[k-1]; return new Vector2(d.y,-d.x).normalized; }
                var here=Side(j);
                Vector2 Blend(int k) { if (k<1||k>=rings.Length) return here; var o=Side(k); return Vector2.Dot(o,here)>.82f?(o+here).normalized:here; }
                Vector2 low=Blend(j-1),high=Blend(j+1);
                int start=b.At.Count;
                for (int i=0;i<=sides;i++)
                {
                    float a=Mathf.Lerp(from,to,i/(float)sides)*Mathf.Deg2Rad;
                    Vector3 Out(Vector2 v) => new(Mathf.Cos(a)*v.x,v.y,Mathf.Sin(a)*v.x);
                    for (int k=0;k<2;k++)
                    {
                        var ring=rings[j-1+k];
                        var p=ring; var n=Out(k==0?low:high);
                        if (carve!=null)
                        {
                            p.x*=carve(a,ring.y);
                            float slope=(carve(a+.02f,ring.y)-carve(a-.02f,ring.y))/.04f;
                            n=(n-new Vector3(-Mathf.Sin(a),0,Mathf.Cos(a))*slope).normalized;
                        }
                        Add(b,m.MultiplyPoint3x4(Out(p)),m.MultiplyVector(n).normalized,tint,new Vector2(a*rings[j].x,ring.y));
                    }
                    if (i>0) Quad(b,start+i*2-2,start+i*2-1,start+i*2+1,start+i*2);
                }
            }
        }
        static Matrix4x4 At(float x,float y,float z,float yaw=0) =>
            Matrix4x4.TRS(new Vector3(x,y,z),Quaternion.Euler(0,yaw,0),Vector3.one);

        // Run a moulding along a flat path. Profile points are (outward from the path, along the plane's normal).
        void Moulding(Batch b,int rgb,IReadOnlyList<Vector3> path,Vector3 plane,Vector2[] profile,Vector3 pivot,
            bool closed=false,Vector3 wash=default,Vector2 face=default)
        {
            Color32 tint=Hex(rgb);
            int count=path.Count;
            var centre=Vector2.zero;
            foreach (var p in profile) centre+=p/profile.Length;
            Vector3 Across(int i)
            {
                var a=path[(i%count+count)%count]; var c=path[((i+1)%count+count)%count];
                var s=Vector3.Cross((c-a).normalized,plane);
                return Vector3.Dot(s,(a+c)/2-pivot)<0?-s:s;
            }
            float along=0;
            for (int i=0;i<(closed?count:count-1);i++)
            {
                var here=Across(i);
                var before=closed||i>0?Across(i-1):here;
                var after=closed||i<count-2?Across(i+1):here;
                float length=Vector3.Distance(path[i],path[(i+1)%count]);
                for (int j=1;j<profile.Length;j++)
                {
                    var d=profile[j]-profile[j-1];
                    var flat=new Vector2(d.y,-d.x).normalized;
                    // Closed shapes face away from their middle. A hollow profile names its open side.
                    if (Vector2.Dot(flat,face!=default?face:(profile[j]+profile[j-1])/2-centre)<0) flat=-flat;
                    int start=b.At.Count;
                    for (int end=0;end<2;end++)
                    {
                        var near=end==0?before:after;
                        var mitre=(near+here).normalized;
                        float stretch=1/Mathf.Max(.35f,Vector3.Dot(mitre,here));
                        var turn=Vector3.Dot(near,here)>.86f?mitre:here;
                        for (int k=0;k<2;k++)
                        {
                            var q=profile[j-1+k];
                            Add(b,path[(i+end)%count]+mitre*(q.x*stretch)+plane*q.y,(turn*flat.x+plane*flat.y).normalized,
                                tint,new Vector2(along+end*length,j*.3f+k*d.magnitude),wash);
                        }
                    }
                    Quad(b,start,start+1,start+3,start+2);
                }
                along+=length;
            }
        }

        static Vector2[] Bead(float r,int steps=5)
        {
            var points=new Vector2[steps+1];
            for (int i=0;i<=steps;i++)
            {
                float a=Mathf.PI*i/steps;
                points[i]=new Vector2(-Mathf.Cos(a)*r,Mathf.Sin(a)*r);
            }
            return points;
        }

        // Trace occlusion and lamp shadows through a coarse grid of the finished room.
        void Bake(float cell,Vector3 sky,Vector3 ground,Vector3 sunward=default,Vector3 sun=default)
        {
            Vector3 min=Vector3.one*1e9f,max=-min;
            sunward=sunward.normalized;
            foreach (var b in batches) if (!b.Far) foreach (var p in b.At) { min=Vector3.Min(min,p); max=Vector3.Max(max,p); }
            if (max.x<min.x) min=max=Vector3.zero;
            min-=Vector3.one*cell*2; max+=Vector3.one*cell*2;
            int nx=(int)((max.x-min.x)/cell)+1,ny=(int)((max.y-min.y)/cell)+1,nz=(int)((max.z-min.z)/cell)+1;
            var solid=new bool[nx*ny*nz];
            int Cell(Vector3 p)
            {
                int x=(int)((p.x-min.x)/cell),y=(int)((p.y-min.y)/cell),z=(int)((p.z-min.z)/cell);
                return x<0||y<0||z<0||x>=nx||y>=ny||z>=nz?-1:(z*ny+y)*nx+x;
            }
            foreach (var b in batches)
                for (int i=0;i<(b.Open||b.Far?0:b.Faces.Count);i+=3)
                {
                    Vector3 a=b.At[b.Faces[i]],u=b.At[b.Faces[i+1]]-a,v=b.At[b.Faces[i+2]]-a;
                    int steps=1+(int)(Mathf.Max(u.magnitude,Mathf.Max(v.magnitude,(u-v).magnitude))/(cell*.75f));
                    for (int j=0;j<=steps;j++)
                        for (int k=0;k<=steps-j;k++) solid[Cell(a+u*(j/(float)steps)+v*(k/(float)steps))]=true;
                }
            var rays=new Vector3[14];
            for (int i=0;i<rays.Length;i++)
            {
                float y=1-2*(i+.5f)/rays.Length,r=Mathf.Sqrt(1-y*y),a=i*2.399963f;
                rays[i]=new Vector3(r*Mathf.Cos(a),y,r*Mathf.Sin(a));
            }
            var lamps=glows.ToArray();
            var reach=new[]{1.6f,2.5f,3.6f,5f,7f,10f};
            foreach (var b in batches)
            {
                var at=b.At.ToArray(); var normal=b.Normal.ToArray(); var light=b.Light.ToArray(); var uv=b.Uv.ToArray();
                Parallel.For(0,at.Length,i=>
                {
                    Vector3 p=at[i],n=normal[i];
                    float open=0,total=0;
                    if (!b.Far) foreach (var ray in rays)
                    {
                        var d=(ray+n*1.02f).normalized;
                        float clear=1;
                        for (int k=0;k<reach.Length;k++)
                        {
                            int c=Cell(p+d*(reach[k]*cell)+n*(cell*.35f));
                            if (c>=0 && solid[c]) { clear=k/(float)reach.Length*.8f; break; }
                        }
                        open+=clear; total++;
                    }
                    open=b.Open||b.Far?1:open/total;
                    var sum=Vector3.Lerp(ground,sky,n.y*.5f+.5f)*open;
                    float sunny=Vector3.Dot(n,sunward);
                    if (sunny>0)
                    {
                        float t=cell*1.7f;
                        for (int k=0;k<36 && sunny>0 && !b.Far;k++,t+=cell*(1+k*.1f))
                        {
                            int c=Cell(p+sunward*t+n*(cell*.5f));
                            if (c>=0 && solid[c]) sunny-=.5f;
                        }
                        sum+=sun*Mathf.Max(0,sunny);
                    }
                    float heat=0;
                    if (!b.Far) foreach (var lamp in lamps)
                    {
                        var to=lamp.At-p;
                        float d2=to.sqrMagnitude;
                        if (d2>lamp.Reach*lamp.Reach) continue;
                        float d=Mathf.Sqrt(d2);
                        to/=Mathf.Max(d,.01f);
                        float facing=Vector3.Dot(n,to)*.8f+.2f;
                        if (facing<=0) continue;
                        float shade=1;
                        for (float t=cell*1.7f,step=Mathf.Max(cell,d/20);t<d-cell*2.2f;t+=step)
                        {
                            int c=Cell(p+to*t+n*(cell*.5f));
                            if (c>=0 && solid[c]) { shade-=.34f; if (shade<=0) break; }
                        }
                        if (shade<=0) continue;
                        float edge=1-d2/(lamp.Reach*lamp.Reach);
                        float gain=facing*shade*edge*edge/(d2+.12f);
                        if (lamp.Fire) heat+=lamp.Power.x*gain;
                        else sum+=lamp.Power*gain;
                    }
                    uv[i].z=heat;
                    var l=light[i];
                    light[i]=new Vector4(l.x+sum.x,l.y+sum.y,l.z+sum.z,Mathf.Clamp01(open*1.25f));
                });
                b.Light.Clear();
                b.Light.AddRange(light);
                b.Uv.Clear();
                b.Uv.AddRange(uv);
            }
        }

        // Still water: draw the scene again upside down below the surface.
        static void Reflect(Batch b,float water)
        {
            // Whatever lies wholly under the surface would hide the reflection.
            var kept=new List<int>(b.Faces.Count);
            for (int i=0;i<b.Faces.Count;i+=3)
                if (Mathf.Max(b.At[b.Faces[i]].y,Mathf.Max(b.At[b.Faces[i+1]].y,b.At[b.Faces[i+2]].y))>water)
                    for (int k=0;k<3;k++) kept.Add(b.Faces[i+k]);
            b.Faces.Clear();
            b.Faces.AddRange(kept);
            int count=b.At.Count,faces=b.Faces.Count;
            for (int i=0;i<count;i++)
            {
                var p=b.At[i]; var n=b.Normal[i]; var l=b.Light[i];
                p.y=Mathf.Min(water-.03f,water*2-p.y);
                n.y=-n.y;
                b.At.Add(p); b.Normal.Add(n); b.Tint.Add(b.Tint[i]); b.Uv.Add(b.Uv[i]); b.Light.Add(new Vector4(l.x*.5f,l.y*.55f,l.z*.58f,l.w*.5f));
            }
            for (int i=0;i<faces;i+=3) { b.Faces.Add(count+b.Faces[i]); b.Faces.Add(count+b.Faces[i+2]); b.Faces.Add(count+b.Faces[i+1]); }
        }

        void Finish()
        {
            foreach (var b in batches)
            {
                if (b.At.Count==0) continue;
                if (b.Mirror is float water) Reflect(b,water);
                var mesh=Own(new Mesh{indexFormat=IndexFormat.UInt32});
                mesh.SetVertices(b.At);
                mesh.SetNormals(b.Normal);
                mesh.SetColors(b.Tint);
                mesh.SetUVs(0,b.Uv);
                mesh.SetUVs(1,b.Light);
                mesh.SetTriangles(b.Faces,0);
                mesh.UploadMeshData(true);
                Draw(mesh,b.Material);
            }
            batches.Clear();
            glows.Clear();
            stock.Clear();
        }
    }
}
