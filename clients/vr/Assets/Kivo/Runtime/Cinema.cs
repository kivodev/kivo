using System;
using System.Collections.Generic;
using System.Linq;
using System.Threading;
using System.Threading.Tasks;
using Newtonsoft.Json.Linq;
using UnityEngine;
using UnityEngine.InputSystem;
using UnityEngine.InputSystem.XR;
using UnityEngine.UI;
using UnityEngine.XR;
using static Kivo.VR.Panel;

namespace Kivo.VR
{
    public sealed partial class Cinema : MonoBehaviour
    {
        Camera head;
        Transform world;
        Panel panel;
        Hand left, right;
        Transform headPointer;
        Rooms room;
        KivoApi api;
        Playback player;
        CancellationTokenSource page = new();
        readonly Stack<Action> history = new();
        Action<int> scroll;
        public bool Browsing => scroll != null;
        Action redraw, prev, next;
        int centerAfter=15; // The frame after which to take the viewer's pose as straight ahead.
        readonly List<XRInputSubsystem> tracking=new();
        int changes; // Counts what may have changed on the server, so older pages know to read again.
        float yaw, pitch;
        string server, username = "", password = "", query = "";
        string editField;
        Text editing;
        bool shift;
        Action submit;
        int volume;
        int scene;
        float scale, lift, lights;

        void Awake()
        {
            Application.runInBackground = true;
            KivoApi.Version = Application.version;
            head = new GameObject("Eyes").AddComponent<Camera>();
            head.tag = "MainCamera";
            head.nearClipPlane = .03f;
            head.farClipPlane = 180;
            if (!XRSettings.enabled) head.fieldOfView = 72;
            head.clearFlags = CameraClearFlags.SolidColor;
            head.backgroundColor = Color.black;
            if (XRSettings.enabled)
            {
                var driver = head.gameObject.AddComponent<TrackedPoseDriver>();
                driver.ignoreTrackingState = true;
                driver.positionInput = new InputActionProperty(new InputAction("Head", binding:"<XRHMD>/centerEyePosition"));
                driver.rotationInput = new InputActionProperty(new InputAction("Look", binding:"<XRHMD>/centerEyeRotation"));
            }
            world = new GameObject("Seated origin").transform;
            panel = new Panel(world,head);
            var pointer = new Material(Resources.Load<Shader>("Lamp")) { color = Accent };
            left = new Hand(true,pointer);
            right = new Hand(false,pointer);
            headPointer = GameObject.CreatePrimitive(PrimitiveType.Sphere).transform;
            Destroy(headPointer.GetComponent<Collider>());
            headPointer.GetComponent<Renderer>().sharedMaterial = pointer;
            headPointer.gameObject.SetActive(false);
            server = PlayerPrefs.GetString("server","https://");
            volume = PlayerPrefs.GetInt("volume",75);
            scene = Rooms.Find(PlayerPrefs.GetInt("scene",0));
            room = new Rooms(world,scene);
            LoadRoom();
            room.Sit(SeatIndex);
            if (Keyboard.current != null) Keyboard.current.onTextInput += Type;
            SubsystemManager.GetSubsystems(tracking);
            foreach (var input in tracking) input.trackingOriginUpdated += Recentered;
            StartSession();
        }

        // The headset's own recenter moves its origin. Take the new pose once it arrives.
        void Recentered(XRInputSubsystem _) => centerAfter = Math.Max(15,Time.frameCount+1);

        public void Center()
        {
            if (!XRSettings.enabled)
            {
                pitch = yaw = 0;
                head.transform.rotation = Quaternion.identity;
            }
            world.SetPositionAndRotation(head.transform.position, Quaternion.Euler(0,head.transform.eulerAngles.y,0));
        }

