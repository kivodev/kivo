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
        bool centered;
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
            scene = Mathf.Clamp(PlayerPrefs.GetInt("scene",0),0,Rooms.Names.Length-1);
            room = new Rooms(world,scene);
            LoadRoom();
            room.Sit(SeatIndex);
            if (Keyboard.current != null) Keyboard.current.onTextInput += Type;
            StartSession();
        }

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
            if (!centered && (!XRSettings.enabled || Time.frameCount > 15))
            {
                Center();
                centered = true;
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
            if (!panel.Point(head.ScreenPointToRay(mouse.position.ReadValue()),click,out _) && click) TogglePanel();
        }

        public bool OnTransport => transport;
        public void Navigate(Vector2 v)
        {
            var dir=Mathf.Abs(v.x)>Mathf.Abs(v.y)?new Vector2(Mathf.Sign(v.x),0):new Vector2(0,-Mathf.Sign(v.y));
            panel.Navigate(dir,false);
        }

        void HeadPointer()
        {
            bool fallback = XRSettings.enabled && !left.Aiming && !right.Aiming;
            var pad = fallback ? Gamepad.current : null;
            bool primary = left.Primary || right.Primary || pad?.buttonSouth.wasPressedThisFrame == true;
            bool select = fallback && (left.Click || right.Click ||
                pad?.leftTrigger.wasPressedThisFrame == true || pad?.rightTrigger.wasPressedThisFrame == true);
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
                bool hit = panel.Point(look,select || primary,out var end);
                headPointer.position = end;
                headPointer.localScale = Vector3.one * (hit ? .024f : .012f);
                if (hit) return;
            }
            if (select || (primary && preview)) TogglePanel();
            else if (primary && panel.Visible && !transport) panel.Navigate(Vector2.zero,true);
            else if (primary) TogglePlay();
        }

        void OnApplicationFocus(bool focus) { if (!focus && XRSettings.enabled) player?.Pause(true); }
        void OnApplicationPause(bool pause) { if (pause) player?.Pause(true); }
        void OnDestroy()
        {
            page.Cancel();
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
            if (player != null && transport) { player.Seek(player.Position+direction*10000); Wake(); }
            else (direction > 0 ? next : prev)?.Invoke();
        }
        public void Vertical(int direction)
        {
            if (scroll!=null) { scroll(-direction); return; }
            if (player == null || !transport) { Step(-direction); return; }
            player.SetVolume(volume+direction*5);
            volume = player.Volume;
            PlayerPrefs.SetInt("volume",volume);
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
            panel.Visible = !panel.Visible;
            if (panel.Visible) Wake();
        }
        public void Back()
        {
            if (preview) { TogglePanel(); return; }
            if (transport) { ExitMovie(); return; }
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
            panel.Label(title,44,24,1020,80,47,bold:true);
            if (history.Count>0) panel.Button("Back",1170,24,226,Back);
        }

        void Login()
        {
            history.Clear();
            ClearArt();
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
            panel.Label("Sign in with code",70,54,1020,90,56,bold:true);
            panel.Button("Back",1130,60,240,Back);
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
            panel.Label("Sign in with password",76,60,1020,92,52,bold:true);
            panel.Button("Back",1130,60,230,Back);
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
            panel.Label("Signing out…",70,330,1100,120);
            try { await api.Send("DELETE","sessions/current"); }
            catch (UnauthorizedAccessException) { }
            catch
            {
                Message("Couldn’t reach Kivo to revoke this session.",Logout);
                panel.Button("Sign out on headset only",735,454,557,ForgetSession);
                return;
            }
            ForgetSession();
        }

        void Message(string message, Action retry)
        {
            Begin(retry);
            panel.Label(message,70,252,1300,164,43);
            panel.Button("Try again",70,454,285,retry,true);
            if (history.Count > 0) panel.Button("Back",380,454,245,Back);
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
            }
        }

        void Type(char c)
        {
            if (editField != null && !char.IsControl(c) && Value.Length < (editField=="Search" ? 200 : 512)) Value += c;
        }
        void Delete() { if (editField != null && Value.Length > 0) Value = Value.Substring(0, Value.Length-1); }

        void KeyboardPage(string name, Action done)
        {
            Begin(()=>KeyboardPage(name,done));
            editField = name;
            submit = done;
            if (name=="Search") Rail();
            panel.Label(name,48,22,750,72,44,bold:true);
            panel.Button("Back",1190,22,195,Back);
            editing = panel.Label("",48,111,1320,80,40,Accent);
            Value = Value;
            var rows = shift ? new[] { "!@#$%^&*()_+", "QWERTYUIOP{}", "ASDFGHJKL:\"|", "ZXCVBNM<>?~" }
                : new[] { "1234567890-=", "qwertyuiop[]", "asdfghjkl;'\\", "zxcvbnm,./`" };
            for (int y=0; y<rows.Length; y++)
            {
                int x = 56;
                foreach (char c in rows[y])
                {
                    panel.Button(c.ToString(),x,210+y*111,99,()=>Type(c),false,96);
                    x+=111;
                }
            }
            panel.Button("Shift",56,680,190,()=>{shift=!shift; redraw();},shift);
            panel.Button("Space",260,680,364,()=>Type(' '));
            panel.Button("Delete",640,680,212,Delete);
            panel.Button("Clear",868,680,196,()=>Value="");
            panel.Button(name=="Search"?"Search":"Done",1080,680,296,submit,true);
        }
    }
}
