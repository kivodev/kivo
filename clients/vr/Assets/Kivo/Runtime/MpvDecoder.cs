using System;
using System.Globalization;
using System.Runtime.InteropServices;
using System.Threading;
using UnityEngine;
using static System.Runtime.InteropServices.CallingConvention;

namespace Kivo.VR
{
    internal enum MediaState { Opening, Ready, Ended, Failed, AudioStalled, TimedOut, OutputBlocked, Lost }

    internal interface IDecoder : IDisposable
    {
        void Open(Uri source, long positionMs, bool paused);
        void Seek(long positionMs, bool exact);
        void Pause(bool paused);
        void Volume(int percent);
        MediaState Poll();
        long Position { get; }
        Texture Picture { get; }
    }

    // Windows x64, libmpv client API 2. Software presentation keeps Unity's
    // graphics device independent of the decoder's D3D11 device.
    internal sealed class MpvDecoder : IDecoder
    {
        const string Dll = "libmpv-2";
        [StructLayout(LayoutKind.Sequential)]
        struct Parameter
        {
            public int type;
            public IntPtr data;
            public Parameter(int type, IntPtr data) { this.type = type; this.data = data; }
        }

        [StructLayout(LayoutKind.Sequential)]
        struct Event { public int id, error; public ulong user; public IntPtr data; }

        [DllImport(Dll, CallingConvention = Cdecl)] static extern IntPtr mpv_create();
        [DllImport(Dll, CallingConvention = Cdecl)] static extern int mpv_initialize(IntPtr h);
        [DllImport(Dll, CallingConvention = Cdecl)] static extern int mpv_set_option_string(IntPtr h, string key, string value);
        [DllImport(Dll, CallingConvention = Cdecl)] static extern int mpv_set_property_string(IntPtr h, string key, string value);
        [DllImport(Dll, CallingConvention = Cdecl)] static extern int mpv_get_property(IntPtr h, string key, int type, out double number);
        [DllImport(Dll, CallingConvention = Cdecl)] static extern IntPtr mpv_wait_event(IntPtr h, double timeout);
        [DllImport(Dll, CallingConvention = Cdecl)] static extern int mpv_command_async(IntPtr h, ulong tag, [In] string[] arguments);
        [DllImport(Dll, CallingConvention = Cdecl)] static extern void mpv_terminate_destroy(IntPtr h);
        [DllImport(Dll, CallingConvention = Cdecl)] static extern int mpv_render_context_create(out IntPtr c, IntPtr h, Parameter[] args);
        [DllImport(Dll, CallingConvention = Cdecl)] static extern ulong mpv_render_context_update(IntPtr c);
        [DllImport(Dll, CallingConvention = Cdecl)] static extern int mpv_render_context_render(IntPtr c, Parameter[] args);
        [DllImport(Dll, CallingConvention = Cdecl)] static extern void mpv_render_context_free(IntPtr c);

        IntPtr handle, context;
        Texture2D texture;
        Thread worker;
        volatile bool closing, fresh, failed;
        IntPtr pixels;
        MediaState state;
        long position;
        public long Position => position;
        public Texture Picture => texture;

        static void Check(int result)
        {
            if (result < 0) throw new InvalidOperationException("Video decoder unavailable.");
        }

        public MpvDecoder()
        {
            handle = mpv_create();
            if (handle == IntPtr.Zero) throw new InvalidOperationException();
            try
            {
                void Option(string name, string value) => Check(mpv_set_option_string(handle, name, value));
                Option("config", "no");
                Option("terminal", "no");
                Option("vo", "libmpv");
                Option("hwdec", "auto-copy");
                Option("sub-auto", "no");
                Option("sid", "no");
                Option("ytdl", "no");
                Option("tls-verify", "yes");
                Check(mpv_initialize(handle));
                var sw = Marshal.StringToHGlobalAnsi("sw");
                try { Check(mpv_render_context_create(out context, handle, new[] { new Parameter(1, sw), default })); }
                finally { Marshal.FreeHGlobal(sw); }
            }
            catch { Dispose(); throw; }
        }