        void Update()
        {
            if (!XRSettings.enabled ? centerAfter == 15 : Time.frameCount > centerAfter)
            {
                Center();
                centerAfter = int.MaxValue;
            }
            player?.Tick();
            UpdateTransport();
            room.Tick(player?.Picture, Giant ? 1.25f : scale, Giant ? 0 : lift, lights, player?.Playing == true);
            if (moving) return;
            panel.BeginFrame();
            resetHover?.Invoke();
            left.Tick(this,panel);
            right.Tick(this,panel);
            HeadPointer();
            var kb = Keyboard.current;
            var pad = Gamepad.current;
            if (left.Used || right.Used || kb?.anyKey.wasPressedThisFrame == true ||
                pad?.buttonSouth.wasPressedThisFrame == true || pad?.buttonEast.wasPressedThisFrame == true) upNext.SomeoneIsHere();
            if (kb != null)
            {
                if (kb.escapeKey.wasPressedThisFrame) Back();
                else if (editField != null)
                {
                    if (kb.enterKey.wasPressedThisFrame) submit();
                    if (kb.backspaceKey.wasPressedThisFrame) Delete();
                }
                else
                {
                    if (kb.spaceKey.wasPressedThisFrame) TogglePlay();
                    if (kb.rKey.wasPressedThisFrame) Center();
                    if (kb.downArrowKey.wasPressedThisFrame) scroll?.Invoke(1);
                    if (kb.upArrowKey.wasPressedThisFrame) scroll?.Invoke(-1);
                    if (kb.rightArrowKey.wasPressedThisFrame) Step(1);
                    if (kb.leftArrowKey.wasPressedThisFrame) Step(-1);
                }
            }
            var mouse = Mouse.current;
            if (mouse == null || XRSettings.enabled) return;
            float wheel=mouse.scroll.ReadValue().y;
            if (wheel!=0 && scroll!=null) scroll(wheel>0?-1:1);
            if (mouse.rightButton.isPressed)
            {
                var delta = mouse.delta.ReadValue();
                yaw += delta.x*.16f;
                pitch = Mathf.Clamp(pitch-delta.y*.16f,-80,80);
                head.transform.rotation = Quaternion.Euler(pitch,yaw,0);
            }
            bool click = mouse.leftButton.wasPressedThisFrame;
            if (!panel.Point(head.ScreenPointToRay(mouse.position.ReadValue()),click,mouse.leftButton.isPressed,mouse,out _) && click) TogglePanel();
        }

        // Up next takes the stick and A while it shows without the controls.
        public bool OnTransport => transport && !finished && sheet==null && (Controls || !Offered);
        public void Navigate(Vector2 v)
        {
            var dir=Mathf.Abs(v.x)>Mathf.Abs(v.y)?new Vector2(Mathf.Sign(v.x),0):new Vector2(0,-Mathf.Sign(v.y));
            if (dir.x!=0 && along?.Invoke((int)dir.x)==true) panel.Navigate(Vector2.zero,false);
            else if (!panel.Navigate(dir,false) && dir.y!=0) scroll?.Invoke(dir.y>0?1:-1);
        }

        void HeadPointer()
        {
            bool fallback = XRSettings.enabled && !left.Aiming && !right.Aiming;
            var pad = fallback ? Gamepad.current : null;
            bool primary = left.Primary || right.Primary || pad?.buttonSouth.wasPressedThisFrame == true;
            bool select = fallback && (left.Click || right.Click ||
                pad?.leftTrigger.wasPressedThisFrame == true || pad?.rightTrigger.wasPressedThisFrame == true);
            if (!fallback) panel.Release(headPointer);
            headPointer.gameObject.SetActive(fallback && panel.Visible && !panel.Navigating);
            if (panel.Visible && pad!=null)
            {
                if (pad.dpad.left.wasPressedThisFrame || pad.leftStick.left.wasPressedThisFrame) Navigate(Vector2.left);
                if (pad.dpad.right.wasPressedThisFrame || pad.leftStick.right.wasPressedThisFrame) Navigate(Vector2.right);
                if (pad.dpad.up.wasPressedThisFrame || pad.leftStick.up.wasPressedThisFrame) Navigate(Vector2.up);
                if (pad.dpad.down.wasPressedThisFrame || pad.leftStick.down.wasPressedThisFrame) Navigate(Vector2.down);
                if (pad.rightShoulder.wasPressedThisFrame) Step(1);
                if (pad.leftShoulder.wasPressedThisFrame) Step(-1);
            }
            if (panel.Navigating && panel.Visible && !select)
            {
                if (pad?.buttonEast.wasPressedThisFrame==true) Back();
                else panel.Navigate(Vector2.zero,primary);
                return;
            }
            if (pad?.buttonEast.wasPressedThisFrame == true) { Back(); return; }
            if (fallback && panel.Visible)
            {
                var look = new Ray(head.transform.position,head.transform.forward);
                bool hit = panel.Point(look,select || primary,left.Down || right.Down || pad?.buttonSouth.isPressed==true ||
                    pad?.leftTrigger.isPressed==true || pad?.rightTrigger.isPressed==true,headPointer,out var end);
                headPointer.position = end;
                headPointer.localScale = Vector3.one * (hit ? .024f : .012f);
                if (hit) return;
            }
            if (select || (primary && preview)) TogglePanel();
            else if (primary && !(panel.Visible && !OnTransport && panel.Navigate(Vector2.zero,true))) TogglePlay();
        }

