using System;
using Kivo.VR;
using Newtonsoft.Json.Linq;

// The cases of clients/core's UpNextTest that a VR player can meet.
static class UpNextChecks
{
    static void Expect(bool value,string message)
    {
        if (!value) throw new Exception("Up next: "+message);
    }

    public static void Run()
    {
        const long minute=60000;
        var next=new UpNext();
        next.Follow(25*minute-30001,25*minute,null,true,1);
        Expect(!next.Shows,"hidden before its time");
        next.Follow(25*minute-30000,25*minute,null,true,1);
        Expect(next.Now==UpNext.Phase.Counting && next.Seconds==30 && !next.AtCredits,"counts the seconds left");
        next.Follow(25*minute-1500,25*minute,null,true,1);
        Expect(next.Seconds==2 && !next.Due,"the episode's end plays it, not the count");
        next.Follow(20*minute,25*minute,null,true,1);
        Expect(!next.Shows,"a jump back hides it");
        next.Follow(25*minute-9000,25*minute,null,true,1);
        Expect(!next.Shows,"a jump to the last moments doesn't bring it");
        next.Reset();
        next.Follow(9*minute-25000,9*minute,null,true,1);
        Expect(!next.Shows,"none for a short episode");
        next.Reset();
        next.Follow(45*minute-35000,45*minute,null,true,1);
        Expect(next.Shows,"earlier in a longer episode");

        var markers=JArray.Parse("[{kind:'intro',startMs:0,endMs:9000},{kind:'credits',startMs:2580000,endMs:2700000,final:true}]");
        long? credits=UpNext.Credits(markers);
        Expect(credits==43*minute,"final credits");
        markers[1]["final"]=false;
        Expect(UpNext.Credits(markers)==null && UpNext.Credits(null)==null,"credits with a scene after them");
        next.Reset();
        next.Follow(43*minute,45*minute,credits,true,0);
        Expect(next.AtCredits && next.Seconds==10,"ten seconds at the credits");
        for (int i=0;i<20;i++) next.Follow(43*minute,45*minute,credits,false,1);
        Expect(next.Seconds==10,"the count waits while paused");
        for (int i=0;i<9;i++) next.Follow(43*minute,45*minute,credits,true,1);
        Expect(!next.Due,"not yet");
        next.Follow(43*minute,45*minute,credits,true,1);
        Expect(next.Due,"plays when the count runs out");
        next.Hide();
        next.Follow(44*minute,45*minute,credits,true,1);
        Expect(!next.Shows && !next.Due && next.PlaysOn,"watching the credits still plays on at the end");

        for (int i=0;i<3;i++) { Expect(next.PlaysOn,"plays on"); next.PlayedOn(); }
        next.Reset();
        next.Follow(43*minute,45*minute,credits,true,60);
        Expect(next.Now==UpNext.Phase.Asking && !next.Due && !next.PlaysOn,"asks after three in a row");
        next.SomeoneIsHere();
        Expect(next.PlaysOn,"any input counts as watching");
        next.Enabled=false;
        next.Reset();
        next.Follow(43*minute,45*minute,credits,true,60);
        Expect(next.Now==UpNext.Phase.Waiting && !next.Due && !next.PlaysOn,"waits with autoplay off");
        Console.WriteLine("Passed up next checks.");
    }
}
