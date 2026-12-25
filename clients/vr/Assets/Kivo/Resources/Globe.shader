Shader "Kivo/Globe" {
 Properties { _MainTex("Surface", 2D)="white" {} }
 SubShader {
    Tags { "RenderType"="Opaque" }
    CGPROGRAM
    #pragma surface surf Standard
    #pragma target 3.0
    struct Input { float2 uv_MainTex; float3 viewDir; };
    sampler2D _MainTex;
    void surf(Input i,inout SurfaceOutputStandard o) {
        o.Albedo=tex2D(_MainTex,i.uv_MainTex).rgb;
        o.Smoothness=.09;
        float rim=1-saturate(dot(normalize(i.viewDir),o.Normal));
        o.Emission=float3(.06,.35,.82)*pow(rim,4)+float3(.001,.006,.018);
    }
    ENDCG
 }
}
