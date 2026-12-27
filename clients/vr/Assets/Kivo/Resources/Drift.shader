Shader "Kivo/Drift" {
 // Snow and sparks. Every vertex carries a seed, so nothing is simulated on the CPU.
 Properties { _Color("Colour",Color)=(1,1,1,1) }
 SubShader {
    Tags { "Queue"="Transparent" }
    Blend One One ZWrite Off Cull Off
    Pass {
        CGPROGRAM
        #pragma vertex vert
        #pragma fragment frag
        #pragma multi_compile_instancing
        #include "UnityCG.cginc"
        struct Input { float4 vertex:POSITION; float4 tint:COLOR; float2 uv:TEXCOORD0; UNITY_VERTEX_INPUT_INSTANCE_ID };
        struct Output { float4 pos:SV_POSITION; float2 uv:TEXCOORD0; half3 tint:TEXCOORD1; UNITY_VERTEX_OUTPUT_STEREO };
        float4 _Color,_Low,_Span,_Motion; // motion: wind x, rise per second, sway, spark
        float _HouseLights;
        Output vert(Input i) {
            Output o;
            UNITY_SETUP_INSTANCE_ID(i);
            UNITY_INITIALIZE_OUTPUT(Output,o);
            UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
            float3 s=i.vertex.xyz;
            float t=_Time.y,life=frac(s.y+t*_Motion.y*(.6+.8*s.z)/_Span.y);
            float3 at=float3(frac(s.x+t*_Motion.x/_Span.x),life,s.z);
            if (_Motion.w>.5) at.xz=.5+(s.xz-.5)*(.18+.82*life);
            float3 p=_Low.xyz+at*_Span.xyz;
            p.xz+=_Motion.z*float2(sin(t*.9+s.x*40+life*9),cos(t*.7+s.z*40+life*7));
            float4 view=mul(UNITY_MATRIX_V,mul(unity_ObjectToWorld,float4(p,1)));
            view.xy+=(i.uv-.5)*_Low.w*(.5+i.tint.r);
            o.pos=mul(UNITY_MATRIX_P,view);
            o.uv=i.uv*2-1;
            float fade=_Motion.w>.5?(1-life)*(1-life):saturate(life*8)*saturate((1-life)*8);
            o.tint=_Color.rgb*fade*(.3+.7*i.tint.g)*(.1+.9*_HouseLights);
            return o;
        }
        half4 frag(Output i):SV_Target { half s=saturate(1-dot(i.uv,i.uv)); return half4(i.tint*s,1); }
        ENDCG
    }
 }
}