        void OnApplicationFocus(bool focus) { if (!focus && XRSettings.enabled) player?.Pause(true); }
        void OnApplicationPause(bool pause) { if (pause) player?.Pause(true); }
        void OnDestroy()
        {
            page.Cancel();
            foreach (var input in tracking) input.trackingOriginUpdated -= Recentered;
            ClearArt();
            foreach (var symbol in symbols.Values) Destroy(symbol);
            if (veil) Destroy(veil);
            left?.Dispose();
            right?.Dispose();
            if (Keyboard.current != null) Keyboard.current.onTextInput -= Type;
            if (player != null) _ = player.Close();
            else api?.Dispose();
        }

        public void Step(int direction)
        {
            if (finished && transport) return;
            if (player != null && transport) Skip(direction);
            else (direction > 0 ? next : prev)?.Invoke();
        }
        public void Vertical(int direction)
        {
            if (scroll!=null) { scroll(-direction); return; }
            if (player == null || !transport) { Step(-direction); return; }
            player.SetVolume(volume+direction*5);
            volume = player.Volume;
            PlayerPrefs.SetInt("volume",volume);
            volumeShown = Time.unscaledTime+2;
            if (sheet=="volume") Transport();
            Wake();
        }
        public void TogglePlay()
        {
            if (player == null || finished) return;
            player.Pause(!player.Paused);
            Wake();
        }
        public void TogglePanel()
        {
            if (preview) { preview=false; panel.Visible=true; return; }
            if (!transport || finished) return;
            if (sheet!=null) OpenSheet(null);
            else if (Controls) HideControls();
            else Wake();
        }
        public void Back()
        {
            if (preview) { TogglePanel(); return; }
            if (panel.Dismiss!=null) { panel.Dismiss(); return; }
            if (transport)
            {
                // Step out one layer at a time: a list, then the controls, then the movie.
                if (sheet!=null) OpenSheet(null);
                else if (Controls && !finished && player?.Begun==true) HideControls();
                else if (Offered && !finished) upNext.Hide();
                else ExitMovie();
                return;
            }
            if (history.Count > 0) history.Pop()();
        }
        void Push(Action screen)
        {
            if (redraw != null) history.Push(redraw);
            screen();
        }

        void Begin(Action reload, bool background = true)
        {
            page.Cancel();
            page.Dispose();
            page = new CancellationTokenSource();
            scroll = null;
            resetHover = null;
            prev = next = null;
            along = null;
            redraw = reload;
            editField = null;
            transport = false;
            panel.Visible = true;
            panel.Clear();
            if (background) panel.Box(0,0,Width,Height,Ink);
        }

        void Header(string title)
        {
            if (player==null && api?.Token!=null) Rail();
            Top(title);
        }

