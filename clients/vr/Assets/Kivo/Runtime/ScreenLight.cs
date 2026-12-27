using UnityEngine;

namespace Kivo.VR
{
    internal sealed partial class Rooms
    {
        // A tiny, slowly blended copy of the picture. Room shaders read its last mip
        // levels as the light leaving the screen, so nothing is read back from the GPU.
        RenderTexture glow;
        Material blend;

        void Spill(Texture image,bool reset)
        {
            if (!place.FilmLight) return;
            if (!glow)
            {
                glow=Own(new RenderTexture(64,32,0,RenderTextureFormat.ARGB32,RenderTextureReadWrite.sRGB)
                {
                    useMipMap=true, autoGenerateMips=true, filterMode=FilterMode.Trilinear, wrapMode=TextureWrapMode.Clamp
                });
                glow.Create();
                blend=Own(new Material(Resources.Load<Shader>("Spill")));
                reset=true;
            }
            blend.SetFloat("_Blend",reset?1:1-Mathf.Exp(-Time.unscaledDeltaTime*7));
            blend.SetVector("_Flip",new Vector4(surface.mainTextureScale.y,surface.mainTextureOffset.y,0,0));
            var previous=RenderTexture.active;
            Graphics.Blit(image?image:Texture2D.blackTexture,glow,blend);
            RenderTexture.active=previous;
            Shader.SetGlobalTexture("_ScreenGlow",glow);
        }
    }
}
