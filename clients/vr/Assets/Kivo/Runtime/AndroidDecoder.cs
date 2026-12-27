#if UNITY_ANDROID && !UNITY_EDITOR
using System;
using UnityEngine;

namespace Kivo.VR
{
    internal sealed class AndroidDecoder : IDecoder
    {
        AndroidJavaObject video;
        Texture2D frame;
        float volume;
        readonly bool withoutAudio;

        public AndroidDecoder(bool withoutAudio) => this.withoutAudio = withoutAudio;

        public long Position { get; private set; }
        public Texture Picture => frame;

        public void Open(Uri source, long positionMs, bool pause)
        {
            Dispose();
            Position=positionMs;
            using var unity=new AndroidJavaClass("com.unity3d.player.UnityPlayer");
            using var activity=unity.GetStatic<AndroidJavaObject>("currentActivity");
            using var context=activity.Call<AndroidJavaObject>("getApplicationContext");
            video=new AndroidJavaObject("watch.kivo.vr.KivoVideo",context,source.AbsoluteUri,positionMs,pause,volume,withoutAudio);
        }

        public MediaState Poll()
        {
            var state=(MediaState)video.Call<int>("state");
            if (state!=MediaState.Ready && state!=MediaState.Opening) return state;
            if (state==MediaState.Ready) Position=video.Call<long>("position");
            // The first picture after a jump shows before the clock starts moving.
            using var buffer=video.Call<AndroidJavaObject>("acquire");
            if (buffer==null) return state;
            int w=video.Get<int>("outputWidth"), h=video.Get<int>("outputHeight");
            if (!frame || frame.width!=w || frame.height!=h)
            {
                if (frame) UnityEngine.Object.Destroy(frame);
                frame=new Texture2D(w,h,TextureFormat.RGBA32,false) { wrapMode=TextureWrapMode.Clamp };
                Debug.Log($"KivoVideo uploading {w}x{h}");
            }
            frame.LoadRawTextureData(AndroidJNI.GetDirectByteBuffer(buffer.GetRawObject()));
            frame.Apply(false,false);
            return state;
        }

        public void Seek(long ms,bool exact) => video.Call("seek",ms,exact);
        public void Pause(bool pause) => video?.Call("pause",pause);
        public void Volume(int percent)
        {
            volume=percent/100f;
            video?.Call("volume",volume);
        }
        public void Dispose()
        {
            video?.Call("close");
            video?.Dispose();
            video=null;
            if (frame) UnityEngine.Object.Destroy(frame);
            frame=null;
        }
    }
}
#endif
