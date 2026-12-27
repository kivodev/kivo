using System;
using System.Linq;
using Newtonsoft.Json.Linq;

namespace Kivo.VR
{
    // When the next episode is offered and when it plays by itself. The rules are
    // the ones every Kivo player follows, in clients/core's UpNext.kt.
    internal sealed class UpNext
    {
        public enum Phase { Hidden, Counting, Waiting, Dismissed, Asking }
        const int InARow=3;
        const float Countdown=10;
        float left;
        int run;

        public bool Enabled=true; // The user's autoplay setting, once it is read.
        public Phase Now { get; private set; }
        public bool AtCredits { get; private set; }
        public int Seconds => (int)Math.Ceiling(left);
        public bool Shows => Now is Phase.Counting or Phase.Waiting or Phase.Asking;
        public bool Due => Now==Phase.Counting && AtCredits && left<=0;

        // How it appears, and what the end of an episode waits for.
        public Phase Appears => !Enabled ? Phase.Waiting : run<InARow ? Phase.Counting : Phase.Asking;
        public bool PlaysOn => Appears==Phase.Counting;

        public void Reset() => Now=Phase.Hidden;
        public void Hide() => Now=Phase.Dismissed;
        public void PlayedOn() => run++;
        public void SomeoneIsHere() => run=0;

        // The last credits, when nothing but a preview follows them.
        public static long? Credits(JToken markers)
        {
            var last=markers?.LastOrDefault(m=>(string)m["kind"]=="credits" && (long)m["endMs"]-(long)m["startMs"]>=3000);
            return (bool?)last?["final"]==true ? (long)last["startMs"] : null;
        }

        public void Follow(long at,long length,long? credits,bool running,float passed)
        {
            long lead=length>=50*60000 ? 40000 : length>=40*60000 ? 35000 : 30000;
            long? from=length<10*60000 ? null : Math.Min(length-lead,credits??long.MaxValue);
            if (at<(from??length-20000)) { Reset(); return; }
            if (Now==Phase.Hidden && from!=null && length-at>=20000)
            {
                Now=Appears;
                AtCredits=from==credits;
                left=Countdown;
            }
            if (Now!=Phase.Counting) return;
            if (!AtCredits) left=Math.Max(0,length-at)/1000f;
            else if (running) left=Math.Max(0,left-passed);
        }
    }
}
