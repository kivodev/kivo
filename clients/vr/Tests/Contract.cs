using System;
using System.Net;
using System.Net.Http;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using Kivo.VR;

sealed class Contract : HttpMessageHandler
{
    string method, path, response;
    JObject body;
    int count;

    static void Expect(bool condition,string message)
    {
        if (!condition) throw new Exception(message);
    }

    void Next(string verb,string endpoint,string result = "")
    {
        method=verb;
        path=endpoint;
        response=result;
    }

    protected override async Task<HttpResponseMessage> SendAsync(HttpRequestMessage request,CancellationToken cancel)
    {
        Expect(request.Method.Method==method,"Request verb");
        Expect(request.RequestUri.AbsoluteUri=="https://media.example/api/v1/"+path,"Request endpoint");
        Expect(request.Headers.Authorization?.ToString()==(count==0?null:"Bearer example"),"Bearer scope");
        body=request.Content==null ? null : JObject.Parse(await request.Content.ReadAsStringAsync(cancel));
        count++;
        return new HttpResponseMessage(HttpStatusCode.OK) { Content=new StringContent(response) };
    }

    static async Task Main()
    {
        var mock=new Contract();
        using var api=new KivoApi("https://media.example",handler:mock);
        foreach (var url in new[] { "http://public.example", "file:///tmp/demo", "https://person@server", "https://server/path" })
        {
            try { using var invalid=new KivoApi(url); throw new Exception("Accepted invalid origin"); }
            catch (ArgumentException) { }
        }
        foreach (var path in new[] { "//other.example/api/v1/home", "../me", "http://media.example/api/v1/home" })
        {
            try { api.Resolve(path); throw new Exception("Escaped API root"); }
            catch (InvalidOperationException) { }
        }
        mock.Next("POST","sessions","{ token:'example' }");
        await api.Login("viewer","p@ss","id");
        Expect((string)mock.body["kind"]=="app" && (string)mock.body["clientId"]=="id","Persistent client identity");
        mock.Next("POST","plays","{id:'session',delivery:'file',durationMs:60000,parts:[{url:'a',durationMs:10000},{url:'b',durationMs:50000}]}");
        var choice=new Selection {workId="work"};
        var file=new Timeline(await api.Start(choice));
        Expect(mock.body["positionMs"]==null && mock.body["versionId"]==null,"Resume must omit unspecified values");
        Expect((bool)mock.body["settings"]["burnSubtitles"] && (bool)mock.body["capabilities"]["stream"]["muxedAudio"],"Delivery");
        Expect(file.At(9999)==0 && file.At(10000)==1 && file.Parts[1].start==10000,"Multipart boundaries");
        Expect(file.Clamp(-1)==0 && file.Clamp(60001)==60000,"Seek limits");
        choice.positionMs=0;
        choice.versionId="version";
        choice.audioTrackId="audio";
        choice.subtitleTrackId="off";
        await api.Start(choice);
        Expect((long)mock.body["positionMs"]==0 && (string)mock.body["subtitleTrackId"]=="off","Explicit restart");
        mock.Next("PATCH","plays/session");
        await api.Heartbeat("session",12654,"paused");
        Expect((long)mock.body["positionMs"]==12654 && (string)mock.body["state"]=="paused","Heartbeat");
        mock.Next("POST","plays/session/fallback","{delivery:'stream',url:'plays/next/hls/main.m3u8',durationMs:60000,parts:[{},{}]}");
        var stream=new Timeline(await api.Fallback("session",12654));
        Expect(stream.Parts.Count==1 && stream.At(48000)==0,"One HLS timeline across parts");
        Expect(api.Resolve(stream.Parts[0].url).AbsolutePath=="/api/v1/plays/next/hls/main.m3u8","Playback URL");
        mock.Next("POST","plays/next/stop");
        await api.Stop("next",18500);
        Expect((long)mock.body["positionMs"]==18500 && mock.count==6,"Stop");
        Console.WriteLine("Passed origin, session, start, resume, seek, track, progress, fallback and stop checks.");
    }
}
