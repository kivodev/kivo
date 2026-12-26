using System;
using System.Collections.Generic;
using UnityEngine;
using UnityEngine.UI;

namespace Kivo.VR
{
    // All positions are in panel pixels, measured from the upper left.
    internal sealed class Panel
    {
        public const int Width = 1440, Height = 860;
        public static Color Ink => Hex(0x0d0e12);
        public static Color Muted => Hex(0xb5bac6);
        public static Color Accent => Hex(0x8b9cff);
        public static Color Tile => Hex(0x262a34);
        public static Color Hex(int rgb) => new Color32((byte)(rgb >> 16), (byte)(rgb >> 8), (byte)rgb, 255);
        readonly Font font = Resources.GetBuiltinResource<Font>("LegacyRuntime.ttf");
        readonly Sprite tile;
        readonly RectTransform canvas, wing;
        RectTransform container;
        public const int RailWidth=302;
        public bool HasRail => wing.gameObject.activeSelf;
        public bool Navigating { get; private set; }
        Target focus;
        readonly List<Target> targets = new();
        public Transform Root => canvas;
        public bool Visible { get => canvas.gameObject.activeSelf; set => canvas.gameObject.SetActive(value); }

        sealed class Target
        {
            public Rect rect;
            public Image background;
            public Color normal;
            public Action<float> select;
            public bool vertical, side;
            public Vector2 Center => rect.center - (side ? Vector2.right*(RailWidth+28) : Vector2.zero);
            public Action hover;
            public Action<int> adjust;
        }

        public Panel(Transform parent, Camera camera)
        {
            var go = new GameObject("Kivo", typeof(RectTransform), typeof(Canvas));
            canvas = (RectTransform)go.transform;
            canvas.SetParent(parent, false);
            canvas.localPosition = new Vector3(0, .017f, 1.52f);
            canvas.localScale = Vector3.one * .00125f;
            canvas.sizeDelta = new Vector2(Width, Height);
            var surface = go.GetComponent<Canvas>();
            surface.renderMode = RenderMode.WorldSpace;
            surface.worldCamera = camera;
            container=canvas;
            wing=(RectTransform)new GameObject("Navigation",typeof(RectTransform)).transform;
            wing.SetParent(canvas,false);
            wing.pivot=new Vector2(1,.5f);
            wing.sizeDelta=new Vector2(RailWidth,Height);
            wing.localPosition=new Vector3(-Width/2-24,0,0);
            wing.localRotation=Quaternion.Euler(0,-31,0);
            wing.gameObject.SetActive(false);
            var texture = new Texture2D(32, 32, TextureFormat.RGBA32, false);
            for (int y = 0; y < 32; y++)
                for (int x = 0; x < 32; x++)
                {
                    var p = new Vector2(Mathf.Max(0, Mathf.Abs(x-15.5f)-2), Mathf.Max(0, Mathf.Abs(y-15.5f)-2));
                    texture.SetPixel(x, y, new Color(1, 1, 1, Mathf.Clamp01(14-p.magnitude)));
                }
            texture.wrapMode = TextureWrapMode.Clamp;
            texture.Apply(false, true);
            tile = Sprite.Create(texture, new Rect(0,0,32,32), Vector2.one*.5f, 100, 0, SpriteMeshType.FullRect, Vector4.one*15);
        }

        public void Clear()
        {
            targets.Clear();
            focus=null;
            wing.gameObject.SetActive(false);
            ClearChildren(wing);
            ClearChildren(canvas);
        }

        void ClearChildren(Transform parent)
        {
            foreach (Transform child in parent)
            {
                if (child==wing) continue;
                child.gameObject.SetActive(false);
                UnityEngine.Object.Destroy(child.gameObject);
            }
        }

        public void Sidebar(Action compose)
        {
            container=wing;
            wing.gameObject.SetActive(true);
            try { compose(); }
            finally { container=canvas; }
        }

        T Add<T>(float x, float y, float w, float h) where T : Graphic
        {
            var go = new GameObject(typeof(T).Name, typeof(RectTransform), typeof(T));
            var item = go.GetComponent<T>();
            var rect = item.rectTransform;
            rect.SetParent(container, false);
            rect.anchorMin = rect.anchorMax = rect.pivot = new Vector2(0,1);
            rect.anchoredPosition = new Vector2(x, -y);
            rect.sizeDelta = new Vector2(w,h);
            item.raycastTarget = false;
            return item;
        }

        public Image Box(float x, float y, float w, float h, Color color)
        {
            var image = Add<Image>(x,y,w,h);
            image.sprite = tile;
            image.type = Image.Type.Sliced;
            if (h<30) image.pixelsPerUnitMultiplier=30f/Mathf.Max(1,h);
            image.color = color;
            return image;
        }

