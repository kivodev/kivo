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
        readonly Transform root, screen, frame, scenery;
        readonly Material surface;
        readonly List<Object> owned = new();
        readonly Dictionary<int,Material> palette = new();
        readonly Dictionary<PrimitiveType,Mesh> shapes = new();
        readonly Dictionary<Material,List<CombineInstance>> groups = new();
        readonly List<(Light lamp,float power)> lights = new();
        readonly System.Random random = new(704);
        readonly int environment;
        readonly float distance;
        Light fire;
        float dim=-1;
        public bool Blackout { get; set; }
        Place place => All[environment];

        float R() => (float)random.NextDouble();
        T Own<T>(T obj) where T:Object { owned.Add(obj); return obj; }

        public Rooms(Transform parent, int scene)
        {
            root = new GameObject("Environment").transform;
            root.SetParent(parent,false);
            environment=scene;
            distance=place.Distance;
            screen = Dynamic(PrimitiveType.Quad, surface = Own(new Material(Resources.Load<Shader>("Lamp"))));
#if !UNITY_ANDROID || UNITY_EDITOR
            surface.mainTextureScale = new Vector2(1,-1);
            surface.mainTextureOffset = Vector2.up;
#endif
            frame = Dynamic(PrimitiveType.Cube,Paint(0x090910));
            place.Build(this);
            Finish();
            if (place.Curved)
                screen.GetComponent<MeshFilter>().sharedMesh=frame.GetComponent<MeshFilter>().sharedMesh=Curve(1.5f);
            foreach (var pair in groups)
            {
                var mesh=Own(new Mesh {indexFormat=IndexFormat.UInt32});
                mesh.CombineMeshes(pair.Value.ToArray());
                Draw(mesh,pair.Key);
            }
            groups.Clear();
            scenery=new GameObject("Scenery").transform;
            scenery.SetParent(root,false);
            for(int i=root.childCount-1;i>=0;i--)
            {
                var part=root.GetChild(i);
                if (part!=screen && part!=frame && part!=scenery) part.SetParent(scenery,false);
            }
            QualitySettings.pixelLightCount=Application.isMobilePlatform?3:6;
            RenderSettings.ambientMode=AmbientMode.Trilight;
            RenderSettings.ambientEquatorColor=Hex(0x4d4554);
            RenderSettings.ambientGroundColor=Hex(0x3a3035);
        }

        Material Paint(int rgb,bool glow=false,bool wood=false)
        {
            int key=rgb|(glow?1<<24:0)|(wood?1<<25:0);
            if (palette.TryGetValue(key,out var material)) return material;
            material=Own(new Material(Resources.Load<Shader>(glow?"Lamp":place.Id==2?"Auditorium":"Finish")) { color=Hex(rgb) });
            if (!glow)
            {
                if (wood) material.SetFloat("_Grain",1);
            }
            palette[key]=material;
            return material;
        }

        Mesh Shape(PrimitiveType shape)
        {
            if (shapes.TryGetValue(shape,out var mesh)) return mesh;
            var primitive=GameObject.CreatePrimitive(shape);
            shapes[shape]=mesh=primitive.GetComponent<MeshFilter>().sharedMesh;
            primitive.SetActive(false);
            Release(primitive);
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

        void Put(PrimitiveType shape,Material material,float x,float y,float z,float w,float h,float d,
            float roll=0,float pitch=0,float yaw=0)
        {
            if (!groups.TryGetValue(material,out var list)) groups[material]=list=new List<CombineInstance>();
            var size=new Vector3(w,shape==PrimitiveType.Cylinder?h*.5f:h,d);
            list.Add(new CombineInstance { mesh=Shape(shape),
                transform=Matrix4x4.TRS(new Vector3(x,y,z),Quaternion.Euler(pitch,yaw,roll),size) });
        }
        void Box(int c,float x,float y,float z,float w,float h,float d,bool wood=false,float pitch=0,float yaw=0) =>
            Put(PrimitiveType.Cube,Paint(c,false,wood),x,y,z,w,h,d,0,pitch,yaw);
        void Strip(int c,float x,float y,float z,float w,float h,float d) =>
            Put(PrimitiveType.Cube,Paint(c,true),x,y,z,w,h,d);
        void Post(int c,float x,float y,float z,float w,float h,float roll=0,float yaw=0) =>
            Put(PrimitiveType.Cylinder,Paint(c),x,y,z,w,h,w,roll,0,yaw);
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
            float target=Mathf.Lerp(.04f,1,brightness)*(watching?place.Watching:1);
            bool first=dim<0;
            dim=dim<0 ? target : Mathf.MoveTowards(dim,target,Time.unscaledDeltaTime*.88f);
            Shader.SetGlobalFloat("_HouseLights",dim);
            float lick=.8f+.4f*Mathf.PerlinNoise(t*2.7f,.5f)+.1f*(Mathf.PerlinNoise(t*9,7)-.5f);
            Shader.SetGlobalVector("_Flame",Linear(0xff9a52,lick));
            foreach (var pair in palette)
                if ((pair.Key & (1<<24))!=0)
                    pair.Value.color=Hex(pair.Key & 0xffffff)*Mathf.Lerp(.06f,1,dim);
            RenderSettings.ambientIntensity=dim;
            RenderSettings.ambientSkyColor=Hex(0x9caecd)*dim;
            foreach (var (lamp,power) in lights)
                lamp.intensity=power*dim*(lamp==fire?.93f+.12f*Mathf.Sin(t*11)+.08f*Mathf.Sin(t*7):1);
            scenery.gameObject.SetActive(!Blackout);
            screen.gameObject.SetActive(image);
            frame.gameObject.SetActive(!Blackout && (image || place.FrameWhenIdle));
            surface.mainTexture=image;
            Spill(image,first);
            float width=place.Width*Mathf.Min(scale,place.LargestScale);
            float heightLimit=width*9/16;
            float aspect=image ? (float)image.width/image.height : 16f/9;
            float h=Mathf.Min(width/aspect,heightLimit);
            float w=h*aspect;
            float y=Mathf.Max(lift+place.Centre,h/2+place.Floor);
            if (place.Top>0) y=Mathf.Max(h/2+place.Floor,Mathf.Min(place.Top-h/2,y));
            screen.localPosition=new Vector3(0,y,distance);
            screen.localScale=new Vector3(w,h,1);
            Shader.SetGlobalVector("_ScreenShape",new Vector4(y,distance,w,h));
            frame.localPosition=screen.localPosition+Vector3.forward*.065f;
            frame.localScale=place.Curved ? new Vector3(w+.4f,h+.4f,1) : new Vector3(w+.125f,h+.125f,.11f);
        }

        public void Dispose()
        {
            root.gameObject.SetActive(false);
            Release(root.gameObject);
            foreach (var item in owned) Release(item);
        }

        static void Release(Object item)
        {
#if UNITY_EDITOR
            if (!Application.isPlaying) { Object.DestroyImmediate(item); return; }
#endif
            Object.Destroy(item);
        }
    }
}
