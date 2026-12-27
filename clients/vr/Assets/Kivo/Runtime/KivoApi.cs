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
    // An answer other than success, with the server's code for it.
    internal sealed class KivoProblem : HttpRequestException
    {
        public readonly int Status;
        public readonly string Code, Detail;
        public KivoProblem(int status, string code, string detail) : base("Kivo answered "+status)
        {
            Status = status;
            Code = code;
            Detail = detail;
        }
    }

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
        public static string Version = "0";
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
            http.DefaultRequestHeaders.Add("Kivo-App-Version", Version);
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
            AcceptSession(result);
        }

        void AcceptSession(JObject result)
        {
            Token = (string)result["token"];
            if (string.IsNullOrEmpty(Token)) throw new InvalidOperationException("Missing app session.");
        }

        public enum LinkResult { Approved, Denied, Expired }

        public async Task<LinkResult> Link(string clientId, Action<string,DateTimeOffset> display, CancellationToken cancel)
        {
            var link = await Send("POST", "device-codes", new { name = "Kivo VR", kind = "app", clientId }, cancel);
            cancel.ThrowIfCancellationRequested();
            string code = (string)link["code"], secret = (string)link["secret"];
            var expiry = (DateTimeOffset)link["expiresAt"];
            int interval = (int)link["pollIntervalSeconds"];
            if (code?.Length != 6 || !code.All(c => "ABCDEFGHJKLMNPQRSTUVWXYZ23456789".Contains(c)) ||
                string.IsNullOrEmpty(secret) || interval < 1)
                throw new InvalidOperationException("Invalid device code response.");
            var remaining = expiry - DateTimeOffset.UtcNow;
            if (remaining <= TimeSpan.Zero) return LinkResult.Expired;
            using var deadline = CancellationTokenSource.CreateLinkedTokenSource(cancel);
            deadline.CancelAfter(remaining);
            display(code,expiry);
            try
            {
                while (true)
                {
                    int wait = interval;
                    try
                    {
                        using var response = await Exchange("POST","device-codes/poll",new { secret },deadline.Token);
                        switch (response.StatusCode)
                        {
                            case HttpStatusCode.Created:
                                var json = await response.Content.ReadAsStringAsync();
                                cancel.ThrowIfCancellationRequested();
                                AcceptSession(JObject.Parse(json));
                                return LinkResult.Approved;
                            case HttpStatusCode.Forbidden: return LinkResult.Denied;
                            case HttpStatusCode.Gone: return LinkResult.Expired;
                            case (HttpStatusCode)429:
                                var problem = JObject.Parse(await response.Content.ReadAsStringAsync());
                                wait = Math.Max(interval,(int?)problem["retryAfterSeconds"] ?? 0);
                                break;
                            case HttpStatusCode.Accepted: break;
                            default:
                                if ((int)response.StatusCode < 500)
                                    throw new InvalidOperationException("Unexpected device sign-in response.");
                                break;
                        }
                    }
                    catch (HttpRequestException) { } // Reconnect with the same code after a network drop.
                    catch (OperationCanceledException) when (!deadline.IsCancellationRequested) { }
                    await Task.Delay(TimeSpan.FromSeconds(wait),deadline.Token);
                }
            }
            catch (OperationCanceledException) when (!cancel.IsCancellationRequested && deadline.IsCancellationRequested)
            {
                return LinkResult.Expired;
            }
        }

        async Task<HttpResponseMessage> Exchange(string method, string path, object body, CancellationToken cancel)
        {
            using var message = new HttpRequestMessage(new HttpMethod(method), Resolve(path));
            if (Token != null) message.Headers.Authorization = new AuthenticationHeaderValue("Bearer", Token);
            if (body != null)
            {
                var settings = new JsonSerializerSettings { NullValueHandling = NullValueHandling.Ignore };
                message.Content = new StringContent(JsonConvert.SerializeObject(body, settings), Encoding.UTF8, "application/json");
            }
            return await http.SendAsync(message, cancel);
        }

        async Task<byte[]> Request(string method, string path, object body, CancellationToken cancel)
        {
            using var response = await Exchange(method, path, body, cancel);
            if (response.StatusCode == HttpStatusCode.Unauthorized) throw new UnauthorizedAccessException();
            var bytes = await response.Content.ReadAsByteArrayAsync();
            if (response.IsSuccessStatusCode) return bytes;
            JObject problem = null;
            try { problem = JObject.Parse(Encoding.UTF8.GetString(bytes)); } catch (JsonException) { }
            throw new KivoProblem((int)response.StatusCode, (string)problem?["code"], (string)problem?["message"]);
        }

        public Task<byte[]> Artwork(string id, CancellationToken cancel, int width=480) =>
            Request("GET", $"images/{Uri.EscapeDataString(id)}?width={width}", null, cancel);

        public Task<byte[]> Bytes(string path, CancellationToken cancel) => Request("GET", path, null, cancel);

        public async Task<JObject> Send(string method, string path, object body = null, CancellationToken cancel = default)
        {
            var bytes = await Request(method, path, body, cancel);
            return bytes.Length == 0 ? new JObject() : JObject.Parse(Encoding.UTF8.GetString(bytes));
        }

        public Task<JObject> Start(Selection selection, string saveForSeries = null) => Send("POST", "plays", new
        {
            selection.workId, selection.positionMs, selection.versionId, selection.audioTrackId, selection.subtitleTrackId,
            saveForSeries = saveForSeries == null ? null : new[] { saveForSeries },
            capabilities = new
            {
                file = new { containers = Containers },
                stream = new { muxedAudio = true },
                video = Video.Select(codec => new
                {
                    codec, delivery = Delivery(codec), maxWidth = Platform=="android" ? 1920 : 4096, maxHeight = Platform=="android" ? 1080 : 2160, maxBitDepth = Platform=="android" ? 8 : 10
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
