using System;
using UnityEngine;
using UnityEngine.InputSystem;
using UnityEngine.XR;
using Features = UnityEngine.XR.CommonUsages;

namespace Kivo.VR
{
    internal sealed class Hand : IDisposable
    {
        readonly InputActionMap actions;
        readonly InputAction aimPosition, aimRotation, aimTracked, devicePosition, deviceRotation;
        readonly InputAction trigger, back, primary, grip, stick;
        readonly XRNode node;
        readonly LineRenderer ray;
        readonly Transform dot;
        readonly InputAction previous, next;
        bool latched, hovered, held, reportedClick;
        float repeatAt;
        int repeats;
        bool skimming;
        Vector3 restingAim;
        bool resting;
        string source;
        public bool Aiming { get; private set; }
        public bool Click { get; private set; }
        public bool Used { get; private set; }
        public bool Primary => primary.WasPressedThisFrame();
        public bool Down => held || primary.IsPressed();

        public Hand(bool left, Material material)
        {
            node = left ? XRNode.LeftHand : XRNode.RightHand;
            var path = left ? "<XRController>{LeftHand}/" : "<XRController>{RightHand}/";
            actions = new InputActionMap(left ? "Left" : "Right");
            InputAction Bind(string name, bool button = false) => actions.AddAction(name.Replace("/","_"),
                button ? InputActionType.Button : InputActionType.Value, path + name);
            aimPosition = Bind("pointer/position");
            aimPosition.AddBinding(path+"pointerPosition");
            aimRotation = Bind("pointer/rotation");
            aimRotation.AddBinding(path+"pointerRotation");
            aimTracked = Bind("pointer/isTracked",true);
            devicePosition = Bind("devicePosition");
            deviceRotation = Bind("deviceRotation");
            trigger = Bind("triggerPressed", true);
            trigger.AddBinding(path+"trigger");
            back = Bind("secondaryButton", true);
            primary = Bind("primaryButton", true);
            if (left)
            {
                previous = Bind("faceButtonOutside",true);
                next = Bind("faceButtonInside",true);
            }
            if (!left)
            {
                primary.AddBinding(path + "faceButtonBottom");
                back.AddBinding(path + "faceButtonOutside");
            }
            grip = Bind("gripPressed", true);
            stick = Bind("primary2DAxis");
            actions.Enable();
            ray = new GameObject(actions.name).AddComponent<LineRenderer>();
            ray.sharedMaterial = material;
            ray.startWidth = .004f;
            ray.endWidth = .002f;
            ray.positionCount = 2;
            dot = GameObject.CreatePrimitive(PrimitiveType.Sphere).transform;
            UnityEngine.Object.Destroy(dot.GetComponent<Collider>());
            dot.GetComponent<Renderer>().sharedMaterial = material;
        }

        static bool Valid(Vector3 p, Quaternion q, bool tracked) =>
            Quaternion.Dot(q,q) > .9f && (tracked || p.sqrMagnitude > .0001f);

        // Aim and grip have independent tracking flags. Some runtimes report
        // usable poses before setting the controller's global isTracked bit.
        string Pose(UnityEngine.XR.InputDevice device, out Ray aim)
        {
            var p = aimPosition.ReadValue<Vector3>();
            var q = aimRotation.ReadValue<Quaternion>();
            string kind = "aim";
            if (!Valid(p,q,aimTracked.IsPressed()))
            {
                kind = "grip";
                p = devicePosition.ReadValue<Vector3>();
                q = deviceRotation.ReadValue<Quaternion>();
                if (!Valid(p,q,false))
                {
                    kind = "XR node";
                    if (!device.TryGetFeatureValue(Features.devicePosition,out p) ||
                        !device.TryGetFeatureValue(Features.deviceRotation,out q) || !Valid(p,q,false))
                    {
                        aim = default;
                        return "none";
                    }
                }
            }
            aim = new Ray(p,q.normalized * Vector3.forward);
            return kind;
        }

        public void Tick(Cinema app, Panel panel)
        {
            var device = InputDevices.GetDeviceAtXRNode(node);
            var kind = Pose(device,out var aim);
            Aiming = kind != "none";
            if (source != kind)
            {
                source = kind;
                Debug.Log($"KivoHands {node} source={source} node={device.isValid} aimBindings={aimRotation.controls.Count} triggerBindings={trigger.controls.Count}");
            }
            bool pressed = trigger.IsPressed() ||
                (device.TryGetFeatureValue(Features.triggerButton,out bool down) && down) ||
                (device.TryGetFeatureValue(Features.trigger,out float pressure) && pressure > (held ? .35f : .65f));
            Click = !held && (pressed || trigger.WasPressedThisFrame());
            held = pressed;
            if (!panel.Navigating) resting=false;
            if (Aiming && panel.Navigating)
            {
                if (!resting) { restingAim=aim.direction; resting=true; }
                if (Click || Vector3.Angle(aim.direction,restingAim)>6) panel.UsePointer();
            }
            ray.enabled = Aiming && panel.Visible && !panel.Navigating;
            dot.gameObject.SetActive(ray.enabled);
            if (Aiming)
            {
                var hit = panel.Point(aim,Click,held,this,out var end);
                ray.SetPosition(0,aim.origin);
                ray.SetPosition(1,end);
                dot.position = end;
                dot.localScale = Vector3.one * (hit ? .025f : .014f);
                if (hit && (!hovered || Click) && device.isValid)
                    device.SendHapticImpulse(0, Click ? .42f : .13f, .022f);
                hovered = hit;
                if (Click && !hit) app.TogglePanel();
                if (hit && Click && !reportedClick)
                {
                    reportedClick = true;
                    Debug.Log($"KivoHands {node} first panel selection");
                }
            }
            else
            {
                hovered = false;
                panel.Release(this);
            }
            if (previous?.WasPressedThisFrame()==true) app.Step(-1);
            if (next?.WasPressedThisFrame()==true) app.Step(1);
            if (back.WasPressedThisFrame()) app.Back();
            if (grip.WasPressedThisFrame()) app.Center();
            Vector2 v = stick.ReadValue<Vector2>();
            Used = Click || Primary || back.WasPressedThisFrame() || grip.WasPressedThisFrame() || v.magnitude > .72f ||
                previous?.WasPressedThisFrame()==true || next?.WasPressedThisFrame()==true;
            if (v.magnitude < .3f)
            {
                latched = false;
                repeats = 0;
                if (skimming) { skimming = false; app.EndSkim(); }
            }
            // Holding sideways during a movie runs along the timeline. Volume moves one step a push.
            bool along = Mathf.Abs(v.x) > Mathf.Abs(v.y);
            bool steady = app.OnTransport ? along || skimming : app.Browsing;
            if (v.magnitude < .72f || (latched && (!steady || Time.unscaledTime<repeatAt))) return;
            repeatAt=Time.unscaledTime+(latched?.19f:.42f);
            latched = true;
            if (app.OnTransport && (along || skimming))
            {
                skimming = true;
                if (along) app.Skim(v.x > 0 ? 1 : -1,repeats++);
                return;
            }
            if (node==XRNode.LeftHand && panel.Visible && !app.OnTransport)
            {
                app.Navigate(v);
                return;
            }
            if (Mathf.Abs(v.x) > Mathf.Abs(v.y)) app.Step(v.x > 0 ? 1 : -1);
            else app.Vertical(v.y > 0 ? 1 : -1);
        }

        public void Dispose() => actions.Dispose();
    }
}
