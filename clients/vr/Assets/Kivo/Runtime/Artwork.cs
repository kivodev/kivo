using System;
using System.Collections.Generic;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using UnityEngine;
using UnityEngine.UI;
using WebP;

namespace Kivo.VR
{
    public sealed partial class Cinema
    {
        readonly Dictionary<string,Texture2D> artwork=new();
        readonly Dictionary<string,Task<Texture2D>> requests=new();
        readonly LinkedList<string> recent=new();
        readonly SemaphoreSlim slots=new(4);
        CancellationTokenSource artSession=new();
        bool decodedArt,artFailure;

        void ClearArt()
        {
            artSession.Cancel();
            artSession.Dispose();
            artSession=new CancellationTokenSource();
            foreach(var value in artwork.Values) Destroy(value);
            artwork.Clear();
            requests.Clear();
            recent.Clear();
        }

        void Poster(JToken work,int x,int y,int w,int h)
        {
            var placeholder=panel.Label(Title(work),x,y,w,h,34,Panel.Muted,TextAnchor.MiddleCenter);
            Fill(panel.Art(x,y,w,h),placeholder,work,()=>true);
        }

        async void Fill(RawImage view,Text fallback,JToken work,Func<bool> current)
        {
            var images=work["images"];
            var id=(string)images?["poster"]?["id"] ?? (string)images?["still"]?["id"] ?? (string)images?["backdrop"]?["id"];
            if (string.IsNullOrEmpty(id)) return;
            var cancel=page.Token;
            try
            {
                if (!artwork.TryGetValue(id,out var texture))
                {
                    if (!requests.TryGetValue(id,out var request))
                        requests[id]=request=LoadCover(id,artSession.Token);
                    texture=await request;
                }
                if (cancel.IsCancellationRequested || !view || !texture || !current()) return;
                recent.Remove(id);
                recent.AddFirst(id);
                var size=view.rectTransform.sizeDelta;
                float ratio=(float)texture.width/texture.height/(size.x/size.y);
                float w=Mathf.Min(1f,1f/ratio),h=Mathf.Min(1f,ratio);
                view.uvRect=new Rect((1-w)*.5f,(1-h)*.5f,w,h);
                view.texture=texture;
                view.enabled=true;
                fallback.enabled=false;
            }
            catch(OperationCanceledException) { }
            catch(Exception e)
            {
                if (artFailure) return;
                artFailure=true;
                Debug.LogWarning("Kivo artwork unavailable: "+e.GetType().Name);
            }
        }

        async Task<Texture2D> LoadCover(string id,CancellationToken cancel)
        {
            await Task.Yield();
            await slots.WaitAsync(cancel);
            try
            {
                var bytes=await api.Artwork(id,cancel);
                int width=0,height=0;
                var pixels=await Task.Run(()=>
                {
                    Texture2DExt.GetWebPDimensions(bytes,out width,out height);
                    if (width<1 || height<1 || (long)width*height>40000000) throw new FormatException();
                    int bound=Math.Min(width,Math.Max(1,Math.Min(360,540*width/height)));
                    return Texture2DExt.LoadRGBAFromWebP(bytes,ref width,ref height,false,out _,
                        Texture2DExt.ScaleToWidth(bound));
                },cancel);
                cancel.ThrowIfCancellationRequested();
                var tex=new Texture2D(width,height,TextureFormat.RGBA32,false) { wrapMode=TextureWrapMode.Clamp };
                tex.LoadRawTextureData(pixels);
                tex.Apply(false,true);
                artwork[id]=tex;
                recent.AddFirst(id);
                if (recent.Count>56)
                {
                    var key=recent.Last.Value;
                    recent.RemoveLast();
                    Destroy(artwork[key]);
                    artwork.Remove(key);
                }
                if (!decodedArt) { Debug.Log("Kivo artwork decoded"); decodedArt=true; }
                return tex;
            }
            finally
            {
                slots.Release();
                if (!cancel.IsCancellationRequested) requests.Remove(id);
            }
        }
    }
}
