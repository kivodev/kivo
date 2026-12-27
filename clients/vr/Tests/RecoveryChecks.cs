using System;
using System.Collections.Generic;
using System.Net;
using System.Net.Http;
using System.Threading;
using System.Threading.Tasks;
using Kivo.VR;
using Newtonsoft.Json.Linq;

// What the player does when the connection drops or the server has let go of a play.
sealed class RecoveryChecks : HttpMessageHandler
{
    sealed class Decoder : IDecoder
    {
        public MediaState State=MediaState.Ready;
        public long Position { get; set; }
        public UnityEngine.Texture Picture => null;
        public Uri Source;
        public bool Paused, Closed;
        public void Open(Uri source,long ms,bool pause) { Source=source; Position=ms; Paused=pause; }
        public MediaState Poll() => State;
        public void Volume(int percent) { }
        public void Pause(bool pause) => Paused=pause;
        public void Seek(long ms,bool exact) => Position=ms;
        public void Dispose() => Closed=true;
    }

    readonly List<string> asked=new();
    int plays, beat=204;
    string problem="{}";
    bool offline;
    JObject body;
    TaskCompletionSource<bool> hold;
    Decoder screen;
    int opened;

    protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request,CancellationToken token)
    {
        string path=request.RequestUri.AbsolutePath.Replace("/api/v1/","");
        asked.Add(request.Method.Method+" "+path);
        body=request.Content==null ? null : JObject.Parse(await request.Content.ReadAsStringAsync(token));
        if (hold!=null) await hold.Task;
        if (offline) throw new HttpRequestException("Offline");
        if (request.Method.Method=="PATCH") return Reply(beat,beat==204?"":problem);
        if (path!="plays" && !path.EndsWith("/fallback")) return Reply(204,"");
        long from=(long?)body["positionMs"]??0;
        return Reply(201,$"{{id:'p{++plays}',versionId:'v',startMs:{from},delivery:'stream',url:'u{plays}',durationMs:3600000}}");
    }

    static HttpResponseMessage Reply(int status,string json) => new((HttpStatusCode)status) { Content=new StringContent(json) };

    static void Expect(bool value,string message)
    {
        if (!value) throw new Exception("Recovery: "+message);
    }

    async Task<Playback> Playing(KivoApi api)
    {
        var play=new Playback(api,_=>{ opened++; return screen=new Decoder(); },50);
        await play.Start(new Selection { workId="w", subtitleTrackId="s", positionMs=600000 });
        play.Tick();
        Expect(play.Begun && play.Playing && play.Position==600000,"playing");
        asked.Clear();
        opened=0;
        return play;
    }

    public static async Task Run()
    {
        var server=new RecoveryChecks();
        using var api=new KivoApi("https://media.example",handler:server);

        var play=await server.Playing(api);
        var first=server.screen;
        first.State=MediaState.Lost;
        play.Tick();
        Expect(first.Closed && server.opened==1 && server.screen.Position==600000 && play.Error==null &&
            string.Join(",",server.asked)=="PATCH plays/p1","a dropped connection opens the same play again");
        server.screen.State=MediaState.Lost;
        play.Tick();
        Expect(play.Error.StartsWith("Can’t reach the server"),"a second drop before a picture gives up");

        play=await server.Playing(api);
        server.screen.State=MediaState.Lost;
        play.Tick();
        server.screen.State=MediaState.Ready;
        play.Tick();
        server.screen.State=MediaState.Lost;
        play.Tick();
        Expect(play.Error==null && server.opened==2,"a later drop is tried again");
        await play.Close();

        play=await server.Playing(api);
        play.Pause(true);
        server.asked.Clear();
        server.beat=404;
        UnityEngine.Time.unscaledTime+=11;
        play.Tick();
        Expect(string.Join(",",server.asked)=="PATCH plays/p3,POST plays" && server.screen.Paused && play.Error==null &&
            (string)play.Play["id"]=="p4" && play.Position==600000 && (string)server.body["versionId"]=="v" &&
            (string)server.body["subtitleTrackId"]=="s","a forgotten play starts again in place, still paused");
        server.asked.Clear();
        server.screen.State=MediaState.Lost;
        play.Tick();
        Expect(string.Join(",",server.asked)=="PATCH plays/p4,POST plays" && (string)play.Play["id"]=="p5","so does one found gone after a drop");
        await play.Close();

        server.beat=204;
        play=await server.Playing(api);
        server.beat=410;
        server.problem="{code:'playEnded',message:'Bedtime'}";
        UnityEngine.Time.unscaledTime+=11;
        play.Tick();
        Expect(play.Error=="Bedtime" && server.screen.Closed,"an admin's stop is shown");

        server.beat=204;
        play=await server.Playing(api);
        server.screen.State=MediaState.Failed;
        play.Tick();
        Expect(server.asked[0].EndsWith("/fallback") && play.Error==null && !server.screen.Closed,"broken video still asks for another version");
        server.offline=true;
        server.screen.State=MediaState.Lost;
        play.Tick();
        Expect(play.Error.StartsWith("Can’t reach the server"),"offline says so");
        server.offline=false;

        play=await server.Playing(api);
        server.hold=new TaskCompletionSource<bool>();
        server.screen.State=MediaState.Lost;
        play.Tick();
        var closing=play.Close();
        server.opened=0;
        server.hold.SetResult(true);
        server.hold=null;
        await closing;
        for (int i=0;i<100 && !server.asked.Exists(a=>a.EndsWith("/stop"));i++) await Task.Delay(10);
        Expect(server.opened==0 && server.asked.Exists(a=>a.EndsWith("/stop")),"leaving while it reconnects stops the play");

        play=await server.Playing(api);
        server.hold=new TaskCompletionSource<bool>();
        UnityEngine.Time.unscaledTime+=11;
        play.Tick();
        play.Pause(true);
        server.hold.SetResult(true);
        server.hold=null;
        for (int i=0;i<100 && server.asked.Count<2;i++) await Task.Delay(10);
        Expect(server.asked.Count==2 && (string)server.body["state"]=="paused","a pause during a report is still told");
        await play.Close();
        Console.WriteLine("Passed reconnecting, expired play, admin stop, fallback and closing checks.");
    }
}
