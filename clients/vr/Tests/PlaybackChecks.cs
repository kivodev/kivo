using System;
using System.Net;
using System.Net.Http;
using System.Threading;
using System.Threading.Tasks;
using Kivo.VR;

// Stand-ins for running the playback state machine without the Unity editor or native output.
namespace UnityEngine
{
    public class Texture { public static implicit operator bool(Texture value) => value != null; }
    public static class Time { public static float unscaledTime; }
    public static class Debug { public static void LogWarning(string message) => Console.WriteLine(message); }
    public static class Mathf { public static int Clamp(int n,int min,int max) => Math.Max(min,Math.Min(max,n)); }
    public static class Object { public static void Destroy(Texture texture) => throw new NotSupportedException(); }
    public enum TextureFormat { RGBA32 }
    public class Texture2D : Texture
    {
        public int width, height;
        public Texture2D(int w,int h,TextureFormat format,bool mip) => throw new NotSupportedException();
        public void LoadRawTextureData(IntPtr data,int length) => throw new NotSupportedException();
        public void Apply(bool mip) => throw new NotSupportedException();
    }
}

sealed class PlaybackChecks : HttpMessageHandler
{
    sealed class Decoder : IDecoder
    {
        public MediaState State;
        public long Position { get; set; }
        public UnityEngine.Texture Picture => null;
        public Uri Source;
        public int VolumePercent;
        public bool Closed, Muted, Exact;
        public int Jumps;
        public void Open(Uri source,long ms,bool pause) { Source=source; Position=ms; }
        public MediaState Poll() => State;
        public void Volume(int percent) => VolumePercent=percent;
        public void Pause(bool pause) { }
        public void Seek(long ms,bool exact) { Position=ms; Exact=exact; Jumps++; }
        public void Dispose() => Closed=true;
    }

    int starts, fallbacks, stops;
    protected override Task<HttpResponseMessage> SendAsync(HttpRequestMessage request,CancellationToken token)
    {
        string result="";
        if (request.RequestUri.AbsolutePath.EndsWith("/plays"))
        {
            starts++;
            result="{id:'p',startMs:12000,delivery:'file',durationMs:60000,parts:[{url:'a',durationMs:10000},{url:'b',durationMs:50000}]}";
        }
        else if (request.RequestUri.AbsolutePath.EndsWith("/stop")) stops++;
        else if (request.RequestUri.AbsolutePath.EndsWith("/fallback")) fallbacks++;
        return Task.FromResult(new HttpResponseMessage(HttpStatusCode.OK) { Content=new StringContent(result) });
    }

    static void Expect(bool value,string message)
    {
        if (!value) throw new Exception(message);
    }

    public static async Task Run()
    {
        var server=new PlaybackChecks();
        using var api=new KivoApi("https://media.example",handler:server);
        Decoder current=null;
        int opens=0;
        var play=new Playback(api,muted=>{ opens++; return current=new Decoder { Muted=muted }; },64);
        await play.Start(new Selection { workId="movie" });
        play.Tick();
        Expect(!play.Playing && play.Loading,"Room lights while opening");
        play.Pause(true);
        UnityEngine.Time.unscaledTime+=82;
        play.Tick();
        play.Pause(false);
        play.Tick();
        Expect(play.Error==null && opens==1 && !play.Playing,"Long pause during startup");
        current.State=MediaState.Ready;
        current.Position=8500;
        play.Tick();
        Expect(play.Playing && play.Position==18500,"Ready on second part");
        current.State=MediaState.Opening;
        play.Tick();
        Expect(!play.Playing && play.Loading,"Rebuffering after first frame");
        var first=current;
        current.State=MediaState.AudioStalled;
        play.Tick();
        Expect(first.Closed && opens==2 && !current.Muted && play.RetryingAudio &&
            current.Position==8500 && current.Source==first.Source && current.VolumePercent==64,"Retry audio in place");
        current.State=MediaState.AudioStalled;
        play.Tick();
        play.Tick();
        Expect(play.AudioBlocked && !play.Playing && current.Closed && opens==2,"Wait for explicit choice");
        play.RestartAudio(true);
        current.State=MediaState.Ready;
        play.Tick();
        Expect(current.Muted && play.Playing && play.Position==18500,"Continue without audio");
        play.RestartAudio(false);
        Expect(!current.Muted && current.Position==8500,"Restore sound");
        int before=opens;
        current.State=MediaState.OutputBlocked;
        play.Tick();
        Expect(play.AudioBlocked && !play.RetryingAudio && opens==before && current.Closed,
            "Independent output stall during retry must not loop");
        play.RestartAudio(false);
        current.State=MediaState.Ready;
        current.Position=21500;
        play.Tick();
        current.State=MediaState.OutputBlocked;
        play.Tick();
        Expect(play.AudioBlocked && opens==before+1 && current.Closed && play.Position==31500,
            "Confirmed mixer stall skips automatic audio retry even after playback recovered");
        play.RestartAudio(true);
        Expect(current.Muted && current.Position==21500,"Bypass frozen output at the latest position");
        current.State=MediaState.Ready;
        play.Tick();
        play.Seek(34000);
        Expect(current.Jumps==1 && current.Exact && play.Position==34000 && play.Loading,"First skip goes at once");
        current.State=MediaState.Opening;
        play.Seek(play.Position+10000);
        play.Tick();
        play.Seek(play.Position+10000);
        play.Tick();
        Expect(current.Jumps==1 && play.Position==54000,"Skips during a jump add up without fetching");
        current.State=MediaState.Ready;
        current.Position=24100;
        play.Tick();
        Expect(play.Position==54000 && play.Loading,"The bar never falls back to an earlier jump");
        UnityEngine.Time.unscaledTime+=.3f;
        play.Tick();
        Expect(current.Jumps==2 && current.Position==44000,"Only the last place is fetched");
        play.Tick();
        Expect(play.Playing && play.Position==54000,"Playing from the last place");
        play.Seek(40000,false);
        Expect(!current.Exact,"A drag settles for a keyframe");
        play.Seek(5000);
        UnityEngine.Time.unscaledTime+=.3f;
        play.Tick();
        Expect(current.Source.AbsoluteUri.EndsWith("/a") && current.Position==5000,"Jump into an earlier part");
        play.Tick();
        current.State=MediaState.TimedOut;
        play.Tick();
        Expect(play.Error?.Contains("timed out")==true && !play.Playing,"Timeout classification");
        Expect(server.starts==1 && server.fallbacks==0 && server.stops==1,"One play, no transcodes, one stop");
        Console.WriteLine("Passed pause, rebuffer, skipping, audio recovery, muted playback and timeout checks.");
    }
}
