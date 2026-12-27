using System.Threading;
using System;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using UnityEngine;

namespace Kivo.VR
{
    internal sealed class Playback
    {
        readonly KivoApi api;
        readonly Func<bool, IDecoder> create;
        IDecoder decoder;
        Timeline timeline;
        int part, retries;
        float heartbeat, opened;
        bool closed, reporting, unsaid, reconnected;
        Selection request;
        long audioRestartPosition;
        bool audioRetried;
        long? waiting; // Asked for while an earlier jump was still loading.
        float asked;
        bool precise, started;
        public bool RetryingAudio { get; private set; }
        public bool AudioBlocked { get; private set; }
        public bool WithoutAudio { get; private set; }
        public bool Playing => !closed && !Paused && !Loading && !AudioBlocked;
        public bool Paused { get; private set; }
        public bool Loading { get; private set; } = true;
        public bool Begun { get; private set; } // Its first picture has shown.
        public bool Ended { get; private set; }
        public string Error { get; private set; }
        public long Position { get; private set; }
        public long Duration => timeline?.Duration ?? 0;
        public JObject Play { get; private set; }
        public Texture Picture => decoder?.Picture;
        public int Volume { get; private set; }
        string Id => (string)Play?["id"];

        public Playback(KivoApi api, Func<bool, IDecoder> create, int volume)
        {
            this.api = api;
            this.create = create;
            Volume = volume;
        }

        public async Task Start(Selection choice, bool paused = false, string saveForSeries = null, Task after = null)
        {
            request = choice;
            Paused = paused;
            // The last play counts against the stream limit until it has stopped.
            if (after != null) await Task.WhenAny(after, Task.Delay(5000));
            if (closed) return;
            try { await Attach(await api.Start(choice, saveForSeries)); }
            catch (Exception e) { Fail(Reason(e)); }
        }

        static string Reason(Exception e) => e switch
        {
            UnauthorizedAccessException => "Your session has ended. Sign in again.",
            KivoProblem p => p.Code switch
            {
                "streamLimit" => "Stream limit reached for this account. Stop another stream and try again.",
                "transcodeBusy" => "The server can’t start another transcode right now. Try again shortly.",
                "transcodeFailed" => "The server couldn’t convert this video.",
                "notPlayable" => "This can’t be played on this device.",
                "noFallback" => "Can’t play on this device, even with transcoding.",
                "playEnded" => p.Detail ?? "Playback was stopped.",
                "notFound" => "This doesn’t exist, or you don’t have access to it.",
                _ => "Something went wrong on the server."
            },
            System.Net.Http.HttpRequestException or OperationCanceledException =>
                "Can’t reach the server. Check your connection and try again.",
            _ => "Kivo couldn’t start this title."
        };

        async Task Attach(JObject play)
        {
            if (closed) { await api.Stop((string)play["id"], (long)play["startMs"]); return; }
            Play = play;
            timeline = new Timeline(play);
            Position = (long)play["startMs"];
            CreateDecoder();
        }

        void CreateDecoder()
        {
            try
            {
                decoder?.Dispose();
                decoder = create(WithoutAudio);
                decoder.Volume(Volume);
                Open(Position);
            }
            catch (Exception e) { Debug.LogWarning("KivoVideo setup failed "+e.GetType().Name); Fail("Couldn’t initialize the video decoder."); }
        }

        // Reuse the scoped play and its timeline. Re-encoding cannot repair a frozen AudioTrack.
        public void RestartAudio(bool withoutAudio)
        {
            if (closed || Play == null || (!AudioBlocked && !WithoutAudio)) return;
            WithoutAudio = withoutAudio;
            AudioBlocked = false;
            audioRestartPosition = Position;
            audioRetried = RetryingAudio = !withoutAudio;
            CreateDecoder();
            Report();
        }

        void Open(long time)
        {
            waiting = null;
            started = false;
            part = timeline.At(time);
            var source = timeline.Parts[part];
            opened = Time.unscaledTime;
            Loading = true;
            decoder.Open(api.Resolve(source.url), time - source.start, Paused);
        }

        // Position moves at once. Jumps asked for while one is loading add up,
        // and only the last is fetched, so quick presses are never lost.
        public void Seek(long time, bool exact = true)
        {
            if (decoder == null || timeline == null || AudioBlocked || closed || Ended || Error != null) return;
            Position = timeline.Clamp(time);
            precise = exact;
            if (Loading)
            {
                waiting = Position;
                asked = Time.unscaledTime;
            }
            else Jump();
        }

        void Jump()
        {
            waiting = null;
            if (timeline.At(Position) != part) Open(Position);
            else
            {
                Loading = true;
                opened = Time.unscaledTime;
                decoder.Seek(Position - timeline.Parts[part].start, precise);
            }
            Report();
        }

        public void Pause(bool paused)
        {
            if (closed || Ended || Error != null || Paused == paused) return;
            if (!paused)
            {
                Loading = true;
                opened = Time.unscaledTime;
            }
            decoder?.Pause(paused);
            Paused = paused;
            Report();
        }

        public void SetVolume(int value)
        {
            Volume = Mathf.Clamp(value, 0, 100);
            decoder?.Volume(Volume);
        }

