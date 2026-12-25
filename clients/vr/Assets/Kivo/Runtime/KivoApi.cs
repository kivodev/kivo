using System;
using System.Collections.Generic;
using System.Linq;
using System.Net;
using System.Net.Http;
using System.Net.Http.Headers;
using System.Text;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json;
using Newtonsoft.Json.Linq;

namespace Kivo.VR
{
    // Server URLs in play responses are relative to the API root. Only API
    // requests carry the session credential, never the decoder or a redirect.
    internal sealed class KivoApi : IDisposable
    {
#if UNITY_ANDROID && !UNITY_EDITOR
        const string Platform = "android";
        static readonly string[] Containers = { "mp4" };
        static readonly string[] Video = { "h264" };
        static readonly string[] Audio = { "aac" };
#else
        const string Platform = "windows";
        static readonly string[] Containers = { "mkv", "mp4", "mov", "webm", "ts", "m2ts" };
        static readonly string[] Video = { "h264", "hevc", "av1", "vp9", "mpeg2video" };
        static readonly string[] Audio = { "aac", "ac3", "eac3", "mp3", "opus", "flac", "dts" };
#endif
        readonly HttpClient http;
        readonly Uri root;
        public string Token { get; private set; }
        public string Server => root.GetLeftPart(UriPartial.Authority);

        public KivoApi(string address, string token = null, HttpMessageHandler handler = null)
        {
            if (!Uri.TryCreate(address.Trim(), UriKind.Absolute, out var uri) ||
                !(uri.Scheme == "https" || (uri.Scheme == "http" && uri.IsLoopback)) ||
                uri.UserInfo.Length != 0 || uri.PathAndQuery != "/" || uri.Fragment.Length != 0)
                throw new ArgumentException("Enter an HTTPS server address, without a path.");
            root = new Uri(uri, "/api/v1/");
            http = new HttpClient(handler ?? new HttpClientHandler { AllowAutoRedirect = false, UseCookies = false })
                { Timeout = TimeSpan.FromSeconds(45) };
            http.DefaultRequestHeaders.Add("Kivo-App", "kivo-vr");
            http.DefaultRequestHeaders.Add("Kivo-Platform", Platform);
            http.DefaultRequestHeaders.Add("Kivo-App-Version", "0.1.0");
            Token = token;
        }

        public Uri Resolve(string path)
        {
            if (!Uri.TryCreate(root, path, out var target) || !root.IsBaseOf(target))
                throw new InvalidOperationException("Invalid server path.");
            return target;
        }

        public async Task Login(string username, string password, string clientId)
        {
            var result = await Send("POST", "sessions", new { username, password, clientId, kind = "app", name = "Kivo VR" });
            Token = (string)result["token"];
            if (string.IsNullOrEmpty(Token)) throw new InvalidOperationException("Missing app session.");
        }

        async Task<byte[]> Request(string method, string path, object body, CancellationToken cancel)
        {
            using var message = new HttpRequestMessage(new HttpMethod(method), Resolve(path));
            if (Token != null) message.Headers.Authorization = new AuthenticationHeaderValue("Bearer", Token);
            if (body != null)
            {
                var settings = new JsonSerializerSettings { NullValueHandling = NullValueHandling.Ignore };
                message.Content = new StringContent(JsonConvert.SerializeObject(body, settings), Encoding.UTF8, "application/json");
            }
            using var response = await http.SendAsync(message, cancel);
            if (response.StatusCode == HttpStatusCode.Unauthorized) throw new UnauthorizedAccessException();
            response.EnsureSuccessStatusCode();
            return await response.Content.ReadAsByteArrayAsync();
        }

        public Task<byte[]> Artwork(string id, CancellationToken cancel) =>
            Request("GET", $"images/{Uri.EscapeDataString(id)}?width=480", null, cancel);

        public async Task<JObject> Send(string method, string path, object body = null, CancellationToken cancel = default)
        {
            var bytes = await Request(method, path, body, cancel);
            return bytes.Length == 0 ? new JObject() : JObject.Parse(Encoding.UTF8.GetString(bytes));
        }

        public Task<JObject> Start(Selection selection) => Send("POST", "plays", new
        {
            selection.workId, selection.positionMs, selection.versionId, selection.audioTrackId, selection.subtitleTrackId,
            capabilities = new
            {
                file = new { containers = Containers },
                stream = new { muxedAudio = true },
                video = Video.Select(codec => new
                {
                    codec, delivery = Delivery(codec), maxWidth = 4096, maxHeight = 2160, maxBitDepth = Platform=="android" ? 8 : 10
                }),
                audio = Audio.Select(codec =>
                    new { codec, delivery = Delivery(codec), maxChannels = 2 }),
                subtitles = Array.Empty<object>()
            },
            settings = new { burnSubtitles = true }
        });

        static string[] Delivery(string codec) => codec == "aac" || codec == "h264" || codec == "hevc"
            ? new[] { "file", "stream" } : new[] { "file" };

        public Task<JObject> Heartbeat(string id, long positionMs, string state) =>
            Send("PATCH", $"plays/{id}", new { positionMs, state });
        public Task<JObject> Stop(string id, long positionMs) =>
            Send("POST", $"plays/{id}/stop", new { positionMs });
        public Task<JObject> Fallback(string id, long positionMs) =>
            Send("POST", $"plays/{id}/fallback", new { positionMs, code = "mediaDecodeError" });

        public void Dispose() => http.Dispose();
    }

    internal sealed class Selection
    {
        public string workId, versionId, audioTrackId, subtitleTrackId;
        public long? positionMs;
    }

    internal sealed class Timeline
    {
        public readonly List<(string url, long start)> Parts = new();
        public readonly long Duration;
        public Timeline(JObject play)
        {
            Duration = (long)play["durationMs"];
            long start = 0;
            if ((string)play["delivery"] == "file" && play["parts"] is JArray parts)
                foreach (var part in parts)
                {
                    Parts.Add(((string)part["url"], start));
                    start += (long)part["durationMs"];
                }
            if (Parts.Count == 0) Parts.Add(((string)play["url"], 0));
        }

        public int At(long time) => Math.Max(0, Parts.FindLastIndex(p => p.start <= time));
        public long Clamp(long time) => Math.Max(0, Math.Min(Duration, time));
    }
}