        void Login()
        {
            history.Clear();
            ClearArt();
            watchlist = user = null;
            libraries.Clear();
            password = "";
            Begin(Login);
            Icon("Kivo",56,42,116,Color.white);
            panel.Label("Kivo",184,44,560,113,78,bold:true);
            panel.Label("Your private cinema",76,161,900,64,46,bold:true);
            panel.Label("Server",76,264,250,84);
            panel.Button(server,330,264,1030,()=>Push(()=>KeyboardPage("Server",Back)),false,84);
            panel.Button("Sign in with code",330,384,505,()=>StartLogin(CodeLogin),true,98);
            panel.Button("Use password",855,384,505,()=>StartLogin(PasswordLogin),false,98);
            panel.Label("Approve the code from a phone or computer signed in to Kivo.",330,490,1030,72,30,Muted);
            panel.Button("Explore rooms",330,630,505,()=>Push(Settings));
            panel.Button("Quit",855,630,505,()=>Application.Quit());
            panel.Label("Aim or look at a button    /    Trigger to select    /    B to go back",76,753,1300,60,30,Muted);
        }

        void StartLogin(Action screen)
        {
            if (server.Trim() == "https://" || string.IsNullOrWhiteSpace(server))
            {
                Push(()=>KeyboardPage("Server",()=>{ Back(); Push(screen); }));
                return;
            }
            Push(screen);
        }

        string Connect()
        {
            api?.Dispose();
            string address = server.Trim();
            if (!address.Contains("://")) address = "https://" + address;
            api = new KivoApi(address);
            string client = PlayerPrefs.GetString("client",Guid.NewGuid().ToString());
            PlayerPrefs.SetString("client",client);
            return client;
        }

        void SignedIn()
        {
            password = "";
            server = api.Server;
            PlayerPrefs.SetString("server",server);
            PlayerPrefs.Save();
            RememberSession();
            Home();
        }

        async void CodeLogin()
        {
            Begin(CodeLogin);
            var cancel = page.Token;
            password = "";
            Top("Sign in with code");
            var prompt = panel.Label("Getting a code…",70,178,1300,76,38,Muted,TextAnchor.MiddleCenter);
            try
            {
                var client = Connect();
                var result = await api.Link(client,(code,expires)=>
                {
                    prompt.text = "On a signed-in device, open Kivo settings and choose Link a device.";
                    for (int i=0;i<6;i++)
                    {
                        int x=211+i*168+(i>=3?42:0);
                        panel.Box(x,292,146,166,Tile);
                        panel.Label(code[i].ToString(),x,292,146,166,98,Accent,TextAnchor.MiddleCenter,true);
                    }
                    panel.Label("Or enter this code in your browser at",70,503,1300,60,32,Muted,TextAnchor.MiddleCenter);
                    panel.Label(api.Server+"/link",70,565,1300,78,44,null,TextAnchor.MiddleCenter,true);
                    var clock = panel.Label("",70,707,1300,68,31,Muted,TextAnchor.MiddleCenter);
                    StartCoroutine(Countdown(clock,expires,cancel));
                },cancel);
                if (cancel.IsCancellationRequested) return;
                if (result == KivoApi.LinkResult.Approved) SignedIn();
                else Message(result == KivoApi.LinkResult.Denied
                    ? "Sign-in was denied. Try again for a new code."
                    : "This code expired. Try again for a new code.",CodeLogin);
            }
            catch (ArgumentException) { if (!cancel.IsCancellationRequested) Message("Enter an HTTPS server address without a path.",()=>KeyboardPage("Server",Back)); }
            catch { if (!cancel.IsCancellationRequested) Message("Couldn’t get a code. Check your server address and connection.",CodeLogin); }
        }

        System.Collections.IEnumerator Countdown(Text label,DateTimeOffset expires,CancellationToken cancel)
        {
            while (!cancel.IsCancellationRequested)
            {
                int seconds = Math.Max(0,(int)Math.Ceiling((expires-DateTimeOffset.UtcNow).TotalSeconds));
                label.text = $"Waiting for approval    /    Expires in {seconds/60}:{seconds%60:00}";
                yield return new WaitForSecondsRealtime(1);
            }
        }

