using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.Rendering;
using static Kivo.VR.Panel;
using Object = UnityEngine.Object;

namespace Kivo.VR
{
    // Local coordinates are metres from a seated viewer, looking along +Z.
    internal sealed partial class Rooms : IDisposable
    {
        readonly Transform root, screen, frame;
        readonly Material surface;
        readonly List<Object> owned = new();
        readonly Dictionary<int,Material> palette = new();
        readonly Dictionary<PrimitiveType,Mesh> shapes = new();
        readonly Dictionary<Material,List<CombineInstance>> groups = new();
        readonly List<(Light lamp,float power)> lights = new();
        Mesh upholstery;
        readonly System.Random random = new(704);
        readonly float distance;
        Light fire;

        float R() => (float)random.NextDouble();
        T Own<T>(T obj) where T:Object { owned.Add(obj); return obj; }

        public Rooms(Transform parent, int scene)
        {
            root = new GameObject("Environment").transform;
            root.SetParent(parent,false);
            distance = scene==0 ? 3.65f : scene==1 ? 6 : 10;
            screen = Dynamic(PrimitiveType.Quad, surface = Own(new Material(Resources.Load<Shader>("Lamp"))));
#if !UNITY_ANDROID || UNITY_EDITOR
            surface.mainTextureScale = new Vector2(1,-1);
            surface.mainTextureOffset = Vector2.up;
#endif
            frame = Dynamic(PrimitiveType.Cube,Paint(0x090910));
            if (scene==0) Hearth();
            else if (scene==1) Moon();
            else Theater();
            foreach (var pair in groups)
            {
                var mesh=Own(new Mesh {indexFormat=IndexFormat.UInt32});
                mesh.CombineMeshes(pair.Value.ToArray());
                Draw(mesh,pair.Key);
            }
            groups.Clear();
            QualitySettings.pixelLightCount=Application.isMobilePlatform?3:6;
            RenderSettings.ambientMode=AmbientMode.Trilight;
            RenderSettings.ambientEquatorColor=Hex(0x4d4554);
            RenderSettings.ambientGroundColor=Hex(0x3a3035);
        }

        Material Paint(int rgb,bool glow=false,bool wood=false)
        {
            int key=rgb|(glow?1<<24:0)|(wood?1<<25:0);
            if (palette.TryGetValue(key,out var material)) return material;
            material=Own(new Material(Resources.Load<Shader>(glow?"Lamp":"Finish")) { color=Hex(rgb) });
            if (wood) material.SetFloat("_Grain",1);
            palette[key]=material;
            return material;
        }

        Mesh Shape(PrimitiveType shape)
        {
            if (shapes.TryGetValue(shape,out var mesh)) return mesh;
            var primitive=GameObject.CreatePrimitive(shape);
            shapes[shape]=mesh=primitive.GetComponent<MeshFilter>().sharedMesh;
            primitive.SetActive(false);
            Object.Destroy(primitive);
            return mesh;
        }

        Transform Draw(Mesh mesh,Material material)
        {
            var go=new GameObject("Set piece",typeof(MeshFilter),typeof(MeshRenderer));
            go.transform.SetParent(root,false);
            go.GetComponent<MeshFilter>().sharedMesh=mesh;
            go.GetComponent<MeshRenderer>().sharedMaterial=material;
            return go.transform;
        }
        Transform Dynamic(PrimitiveType shape,Material material) => Draw(Shape(shape),material);

        Mesh Cushion()
        {
            if (upholstery) return upholstery;
            upholstery=Own(Object.Instantiate(Shape(PrimitiveType.Sphere)));
            var verts=upholstery.vertices;
            for (int i=0;i<verts.Length;i++)
            {
                var n=verts[i].normalized;
                var q=new Vector3(n.x*n.x,n.y*n.y,n.z*n.z);
                float norm=Mathf.Pow(Vector3.Dot(q,q),.25f);
                verts[i]=.5f*n/norm;
            }
            upholstery.vertices=verts;
            upholstery.RecalculateNormals();
            return upholstery;
        }

        void Put(PrimitiveType shape,Material material,float x,float y,float z,float w,float h,float d,
            float roll=0,float pitch=0,float yaw=0)
        {
            if (!groups.TryGetValue(material,out var list)) groups[material]=list=new List<CombineInstance>();
            var size=new Vector3(w,shape==PrimitiveType.Cylinder?h*.5f:h,d);
            list.Add(new CombineInstance { mesh=shape==PrimitiveType.Sphere && material.shader.name=="Kivo/Finish"
                    ? Cushion() : Shape(shape),
                transform=Matrix4x4.TRS(new Vector3(x,y,z),Quaternion.Euler(pitch,yaw,roll),size) });
        }
        void Box(int c,float x,float y,float z,float w,float h,float d,bool wood=false,float pitch=0,float yaw=0) =>
            Put(PrimitiveType.Cube,Paint(c,false,wood),x,y,z,w,h,d,0,pitch,yaw);
        void Strip(int c,float x,float y,float z,float w,float h,float d) =>
            Put(PrimitiveType.Cube,Paint(c,true),x,y,z,w,h,d);
        void Post(int c,float x,float y,float z,float w,float h,float roll=0,float yaw=0) =>
            Put(PrimitiveType.Cylinder,Paint(c),x,y,z,w,h,w,roll,0,yaw);
        void Soft(int c,float x,float y,float z,float w,float h,float d,float roll=0) =>
            Put(PrimitiveType.Sphere,Paint(c),x,y,z,w,h,d,roll);

