Shader "Kivo/Finish" {
 Properties { _Color("Tint",Color)=(1,1,1,1) _Grain("Grain", Float)=0 }
 SubShader {
    Tags { "RenderType"="Opaque" }
    CGPROGRAM
    #pragma surface surf Standard fullforwardshadows
    #pragma target 3.0
    struct Input { float3 worldPos; };
    float4 _Color;
    float _Grain;
    float hash(float2 uv) {
        float3 p = frac(uv.xyx * .1031);
        p += dot(p,p.yzx+33.33);
        return frac((p.x+p.y)*p.z);
    }
    float noise(float2 uv) {
        float2 p=floor(uv), s=frac(uv);
        s=s*s*(3-2*s);
        return lerp(lerp(hash(p),hash(p+float2(1,0)),s.x),
                    lerp(hash(p+float2(0,1)),hash(p+1),s.x),s.y);
    }
    void surf(Input i, inout SurfaceOutputStandard o) {
        float3 p = mul(unity_WorldToObject,float4(i.worldPos,1)).xyz;
        float2 uv = p.xz + p.y*float2(.41,.92);
        float n=noise(uv*3.2);
        float grain=noise(float2(uv.x*64+n*4,uv.y*3));
        float variation = lerp(noise(uv*29),grain,_Grain);
        o.Albedo=_Color.rgb*(.69+.26*n+.32*variation);
        o.Smoothness=.13+.18*_Grain+.08*variation;
    }
    ENDCG
 }
 Fallback "Diffuse"
}