        void PasswordLogin()
        {
            Begin(PasswordLogin);
            Top("Sign in with password");
            panel.Label(server,76,160,1284,75,36,Muted);
            panel.Label("Username",76,300,255,80);
            panel.Button(username,330,300,1030,()=>Push(()=>KeyboardPage("Username",Back)));
            panel.Label("Password",76,412,255,80);
            panel.Button(new string('•',password.Length),330,412,1030,()=>Push(()=>KeyboardPage("Password",Back)));
            panel.Button("Sign in",330,558,505,SignIn,true);
        }

        async void SignIn()
        {
            Begin(PasswordLogin);
            var cancel = page.Token;
            panel.Label("Signing in…",70,330,1100,120);
            try
            {
                var client = Connect();
                await api.Login(username,password,client);
                if (!cancel.IsCancellationRequested) SignedIn();
            }
            catch (ArgumentException) { if (!cancel.IsCancellationRequested) Message("Enter an HTTPS server address without a path.",()=>KeyboardPage("Server",Back)); }
            catch { if (!cancel.IsCancellationRequested) Message("Sign-in failed. Check the address, username and password.",PasswordLogin); }
        }

        async void Logout()
        {
            Begin(Login);
            var cancel = page.Token;
            panel.Label("Signing out…",70,330,1100,120);
            try { await api.Send("DELETE","sessions/current"); }
            catch (UnauthorizedAccessException) { }
            catch
            {
                if (cancel.IsCancellationRequested) return;
                Message("Couldn’t reach Kivo to revoke this session.",Logout);
                panel.Button("Sign out on headset only",380,454,557,ForgetSession);
                return;
            }
            ForgetSession();
        }

        void Message(string message, Action retry)
        {
            Begin(retry);
            Top(null);
            panel.Label(message,70,252,1300,164,43);
            panel.Button("Try again",70,454,285,retry,true);
        }

        string Value
        {
            get => editField switch { "Server"=>server, "Username"=>username, "Password"=>password, _=>query };
            set
            {
                switch(editField)
                {
                    case "Server": server=value; break;
                    case "Username": username=value; break;
                    case "Password": password=value; break;
                    default: query=value; break;
                }
                string visible = editField=="Password" ? new string('•',value.Length) : value;
                editing.text = visible.Length > 48 ? "…"+visible.Substring(visible.Length-47) : visible;
                if (editField=="Search") Suggest();
            }
        }

        void Type(char c)
        {
            if (editField != null && !char.IsControl(c) && Value.Length < (editField=="Search" ? 200 : 512)) Value += c;
        }
        void Delete() { if (editField != null && Value.Length > 0) Value = Value.Substring(0, Value.Length-1); }

