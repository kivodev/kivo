#if UNITY_ANDROID && !UNITY_EDITOR
using System;
using UnityEngine;
using UnityEngine.Video;

namespace Kivo.VR
{
    // Keep video frames on the device. No CPU readback in the headset render loop.
    internal sealed class AndroidDecoder : IDecoder
    {
        VideoPlayer video;
        bool paused;
        float volume;
        MediaState state;
        long start;
        public long Position => state == MediaState.Ready ? Math.Max(0,(long)(video.time*1000)) : start;
        public Texture Picture => video ? video.texture : null;

        public void Open(Uri source, long positionMs, bool pause)
        {
            Dispose();
            paused = pause;
            start = positionMs;
            state = MediaState.Opening;
            video = new GameObject("Movie").AddComponent<VideoPlayer>();
            video.playOnAwake = false;
            video.source = VideoSource.Url;
            video.renderMode = VideoRenderMode.APIOnly;
            video.audioOutputMode = VideoAudioOutputMode.Direct;
            video.controlledAudioTrackCount = 1;
            video.skipOnDrop = true;
            video.isLooping = false;
            video.prepareCompleted += Prepared;
            video.errorReceived += Error;
            video.loopPointReached += End;
            video.url = source.AbsoluteUri;
            video.Prepare();
        }

        void Prepared(VideoPlayer sender)
        {
            if (sender != video) return;
            if (video.audioTrackCount > 0) video.SetDirectAudioVolume(0,volume);
            if (start > 0 && !video.canSetTime) { state=MediaState.Failed; return; }
            if (start > 0) video.time = start/1000.0;
            state=MediaState.Ready;
            if (!paused) video.Play();
        }

        void Error(VideoPlayer sender,string message) { if (sender == video) state=MediaState.Failed; }
        void End(VideoPlayer sender) { if (sender == video) state=MediaState.Ended; }
        public void Seek(long ms)
        {
            if (!video.canSetTime) { state=MediaState.Failed; return; }
            video.time=ms/1000.0;
        }
        public void Pause(bool pause)
        {
            paused=pause;
            if (state!=MediaState.Ready) return;
            if (pause) video.Pause();
            else video.Play();
        }
        public void Volume(int percent)
        {
            volume=percent/100f;
            if (video && video.isPrepared && video.audioTrackCount>0) video.SetDirectAudioVolume(0,volume);
        }
        public MediaState Poll() => state;

        public void Dispose()
        {
            if (!video) return;
            video.prepareCompleted -= Prepared;
            video.errorReceived -= Error;
            video.loopPointReached -= End;
            video.Stop();
            UnityEngine.Object.Destroy(video.gameObject);
            video=null;
        }
    }
}
#endif
