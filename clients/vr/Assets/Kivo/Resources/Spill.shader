Shader "Kivo/Spill" {
 Properties { _MainTex("Picture",2D)="black" {} }
 SubShader {
    Pass {
        ZTest Always ZWrite Off Cull Off
        Blend SrcAlpha OneMinusSrcAlpha
        CGPROGRAM
        #pragma vertex vert_img
        #pragma fragment frag
        #include "UnityCG.cginc"
        sampler2D _MainTex;
        float2 _Flip;
        float _Blend;
        float4 frag(v2f_img i):SV_Target {
            float2 uv=float2(i.uv.x,i.uv.y*_Flip.x+_Flip.y);
            // Four taps per cell keep small highlights from flickering in and out.
            float2 d=float2(1/256.,1/128.);
            float3 c=tex2D(_MainTex,uv+d).rgb+tex2D(_MainTex,uv-d).rgb
                    +tex2D(_MainTex,uv+float2(d.x,-d.y)).rgb+tex2D(_MainTex,uv+float2(-d.x,d.y)).rgb;
            return float4(c*.25,_Blend);
        }
        ENDCG
    }
 }
}