        bool punctuation;
        void KeyboardPage(string name, Action done)
        {
            Begin(()=>KeyboardPage(name,done));
            editField = name;
            submit = done;
            bool search = name=="Search";
            if (search) Rail();
            int x0 = search?40:56, pitch = search?74:133, w = pitch-8;
            int x = Top(search?null:name);
            if (search)
            {
                panel.Box(x,24,1396-x,72,Hex(0x191c23));
                Icon("Search",x+18,43,34,Muted);
                editing = panel.Label("",x+68,24,1310-x,72,36);
                typing = panel.Label("Movies, shows and episodes",x+68,24,1310-x,72,33,Muted);
            }
            else
            {
                typing = null;
                panel.Box(56,122,1324,88,Hex(0x191c23));
                editing = panel.Label("",80,122,1276,88,40,Accent);
            }
            Value = Value;
            void Key(string label,int left,int top,int width,Action act,bool on=false)
            {
                panel.Area(left,top,width,search?100:104,on?Accent:Tile,_=>act());
                panel.Label(label,left+4,top,width-8,search?100:104,label.Length==1?42:search?26:29,on?Ink:Color.white,TextAnchor.MiddleCenter,true);
            }
            var rows = punctuation
                ? shift && !search ? new[] { "1234567890", "[]{}%^*+=\\", "|~<>`" } : new[] { "1234567890", "-/:;()$&@\"", ".,?!'_#" }
                : shift && !search ? new[] { "QWERTYUIOP", "ASDFGHJKL", "ZXCVBNM" } : new[] { "qwertyuiop", "asdfghjkl", "zxcvbnm" };
            int y0 = search?150:240, step = search?112:118;
            for (int y=0; y<3; y++)
            {
                int left = x0+(y==1 && rows[1].Length==9 ? pitch/2 : y==2 ? pitch*3/2 : 0);
                foreach (char c in rows[y])
                {
                    Key(c.ToString(),left,y0+y*step,w,()=>Type(c));
                    left += pitch;
                }
            }
            if (!search) Key("Shift",x0,y0+2*step,pitch*3/2-8,()=>{ shift=!shift; redraw(); },shift);
            Key("Delete",x0+pitch*17/2,y0+2*step,pitch*3/2-8,Delete);
            int bottom = y0+3*step;
            Key(punctuation?"abc":"123",x0,bottom,pitch*3/2-8,()=>{ punctuation=!punctuation; shift=false; redraw(); });
            if (search)
            {
                Key("Space",x0+pitch*3/2,bottom,pitch*13/2-8,()=>Type(' '));
                Key("Clear",x0+pitch*8,bottom,pitch*2-8,()=>Value="");
                results = null;
                ShowFound();
                return;
            }
            Key(".",x0+pitch*3/2,bottom,w,()=>Type('.'));
            if (name=="Server") { Key("-",x0+pitch*5/2,bottom,w,()=>Type('-')); Key(":",x0+pitch*7/2,bottom,w,()=>Type(':')); }
            int space = name=="Server"?pitch*9/2:pitch*5/2;
            Key("Space",x0+space,bottom,pitch*13/2-space-8,()=>Type(' '));
            Key("Clear",x0+pitch*13/2,bottom,pitch*3/2-8,()=>Value="");
            Key("Done",x0+pitch*8,bottom,pitch*2-8,()=>submit(),true);
        }

        Text typing; // What to search for, shown until something is typed.
        List<JToken> found;
        string foundFor;
        int asking;
        GameObject results;

        // Results follow the typing after a short pause.
        async void Suggest()
        {
            if (typing) typing.enabled = query.Length==0;
            int ticket = ++asking;
            var cancel = page.Token;
            var term = query.Trim();
            if (term==foundFor) return;
            try
            {
                await Task.Delay(term.Length==0?0:280,cancel);
                if (ticket!=asking || cancel.IsCancellationRequested) return;
                List<JToken> works = null;
                if (term.Length>0) works = Videos((await api.Send("GET","search?limit=100&q="+Escape(term),null,cancel))["works"]).ToList();
                if (ticket!=asking || cancel.IsCancellationRequested) return;
                found = works;
                foundFor = term;
                ShowFound();
            }
            catch (OperationCanceledException) { }
            catch (UnauthorizedAccessException) { if (!cancel.IsCancellationRequested) ForgetSession(); }
            catch
            {
                if (ticket!=asking || cancel.IsCancellationRequested) return;
                found = null;
                foundFor = null;
                ShowFound("Couldn’t search. Check your connection.");
            }
        }

        void ShowFound(string problem=null)
        {
            panel.Discard(results);
            results = panel.Layer(()=>
            {
                if (found==null || found.Count==0)
                {
                    string say = problem ?? (found==null?"":"No videos match “"+foundFor+"”");
                    panel.Label(say,812,300,576,120,31,Muted,TextAnchor.MiddleCenter);
                    return;
                }
                panel.Label(found.Count==1?"1 result":found.Count>=100?"Top 100 results":found.Count+" results",812,112,320,58,29,Muted);
                if (found.Count>6) panel.Button("See all",1206,110,190,()=>Push(()=>ShowGrid(new Catalog(foundFor,found) {Search=true})),false,60);
                for (int i=0; i<Math.Min(6,found.Count); i++) Poster(found[i],812+i%3*199,184+i/3*326,186,246);
            });
        }
    }
}
