using System;
using UnityEngine;
using UnityEngine.InputSystem;
using UnityEngine.XR;

namespace Kivo.VR
{
    internal sealed class Hand : IDisposable
    {
        readonly InputActionMap actions;
        readonly InputAction position, rotation, tracked, trigger, back, primary, grip, stick;
        readonly XRNode node;
        readonly LineRenderer ray;
        readonly Transform dot;
        readonly InputAction previous, next;
        bool latched, hovered;

        public Hand(bool left, Material material)
        {
            node = left ? XRNode.LeftHand : XRNode.RightHand;
            var path = left ? "<XRController>{LeftHand}/" : "<XRController>{RightHand}/";
            actions = new InputActionMap(left ? "Left" : "Right");
            InputAction Bind(string name, bool button = false) => actions.AddAction(name,
                button ? InputActionType.Button : InputActionType.Value, path + name);
            position = Bind("pointerPosition");
            rotation = Bind("pointerRotation");
            tracked = Bind("isTracked", true);
            trigger = Bind("triggerPressed", true);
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
            ray.startWidth = .003f;
            ray.endWidth = .001f;
            ray.positionCount = 2;
            dot = GameObject.CreatePrimitive(PrimitiveType.Sphere).transform;
            UnityEngine.Object.Destroy(dot.GetComponent<Collider>());
            dot.GetComponent<Renderer>().sharedMaterial = material;
        }

        public void Tick(Cinema app, Panel panel)
        {
            bool active = tracked.IsPressed();
            ray.enabled = active && panel.Visible;
            dot.gameObject.SetActive(ray.enabled);
            if (!active) return;
            var aim = new Ray(position.ReadValue<Vector3>(), rotation.ReadValue<Quaternion>() * Vector3.forward);
            var click = trigger.WasPressedThisFrame();
            var hit = panel.Point(aim,click,out var end);
            ray.SetPosition(0,aim.origin);
            ray.SetPosition(1,end);
            dot.position = end;
            dot.localScale = Vector3.one * (hit ? .025f : .014f);
            if (hit && (!hovered || click))
                InputDevices.GetDeviceAtXRNode(node).SendHapticImpulse(0, click ? .42f : .13f, .022f);
            hovered = hit;
            if (click && !hit) app.TogglePanel();
            if (previous?.WasPressedThisFrame()==true) app.Step(-1);
            if (next?.WasPressedThisFrame()==true) app.Step(1);
            if (back.WasPressedThisFrame()) app.Back();
            if (primary.WasPressedThisFrame()) app.TogglePlay();
            if (grip.WasPressedThisFrame()) app.Center();
            Vector2 v = stick.ReadValue<Vector2>();
            if (v.magnitude < .3f) latched = false;
            if (latched || v.magnitude < .72f) return;
            latched = true;
            if (Mathf.Abs(v.x) > Mathf.Abs(v.y)) app.Step(v.x > 0 ? 1 : -1);
            else app.Vertical(v.y > 0 ? 1 : -1);
        }

        public void Dispose() => actions.Dispose();
    }
}