        public void Tick()
        {
            if (closed || Error != null || Ended) return;
            if (AudioBlocked)
            {
                if (Time.unscaledTime >= heartbeat) Report();
                return;
            }
            if (decoder == null) return;
            try
            {
                var status = decoder.Poll();
                if (status == MediaState.AudioStalled || status == MediaState.OutputBlocked)
                {
                    decoder.Dispose();
                    decoder = null;
                    AudioBlocked = true;
                    Loading = false;
                    // A stopped independent mixer clock affects every player. Opening more
                    // movie tracks here just queues them behind the frozen output.
                    RetryingAudio = false;
                    if (status == MediaState.AudioStalled && !audioRetried && !WithoutAudio) RestartAudio(false);
                    else Report();
                    return;
                }
                if (status == MediaState.Failed)
                {
                    Fallback();
                    return;
                }
                if (status == MediaState.Lost)
                {
                    Reconnect();
                    return;
                }
                if (status == MediaState.Ended)
                {
                    if (++part < timeline.Parts.Count)
                    {
                        Position = timeline.Parts[part].start;
                        Open(Position);
                    }
                    else
                    {
                        Position = Duration;
                        Ended = true;
                        _ = Close();
                    }
                    return;
                }
                if (status == MediaState.TimedOut)
                {
                    Fail("Playback timed out. Retry from your last position.");
                    return;
                }
                if (status == MediaState.Opening)
                {
                    if (!Loading) opened = Time.unscaledTime;
                    Loading = true;
                    if (!Paused && Time.unscaledTime - opened > 40)
                    {
                        Fail("The stream stopped responding. Check your connection and retry.");
                        return;
                    }
                }
                if (status == MediaState.Ready) started = true;
                if (waiting != null)
                {
                    if (started && Time.unscaledTime - asked >= .25f) Jump();
                }
                else if (status == MediaState.Ready)
                {
                    Loading = reconnected = false;
                    Begun = true;
                    if (!Paused) RetryingAudio = false;
                    Position = timeline.Clamp(timeline.Parts[part].start + decoder.Position);
                    if (Position - audioRestartPosition >= 10000) audioRetried = false;
                }
                if (Time.unscaledTime >= heartbeat) Report();
            }
            catch (Exception e) { Debug.LogWarning("KivoVideo presentation failed "+e.GetType().Name); Fail("Video playback failed."); }
        }

        async void Report()
        {
            if (Id == null || closed || Error != null) return;
            if (reporting) { unsaid = true; return; }
            reporting = true;
            unsaid = false;
            heartbeat = Time.unscaledTime + 10;
            var id = Id;
            try { await api.Heartbeat(id, Position, Doing); }
            catch (UnauthorizedAccessException e) { if (id == Id) Fail(Reason(e)); }
            catch (KivoProblem e) when (e.Status == 410) { if (id == Id) Fail(Reason(e)); }
            catch (KivoProblem e) when (e.Status == 404)
            {
                // With the sound blocked nothing plays, and Retry audio finds the play gone.
                if (id == Id && !AudioBlocked) Recover(_ => Again());
            }
            catch (System.Net.Http.HttpRequestException) { heartbeat = Time.unscaledTime + 3; }
            catch (OperationCanceledException) { }
            finally { reporting = false; }
            if (unsaid) Report();
        }

        string Doing => Paused || AudioBlocked ? "paused" : Loading ? "buffering" : "playing";

        void Fallback()
        {
            if (++retries > 2) { Fail("Can’t play on this device, even with transcoding."); return; }
            Recover(last => api.Fallback((string)last["id"], Position));
        }

        // The connection dropped, not the video: check the play is still there and open it
        // again where it was. Once, until a picture shows.
        void Reconnect()
        {
            if (reconnected) { Fail(Reason(new System.Net.Http.HttpRequestException())); return; }
            reconnected = true;
            Recover(async last =>
            {
                await api.Heartbeat((string)last["id"], Position, Paused ? "paused" : "buffering");
                last["startMs"] = Position;
                return last;
            });
        }

        // The server no longer knows the play, after a restart or a long sleep.
        Task<JObject> Again() => api.Start(new Selection
        {
            workId = request.workId, versionId = (string)lost["versionId"], positionMs = Position,
            audioTrackId = request.audioTrackId, subtitleTrackId = request.subtitleTrackId
        });

        JObject lost; // The play being recovered.

        // Keeps the place and the pause while the server answers with a play to go on with.
        async void Recover(Func<JObject, Task<JObject>> ask)
        {
            Loading = true;
            waiting = null;
            decoder?.Dispose();
            decoder = null;
            lost = Play;
            Play = null;
            try
            {
                JObject next;
                try { next = await ask(lost); }
                catch (KivoProblem e) when (e.Status == 404 && !closed) { next = await Again(); }
                await Attach(next);
            }
            catch (Exception e)
            {
                if (closed) { try { await api.Stop((string)lost["id"], Position); } catch { } return; }
                Play = lost;
                Fail(Reason(e));
            }
        }

        void Fail(string message)
        {
            Error = message;
            _ = Close();
        }

        Task closing;
        public Task Close() => closing ??= Stop();

        async Task Stop()
        {
            closed = true;
            decoder?.Dispose();
            decoder = null;
            if (Id == null) return;
            try
            {
                if (Ended) await api.Heartbeat(Id, Position, "ended");
            }
            catch { }
            try { await api.Stop(Id, Position); } catch { }
        }
    }
}
