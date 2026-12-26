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
        bool closed, reporting;
        long audioRestartPosition;
        bool audioRetried;
        public bool RetryingAudio { get; private set; }
        public bool AudioBlocked { get; private set; }
        public bool WithoutAudio { get; private set; }
        public bool Playing => !closed && !Paused && !Loading && !AudioBlocked;
        public bool Paused { get; private set; }
        public bool Loading { get; private set; } = true;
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

        public async Task Start(Selection choice, bool paused = false)
        {
            Paused = paused;
            try { await Attach(await api.Start(choice)); }
            catch { Fail("Kivo couldn’t start this title. Check your connection and stream limit."); }
        }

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
                decoder = create(WithoutAudio);
                decoder.Volume(Volume);
                Open(Position);
            }
            catch (Exception e) { Debug.LogWarning("KivoVideo setup failed "+e.GetType().Name); Fail("Couldn’t initialize the video decoder."); }
        }

        // Reuse the scoped play and its timeline. Re-encoding cannot repair a frozen AudioTrack.
        public void RestartAudio(bool withoutAudio)
        {
            if (closed || (!AudioBlocked && !WithoutAudio)) return;
            WithoutAudio = withoutAudio;
            AudioBlocked = false;
            audioRestartPosition = Position;
            audioRetried = RetryingAudio = !withoutAudio;
            decoder?.Dispose();
            CreateDecoder();
            Report();
        }

        void Open(long time)
        {
            part = timeline.At(time);
            var source = timeline.Parts[part];
            opened = Time.unscaledTime;
            Loading = true;
            decoder.Open(api.Resolve(source.url), time - source.start, Paused);
        }

        public void Seek(long time)
        {
            if (Loading || AudioBlocked || closed || Ended || Error != null) return;
            Position = timeline.Clamp(time);
            if (timeline.At(Position) != part) Open(Position);
            else decoder.Seek(Position - timeline.Parts[part].start);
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
                if (status == MediaState.Ready)
                {
                    Loading = false;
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
            if (Id == null || reporting || closed || Error != null) return;
            reporting = true;
            heartbeat = Time.unscaledTime + 10;
            var id = Id;
            try { await api.Heartbeat(id, Position, Paused || AudioBlocked ? "paused" : Loading ? "buffering" : "playing"); }
            catch (UnauthorizedAccessException) { if (id == Id) Fail("Your session expired."); }
            catch (System.Net.Http.HttpRequestException) { heartbeat = Time.unscaledTime + 3; }
            catch (OperationCanceledException) { }
            finally { reporting = false; }
        }

        async void Fallback()
        {
            if (++retries > 2) { Fail("This video couldn’t be decoded."); return; }
            Loading = true;
            decoder.Dispose();
            decoder = null;
            var previous = Id;
            Play = null;
            try { await Attach(await api.Fallback(previous, Position)); }
            catch
            {
                try { await api.Stop(previous, Position); } catch { }
                Fail("Kivo couldn’t convert this video.");
            }
        }

        void Fail(string message)
        {
            Error = message;
            _ = Close();
        }

        public async Task Close()
        {
            if (closed) return;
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
