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
        public static Color Ink => Hex(0x0c1020);
        public static Color Muted => Hex(0xbabfd7);
        public static Color Accent => Hex(0x8bdcd5);
        public static Color Tile => Hex(0x202a40);
        public static Color Hex(int rgb) => new Color32((byte)(rgb >> 16), (byte)(rgb >> 8), (byte)rgb, 255);
        readonly Font font = Resources.GetBuiltinResource<Font>("LegacyRuntime.ttf");
        readonly Sprite tile;
        readonly RectTransform canvas;
        readonly List<Target> targets = new();
        public Transform Root => canvas;
        public bool Visible { get => canvas.gameObject.activeSelf; set => canvas.gameObject.SetActive(value); }

        sealed class Target
        {
            public Rect rect;
            public Image background;
            public Color normal;
            public Action<float> select;
            public bool vertical;
            public Action hover;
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
            foreach (Transform child in canvas)
            {
                child.gameObject.SetActive(false);
                UnityEngine.Object.Destroy(child.gameObject);
            }
        }

        T Add<T>(float x, float y, float w, float h) where T : Graphic
        {
            var go = new GameObject(typeof(T).Name, typeof(RectTransform), typeof(T));
            var item = go.GetComponent<T>();
            var rect = item.rectTransform;
            rect.SetParent(canvas, false);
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

        public Image Area(float x,float y,float w,float h,Color color,Action<float> hit,bool vertical=false,Action hover=null)
        {
            var bg = Box(x,y,w,h,color);
            targets.Add(new Target { rect = new Rect(x,y,w,h), normal = color, background = bg, select = hit });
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

        public bool Point(Ray ray, bool pressed, out Vector3 end)
        {
            end = ray.GetPoint(1.5f);
            if (!Visible || !new Plane(canvas.forward, canvas.position).Raycast(ray,out float distance)) return false;
            var p = canvas.InverseTransformPoint(ray.GetPoint(distance));
            var pixel = new Vector2(p.x + Width/2, Height/2 - p.y);
            if (pixel.x < 0 || pixel.y < 0 || pixel.x > Width || pixel.y > Height) return false;
            end = ray.GetPoint(Mathf.Max(0,distance-.02f));
            foreach (var target in targets)
            {
                if (!target.background.isActiveAndEnabled || !target.rect.Contains(pixel)) continue;
                target.background.color = Color.Lerp(target.normal, Color.white,.27f);
                target.hover?.Invoke();
                if (pressed) target.select(target.vertical ? (pixel.y-target.rect.y)/target.rect.height : (pixel.x-target.rect.x)/target.rect.width);
                return true;
            }
            return false;
        }
    }
}