        static string Seconds(long ms) => (ms / 1000.0).ToString("0.000", CultureInfo.InvariantCulture);
        public void Open(Uri source, long positionMs, bool paused)
        {
            StopFrames();
            while (Marshal.ReadInt32(mpv_wait_event(handle, 0)) != 0) { }
            position = positionMs;
            state = MediaState.Opening;
            Pause(paused);
            Check(mpv_command_async(handle, 1, new[] { "loadfile", source.AbsoluteUri, "replace", "-1",
                "start=" + Seconds(positionMs), null }));
        }
        public void Seek(long positionMs, bool exact)
        {
            position = positionMs;
            Check(mpv_command_async(handle, 2, new[] { "seek", Seconds(positionMs), exact ? "absolute+exact" : "absolute+keyframes", null }));
        }
        public void Pause(bool paused) => Check(mpv_set_property_string(handle, "pause", paused ? "yes" : "no"));
        public void Volume(int percent) => Check(mpv_set_property_string(handle, "volume", percent.ToString(CultureInfo.InvariantCulture)));

        public MediaState Poll()
        {
            for (int i = 0; i < 64; i++)
            {
                var e = Marshal.PtrToStructure<Event>(mpv_wait_event(handle, 0));
                if (e.id == 0) break;
                if (e.id == 8) state = MediaState.Ready;
                if (e.id == 5 && e.error < 0) state = MediaState.Failed;
                if (e.id != 7) continue;
                int reason = Marshal.ReadInt32(e.data);
                if (reason == 0) state = MediaState.Ended;
                if (reason == 4) state = MediaState.Failed;
            }
            if (failed) return MediaState.Failed;
            if (state != MediaState.Ready) return state;
            if (mpv_get_property(handle, "time-pos", 5, out var time) >= 0) position = (long)(time * 1000);
            if (worker == null && mpv_get_property(handle, "dwidth", 5, out var w) >= 0 &&
                mpv_get_property(handle, "dheight", 5, out var h) >= 0 && w > 0 && h > 0)
            {
                var scale = Math.Min(1, Math.Min(2560 / w, 1440 / h));
                int width = Math.Max(1, (int)(w * scale)), height = Math.Max(1, (int)(h * scale));
                texture = new Texture2D(width, height, TextureFormat.RGBA32, false);
                pixels = Marshal.AllocHGlobal(width * height * 4);
                worker = new Thread(() => Render(width, height)) { IsBackground = true };
                worker.Start();
            }
            if (fresh)
            {
                texture.LoadRawTextureData(pixels, texture.width * texture.height * 4);
                fresh = false;
                texture.Apply(false);
            }
            return state;
        }

        // A single-slot mailbox. Never let a late frame block the headset render loop.
        void Render(int width, int height)
        {
            var size = Marshal.AllocHGlobal(24);
            var format = Marshal.StringToHGlobalAnsi("rgb0");
            try
            {
                Marshal.WriteInt32(size, width);
                Marshal.WriteInt32(size, 4, height);
                Marshal.WriteInt64(size, 8, width * 4);
                Marshal.WriteInt32(size, 16, 0);
                var args = new[] { new Parameter(17, size), new Parameter(18, format),
                    new Parameter(19, size + 8), new Parameter(20, pixels), new Parameter(12, size + 16), default };
                while (!closing)
                {
                    if (fresh || (mpv_render_context_update(context) & 1) == 0) { Thread.Sleep(3); continue; }
                    if (mpv_render_context_render(context, args) < 0) { failed = true; break; }
                    fresh = true;
                }
            }
            finally { Marshal.FreeHGlobal(size); Marshal.FreeHGlobal(format); }
        }

        void StopFrames()
        {
            closing = true;
            worker?.Join();
            worker = null;
            closing = fresh = failed = false;
            Marshal.FreeHGlobal(pixels);
            pixels = IntPtr.Zero;
            if (texture) UnityEngine.Object.Destroy(texture);
            texture = null;
        }
        public void Dispose()
        {
            StopFrames();
            if (context != IntPtr.Zero) mpv_render_context_free(context);
            if (handle != IntPtr.Zero) mpv_terminate_destroy(handle);
            handle = context = IntPtr.Zero;
        }
    }
}