        Light LightAt(int tint,float x,float y,float z,float power,float range)
        {
            var lamp=new GameObject("Practical").AddComponent<Light>();
            lamp.transform.SetParent(root,false);
            lamp.transform.localPosition=new Vector3(x,y,z);
            lamp.color=Hex(tint);
            lamp.type=LightType.Point;
            lamp.range=range;
            lights.Add((lamp,power));
            return lamp;
        }

        public void Tick(Texture image,float scale,float lift,float brightness,bool watching)
        {
            var t=Time.unscaledTime;
            var dim=Mathf.Lerp(.08f,1,brightness)*(watching?.52f:1);
            foreach (var pair in palette)
                if ((pair.Key & (1<<24))!=0)
                    pair.Value.color=Hex(pair.Key & 0xffffff)*Mathf.Lerp(.23f,1,dim);
            RenderSettings.ambientIntensity=dim;
            RenderSettings.ambientSkyColor=Hex(0x9caecd)*dim;
            foreach (var (lamp,power) in lights)
                lamp.intensity=power*dim*(lamp==fire?.93f+.12f*Mathf.Sin(t*11)+.08f*Mathf.Sin(t*7):1);
            screen.gameObject.SetActive(image);
            frame.gameObject.SetActive(image);
            if (!image) return;
            surface.mainTexture=image;
            float width=distance*1.35f*scale;
            float heightLimit=width*9/16;
            float aspect=(float)image.width/image.height;
            float h=Mathf.Min(width/aspect,heightLimit);
            float w=h*aspect;
            float floor=distance>8?-2.45f:distance>5?-1.06f:-.5f;
            float y=Mathf.Max(lift+distance*.066f,h/2+floor);
            screen.localPosition=new Vector3(0,y,distance);
            screen.localScale=new Vector3(w,h,1);
            frame.localPosition=screen.localPosition+Vector3.forward*.065f;
            frame.localScale=new Vector3(w+.125f,h+.125f,.11f);
        }

        void Hearth()
        {
            const int cedar=0x794430, dark=0x392328, brass=0xbe8849, teal=0x396264;
            for (int i=0;i<42;i++)
            {
                float x=-6.15f+i*.3f;
                Box(i%2==0?0x804c35:0x754331,x,-1.26f,0,.298f,.1f,10,true);
                Box(dark,x,3.38f,0,.298f,.1f,10,true);
            }
            foreach (int side in new[]{-1,1})
            {
                Box(0x36474a,0,1,side*5,12.5f,4.7f,.15f);
                Box(0x16233b,side*6.1f,1,0,.1f,4.7f,10);
                for (int i=-5;i<=5;i++)
                {
                    Box(cedar,side*6,1,i,.24f,4.7f,.14f,true);
                    Box(cedar,i,1,side*4.89f,.12f,4.7f,.13f,true);
                    if (side==1 && i%2==0) Box(cedar,0,3.19f,i,12,.32f,.24f,true);
                }
                foreach (float y in new[]{-.6f,.7f,2.4f}) Box(cedar,side*5.97f,y,0,.3f,.15f,10,true);
                for (int i=-2;i<=2;i++)
                {
                    Soft(teal,side*2.16f,-.82f,i*.76f,1.21f,.46f,.97f);
                    Soft(0x315458,side*2.58f,-.51f,i*.76f,.44f,1.36f,.98f,-side*10);
                }
                Box(dark,side*2.24f,-1.06f,0,1.02f,.29f,3.75f,true);
                foreach (float z in new[]{-1.85f,1.85f})
                {
                    Soft(teal,side*2.17f,-.68f,z,1.32f,.74f,.36f);
                    Soft(0xc46e3f,side*2.19f,-.43f,z*.74f,.35f,.68f,.71f,-side*26);
                }
                Post(brass,side*3.15f,-.43f,-2.4f,.05f,1.55f);
                Post(dark,side*3.15f,-1.16f,-2.4f,.51f,.09f);
                Put(PrimitiveType.Cylinder,Paint(0xffbd74,true),side*3.15f,.37f,-2.4f,.66f,.52f,.66f);
                LightAt(0xffaf69,side*3.15f,.45f,-2,2.7f,6);
            }
            for (int i=0;i<6;i++) Box(i%2==0?0xc09261:0x983839,0,-1.2f+i*.003f,1,3.44f-i*.15f,.015f,5-i*.15f);
            Box(cedar,0,-.79f,2.81f,1.95f,.13f,.82f,true);
            foreach (float x in new[]{-.82f,.82f})
                foreach (float z in new[]{2.52f,3.09f}) Box(dark,x,-1,z,.12f,.44f,.12f);
            for (int i=0;i<4;i++) Box(i%2==0?0x91402e:0x305361,-.55f,-.7f+i*.061f,2.94f,.44f,.059f,.29f,yaw:i*6);
            Post(0xe4d0b3,.61f,-.606f,2.89f,.18f,.23f);
            Post(dark,.61f,-.49f,2.89f,.159f,.01f);
            for (int i=0;i<16;i++)
                for (int k=0;k<5;k++)
                    Box((k+i)%2==0?0x695655:0x847064,-3.86f+(k-2)*.51f,-1.06f+i*.286f,4.49f,.5f,.277f,.68f+.08f*R());
            Box(0x11090a,-3.86f,-.54f,4.02f,1.67f,1.28f,.22f);
            Box(cedar,-3.86f,.26f,4,2.83f,.18f,1,true);
            Box(0x504348,-3.86f,-1.13f,3.92f,2.68f,.21f,1.14f);
            for (int i=0;i<6;i++) Post(0x52251a,-3.86f,-.96f+.034f*i,3.7f,.15f,1.4f,88,i%2==0?16:-16);
            fire=LightAt(0xff7623,-3.86f,-.44f,3.23f,5,5.7f);
            for (int i=0;i<3;i++)
            {
                var flame=Dynamic(PrimitiveType.Quad,Own(new Material(Resources.Load<Shader>("Embers"))));
                flame.localPosition=new Vector3(-3.86f,-.51f,3.57f+i*.144f);
                flame.localScale=new Vector3(1.53f-i*.15f,.7f+i*.14f,1);
                flame.localRotation=Quaternion.Euler(0,i==0?0:i==1?14:-14,0);
            }
            int[] bindings={0x36635f,0xaa6848,0x9a3438,0x37506a,0xb88d5a};
            for (int i=0;i<6;i++)
            {
                float shelf=-1.13f+i*.65f;
                Box(cedar,4.3f,shelf,4.52f,2.55f,.08f,.68f,true);
                for (int j=0;j<20;j++)
                {
                    float height=.25f+.26f*R(),x=3.15f+j*.12f;
                    Box(bindings[random.Next(5)],x,shelf+.04f+height/2,4.43f,.113f,height,.32f);
                    Box(brass,x,shelf+.13f,4.26f,.1f,.015f,.01f);
                }
            }
            LightAt(0xffc079,3.6f,1.85f,3.42f,2.9f,5);
            LightAt(0xffce9b,0,2,1,2,6);
        }