        public RawImage Art(float x, float y, float w, float h)
        {
            var image = Add<RawImage>(x,y,w,h);
            image.enabled = false;
            return image;
        }

        public Text Label(string value, float x, float y, float w, float h, int size = 34,
            Color? color = null, TextAnchor align = TextAnchor.MiddleLeft, bool bold = false)
        {
            var label = Add<Text>(x,y,w,h);
            label.font = font;
            label.fontSize = size;
            label.text = value;
            label.supportRichText = false;
            label.color = color ?? Color.white;
            label.alignment = align;
            label.fontStyle = bold ? FontStyle.Bold : FontStyle.Normal;
            label.resizeTextForBestFit = true;
            label.resizeTextMaxSize = size;
            label.resizeTextMinSize = Mathf.Min(24, size);
            return label;
        }

        public Image Area(float x,float y,float w,float h,Color color,Action<float> hit,bool vertical=false,Action hover=null,Action<int> adjust=null)
        {
            var bg = Box(x,y,w,h,color);
            targets.Add(new Target { rect = new Rect(x,y,w,h), normal = color, background = bg, select = hit, vertical=vertical, hover=hover, adjust=adjust, side=container==wing });
            return bg;
        }

        public Text Button(string value, float x, float y, float w, Action hit, bool primary = false, float h = 78)
        {
            Area(x,y,w,h,primary ? Accent : Tile, _ => hit());
            return Label(value, x+8,y+2,w-16,h-4,31,primary ? Ink : Color.white,TextAnchor.MiddleCenter,true);
        }

        public void BeginFrame()
        {
            foreach (var target in targets) target.background.color = target.normal;
        }

        void Highlight(Target target)
        {
            target.background.color=Color.Lerp(target.normal,Color.white,.28f);
            target.hover?.Invoke();
        }

        public void Prefer(Image element)
        {
            if (Navigating) focus=targets.Find(t=>t.background==element);
        }

        public void Navigate(Vector2 dir, bool submit)
        {
            if (!Visible) return;
            Navigating=true;
            if (focus!=null && (!focus.background || !focus.background.isActiveAndEnabled)) focus=null;
            if (focus?.adjust!=null && dir.x!=0)
            {
                var rect=focus.rect;
                focus.adjust(dir.x>0?1:-1);
                focus=targets.Find(t=>t.rect==rect && !t.side);
                return;
            }
            Target best=null;
            float score=float.PositiveInfinity;
            foreach (var t in targets)
            {
                if (!t.background.isActiveAndEnabled || t.vertical) continue;
                if (focus==null)
                {
                    if (!t.side) { best=t; break; }
                    continue;
                }
                var v=t.Center-focus.Center;
                float along=Vector2.Dot(v,dir);
                if (along<=1) continue;
                float cross=Mathf.Abs(v.x*dir.y-v.y*dir.x);
                if (dir.y!=0 && t.side!=focus.side) continue;
                if (dir.x!=0 && cross>Mathf.Max(focus.rect.height,t.rect.height)*.65f && t.side==focus.side) continue;
                float cost=along+cross*3;
                if (cost<score) { score=cost; best=t; }
            }
            if (best!=null) focus=best;
            if (focus==null) return;
            Highlight(focus);
            if (submit && focus.adjust==null) focus.select(.5f);
        }

        public bool Point(Ray ray, bool pressed, out Vector3 end)
        {
            end=ray.GetPoint(1.5f);
            if (!Visible) return false;
            if (pressed) Navigating=false;
            if (Navigating) return false;
            if (Hit(canvas,Width,ray,pressed,ref end)) return true;
            return HasRail && Hit(wing,RailWidth,ray,pressed,ref end);
        }

        public void UsePointer() => Navigating=false;

        bool Hit(RectTransform plane,int width,Ray ray,bool pressed,ref Vector3 end)
        {
            if (!new Plane(plane.forward,plane.position).Raycast(ray,out float distance)) return false;
            var p=plane.InverseTransformPoint(ray.GetPoint(distance));
            var pixel=new Vector2(p.x+width*plane.pivot.x,Height/2-p.y);
            if (pixel.x<0 || pixel.y<0 || pixel.x>width || pixel.y>Height) return false;
            end=ray.GetPoint(Mathf.Max(0,distance-.02f));
            foreach (var target in targets)
            {
                if (target.side!=(plane==wing) || !target.background.isActiveAndEnabled || !target.rect.Contains(pixel)) continue;
                focus=target;
                Highlight(target);
                if (pressed) target.select(target.vertical ? (pixel.y-target.rect.y)/target.rect.height : (pixel.x-target.rect.x)/target.rect.width);
                return true;
            }
            return false;
        }
    }
}
