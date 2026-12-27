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
        Target focus, first; // First is where a controller lands on a new page.
        Image last; // Back, which it lands on only when there is nothing else.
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
            public Action<float> aim;
            public Action<float,bool> drag; // Every frame while held, then once more, true, on letting go.
            public bool solid; // Only stops the pointer.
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
            // A slider redraws its page as it moves. The drag carries on with the one drawn in its place.
            if (held!=null) { resume=held.rect; held=null; }
            targets.Clear();
            floor=0;
            popup=null;
            Dismiss=null;
            focus=first=null;
            last=null;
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
            targets.RemoveAll(t=>t.side);
            ClearChildren(wing);
            container=wing;
            wing.gameObject.SetActive(true);
            try { compose(); }
            finally { container=canvas; }
        }

        // A surface that stops the pointer, so a near miss does nothing.
        public void Solid(float x,float y,float w,float h,Color color)
        {
            Area(x,y,w,h,color,null);
            targets[targets.Count-1].solid=true;
        }

        // A menu over the page. While it is open nothing under it answers, and a press outside closes it.
        public void Popup(Action compose)
        {
            Dismiss?.Invoke();
            var opener=focus;
            floor=targets.Count;
            popup=Layer(compose);
            focus=Navigating?targets.Find(t=>targets.IndexOf(t)>=floor && !t.solid):null;
            Dismiss=()=>
            {
                var layer=popup;
                popup=null;
                Dismiss=null;
                floor=0;
                Discard(layer);
                focus=opener;
            };
        }
        int floor;
        GameObject popup;
        public Action Dismiss { get; private set; }

        public void Discard(GameObject layer)
        {
            if (!layer) return;
            targets.RemoveAll(t=>t.background.transform.IsChildOf(layer.transform));
            layer.SetActive(false);
            UnityEngine.Object.Destroy(layer);
        }

        // Everything composed here shows and hides as one.
        public GameObject Layer(Action compose)
        {
            var layer=(RectTransform)new GameObject("Layer",typeof(RectTransform)).transform;
            layer.SetParent(canvas,false);
            layer.sizeDelta=new Vector2(Width,Height);
            container=layer;
            try { compose(); }
            finally { container=canvas; }
            return layer.gameObject;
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

        public Image Area(float x,float y,float w,float h,Color color,Action<float> hit,bool vertical=false,Action hover=null,Action<int> adjust=null,Action<float> aim=null,Action<float,bool> drag=null)
        {
            var bg = Box(x,y,w,h,color);
            targets.Add(new Target { rect = new Rect(x,y,w,h), normal = color, background = bg, select = hit, vertical=vertical, hover=hover, adjust=adjust, aim=aim, drag=drag, side=container==wing });
            if (drag!=null && resume==targets[targets.Count-1].rect) { held=targets[targets.Count-1]; resume=null; }
            return bg;
        }

        public Text Button(string value, float x, float y, float w, Action hit, bool primary = false, float h = 78)
        {
            Area(x,y,w,h,primary ? Accent : Tile, _ => hit());
            if (primary) first??=targets[targets.Count-1];
            return Label(value, x+8,y+2,w-16,h-4,31,primary ? Ink : Color.white,TextAnchor.MiddleCenter,true);
        }

        public void BeginFrame()
        {
            Stirred=false;
            if (!Navigating) focus=null;
            foreach (var target in targets) target.background.color = target.normal;
        }

        void Highlight(Target target)
        {
            target.background.color=Color.Lerp(target.normal,Color.white,.28f);
            target.hover?.Invoke();
        }

        public void Prefer(Image element)
        {
            first=targets.Find(t=>t.background==element);
            if (Navigating) focus=first;
        }
        public void Last(Image element) => last=element;

        public bool Focused(Image element) => Navigating && Live(focus) && focus.background==element;

        static bool Live(Target t) => t!=null && t.background && t.background.isActiveAndEnabled;

        // True when it moved the focus or pressed something.
        public bool Navigate(Vector2 dir, bool submit)
        {
            if (!Visible) return false;
            if (!Live(focus)) focus=null;
            if (submit && (focus==null || !Navigating))
            {
                // A presses what is focused or pointed at, never something not yet shown as chosen.
                if (focus?.select==null || focus.adjust!=null) return false;
                focus.select(.5f);
                return true;
            }
            Navigating=true;
            if (focus?.adjust!=null && dir.x!=0)
            {
                var rect=focus.rect;
                focus.adjust(dir.x>0?1:-1);
                focus=targets.Find(t=>t.rect==rect && !t.side);
                return true;
            }
            Target best=null;
            float score=float.PositiveInfinity;
            for (int i=floor;i<targets.Count;i++)
            {
                var t=targets[i];
                if (!t.background.isActiveAndEnabled || t.vertical || t.solid) continue;
                if (focus==null)
                {
                    if (floor==0 && Live(first)) { best=first; break; }
                    if (t.side) continue;
                    best=t;
                    if (t.background==last) continue;
                    break;
                }
                var v=t.Center-focus.Center;
                float along=Vector2.Dot(v,dir);
                if (along<=1) continue;
                float cross=Mathf.Abs(v.x*dir.y-v.y*dir.x);
                if (dir.y!=0 && t.side!=focus.side) continue;
                if (dir.x!=0 && cross>Mathf.Max(focus.rect.height,t.rect.height)*.65f && t.side==focus.side) continue;
                // Up and down go to what lies over or under the focus, however wide either is.
                if (dir.y!=0 && t.side==focus.side)
                    cross=Mathf.Max(0,Mathf.Abs(v.x)-(t.rect.width+focus.rect.width)/2)+cross*.1f;
                float cost=along+cross*3;
                if (cost<score) { score=cost; best=t; }
            }
            if (best!=null) focus=best;
            if (focus==null) return false;
            Highlight(focus);
            if (submit && focus.adjust==null)
            {
                focus.select?.Invoke(.5f); // This may open another page and leave nothing focused.
                return true;
            }
            return best!=null || focus.side;
        }

        // What a held trigger is dragging, and which pointer holds it.
        Target held;
        Rect? resume;
        object holder;
        float heldFrom, heldSince, heldAt;
        public bool Dragging => held!=null;

        // The pull and release of a trigger both jerk the aim. The drag glides after the
        // pointer, and a quick press lands where it was pressed.
        void Drag(Ray ray,bool down,ref Vector3 end)
        {
            var target=held;
            if (new Plane(canvas.forward,canvas.position).Raycast(ray,out float distance))
            {
                var p=canvas.InverseTransformPoint(ray.GetPoint(distance));
                end=ray.GetPoint(Mathf.Max(0,distance-.02f));
                float to=target.vertical ? (Height/2-p.y-target.rect.y)/target.rect.height : (p.x+Width*.5f-target.rect.x)/target.rect.width;
                heldAt=Mathf.Lerp(heldAt,Mathf.Clamp01(to),1-Mathf.Exp(-Time.unscaledDeltaTime*18));
            }
            Highlight(target);
            if (down) { target.drag(Time.unscaledTime-heldSince<.18f?heldFrom:heldAt,false); return; }
            held=null;
            target.drag(Time.unscaledTime-heldSince<.25f?heldFrom:heldAt,true);
        }

        // Tracking was lost or the pointer changed: finish where the drag had got to.
        public void Release(object pointer)
        {
            if (held==null || holder!=pointer) return;
            var target=held;
            held=null;
            target.drag(heldAt,true);
        }

        public bool Point(Ray ray, bool pressed, bool down, object pointer, out Vector3 end)
        {
            end=ray.GetPoint(1.5f);
            resume=null;
            if (!Visible) { held=null; return false; }
            if (pressed) Navigating=false;
            if (Navigating) return false;
            if (held!=null)
            {
                if (holder==pointer) Drag(ray,down,ref end);
                return true;
            }
            if (Hit(canvas,Width,ray,pressed,pointer,ref end)) return true;
            if (HasRail && Hit(wing,RailWidth,ray,pressed,pointer,ref end)) return true;
            if (!pressed || Dismiss==null) return false;
            Dismiss();
            return true;
        }

        public bool Stirred { get; private set; } // Pointed at by a hand that is moving, not one at rest.
        readonly Dictionary<object,Vector2> rested=new();
        public void UsePointer() => Navigating=false;

        bool Hit(RectTransform plane,int width,Ray ray,bool pressed,object pointer,ref Vector3 end)
        {
            if (!new Plane(plane.forward,plane.position).Raycast(ray,out float distance)) return false;
            var p=plane.InverseTransformPoint(ray.GetPoint(distance));
            var pixel=new Vector2(p.x+width*plane.pivot.x,Height/2-p.y);
            if (pixel.x<0 || pixel.y<0 || pixel.x>width || pixel.y>Height) return false;
            end=ray.GetPoint(Mathf.Max(0,distance-.02f));
            if (pressed || !rested.TryGetValue(pointer,out var before) || (pixel-before).sqrMagnitude>400)
            {
                rested[pointer]=pixel;
                Stirred=true;
            }
            // Whatever was drawn last lies on top.
            for (int i=targets.Count-1;i>=floor;i--)
            {
                var target=targets[i];
                if (target.side!=(plane==wing) || !target.background.isActiveAndEnabled || !target.rect.Contains(pixel)) continue;
                if (target.solid) return true;
                focus=target;
                Highlight(target);
                float at=target.vertical ? (pixel.y-target.rect.y)/target.rect.height : (pixel.x-target.rect.x)/target.rect.width;
                target.aim?.Invoke(at);
                if (!pressed) return true;
                if (target.drag==null) { target.select(at); return true; }
                held=target;
                holder=pointer;
                heldFrom=heldAt=at;
                heldSince=Time.unscaledTime;
                target.drag(at,false);
                return true;
            }
            return false;
        }
    }
}