        void Theater()
        {
            const int gold=0xffbb70;
            Box(0x211625,0,2,14,26,12,.2f);
            Box(0x281829,0,2,-11,26,12,.2f);
            Box(0x19172b,0,8,1,26,.25f,26);
            Box(0x1b1020,0,-3.55f,1,26,.25f,26);
            for (int i=-31;i<=31;i++) Post(i%2==0?0x801532:0x9c2034,i*.4f,2,12,.58f,11.6f);
            foreach (int side in new[]{-1,1})
            {
                Box(0x321a30,side*12.2f,2,1,.21f,12,26);
                for (int i=0;i<8;i++)
                {
                    float z=-9+i*3;
                    Box(0x711b39,side*12,2,z,.34f,11,2.8f);
                    foreach (var y in new[]{-.95f,4.65f,5.05f}) Strip(gold,side*11.8f,y,z,.06f,.032f,3);
                    for (int j=-1;j<=1;j++) Strip(0xffda99,side*11.75f,1.65f,z+j*.25f,.13f,j==0?1.71f:1.05f,.11f);
                    Box(0x433046,side*(11-i),7.5f-i*.1f,1,.92f,.2f,25);
                    Strip(gold,side*(11-i),7.38f-i*.1f,1,.036f,.04f,25);
                }
                LightAt(0xff9860,side*8,1,9,6,9);
                LightAt(0xeb7558,side*7,2,-4,4,10);
            }
            for (int row=-6;row<=5;row++)
            {
                float y=-1.26f-row*.35f-(row>0?.42f:0),z=row*1.44f;
                Box(0x312232,0,y-.19f,z,23,.38f,1.45f);
                foreach (int side in new[]{-1,1}) Strip(gold,side*4.92f,y+.017f,z+.61f,.89f,.03f,.04f);
                for (int i=-12;i<=12;i++)
                {
                    if (Math.Abs(i)==6) continue;
                    float x=i*.82f;
                    Box(0x65122e,x,y+.37f,z,.73f,.28f,.72f);
                    Soft(0x8d183b,x,y+.75f,z-.35f,.76f,1.04f,.29f);
                    Soft(0xa12547,x,y+1.14f,z-.35f,.73f,.25f,.31f);
                    Box(0x251526,x+.396f,y+.52f,z,.14f,.46f,.82f);
                    Post(0x0f0c18,x+.396f,y+.76f,z+.29f,.119f,.025f);
                }
            }
            LightAt(0xb4cfff,0,3,3,2,12);
        }

        public void Dispose()
        {
            root.gameObject.SetActive(false);
            Object.Destroy(root.gameObject);
            foreach (var item in owned) Object.Destroy(item);
        }
    }
}
