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
        Rooms room;
        KivoApi api;
        Playback player;
        CancellationTokenSource page = new();
        readonly Stack<Action> history = new();
        readonly List<Texture2D> posters = new();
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
            head.fieldOfView = 72;
            head.clearFlags = CameraClearFlags.SolidColor;
            head.backgroundColor = Hex(0x040510);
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
            server = PlayerPrefs.GetString("server","https://");
            volume = PlayerPrefs.GetInt("volume",75);
            scene = PlayerPrefs.GetInt("scene",0);
            scale = PlayerPrefs.GetFloat("scale",1);
            lights = PlayerPrefs.GetFloat("lights",.65f);
            lift = PlayerPrefs.GetFloat("lift",0);
            room = new Rooms(world,scene);
            room.Sit(SeatIndex);
            if (Keyboard.current != null) Keyboard.current.onTextInput += Type;
            Login();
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
            room.Tick(player?.Picture, scale, lift, lights, player != null && !player.Paused);
            if (moving) return;
            panel.BeginFrame();
            left.Tick(this,panel);
            right.Tick(this,panel);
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
                    if (kb.rightArrowKey.wasPressedThisFrame) Step(1);
                    if (kb.leftArrowKey.wasPressedThisFrame) Step(-1);
                }
            }
            var mouse = Mouse.current;
            if (mouse == null || XRSettings.enabled) return;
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

        void OnApplicationFocus(bool focus) { if (!focus && XRSettings.enabled) player?.Pause(true); }
        void OnApplicationPause(bool pause) { if (pause) player?.Pause(true); }
        void OnDestroy()
        {
            page.Cancel();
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
            foreach (var texture in posters) Destroy(texture);
            posters.Clear();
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
            panel.Label("Kivo",42,24,165,80,56,Accent,bold:true);
            panel.Label(title,207,24,660,80,41,bold:true);
            if (history.Count > 0) panel.Button("Back",884,26,146,Back);
            panel.Button("Room",1044,26,166,()=>Push(Settings));
            panel.Button("Center",1224,26,174,Center);
        }

        void Login()
        {
            history.Clear();
            Begin(Login);
            panel.Label("Kivo",72,44,560,113,86,Accent,bold:true);
            panel.Label("Your private cinema",76,161,900,64,46,bold:true);
            panel.Label("Server",76,280,255,80);
            panel.Button(server,330,280,1030,()=>Push(()=>KeyboardPage("Server",Back)));
            panel.Label("Username",76,392,255,80);
            panel.Button(username,330,392,1030,()=>Push(()=>KeyboardPage("Username",Back)));
            panel.Label("Password",76,504,255,80);
            panel.Button(new string('•',password.Length),330,504,1030,()=>Push(()=>KeyboardPage("Password",Back)));
            panel.Button("Sign in",330,630,350,SignIn,true);
            panel.Button("Explore rooms",705,630,315,()=>Push(Settings));
            panel.Button("Quit",1045,630,315,()=>Application.Quit());
            panel.Label("Trigger to select    /    Grip to center    /    B to go back",76,753,1300,60,30,Muted);
        }

        async void SignIn()
        {
            Begin(Login);
            var cancel = page.Token;
            panel.Label("Signing in…",70,330,1100,120);
            try
            {
                api?.Dispose();
                api = new KivoApi(server);
                string client = PlayerPrefs.GetString("client",Guid.NewGuid().ToString());
                PlayerPrefs.SetString("client",client);
                await api.Login(username,password,client);
                if (cancel.IsCancellationRequested) return;
                password = "";
                PlayerPrefs.SetString("server",api.Server);
                PlayerPrefs.Save();
                Home();
            }
            catch (ArgumentException) { if (!cancel.IsCancellationRequested) Message("Enter an HTTPS server address without a path.",Login); }
            catch { if (!cancel.IsCancellationRequested) Message("Sign-in failed. Check the address, username and password.",Login); }
        }

        async void Logout()
        {
            Begin(Login);
            panel.Label("Signing out…",70,330,1100,120);
            try { await api.Send("DELETE","sessions/current"); }
            catch (UnauthorizedAccessException) { }
            catch { Message("Couldn’t revoke this session. Try again.",Logout); return; }
            api.Dispose();
            api = null;
            username = query = "";
            Login();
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
