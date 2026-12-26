Shader "Kivo/Embers" {
 Properties { _Color("Flame",Color)=(1,.4,.1,1) }
 SubShader {
    Tags { "Queue"="Transparent" "RenderType"="Transparent" }
    Blend One One
    ZWrite Off
    Cull Off
    Pass {
        CGPROGRAM
        #pragma vertex vert
        #pragma fragment frag
        #pragma multi_compile_instancing
        #include "UnityCG.cginc"
        struct Input { float4 vertex:POSITION; float2 uv:TEXCOORD0; UNITY_VERTEX_INPUT_INSTANCE_ID };
        struct Output { float4 pos:SV_POSITION; float2 uv:TEXCOORD0; UNITY_VERTEX_OUTPUT_STEREO };
        Output vert(Input i) {
            Output o;
            UNITY_SETUP_INSTANCE_ID(i);
            UNITY_INITIALIZE_OUTPUT(Output,o);
            UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
            o.pos=UnityObjectToClipPos(i.vertex);
            o.uv=i.uv;
            return o;
        }
        float _HouseLights;
        float n(float2 p) {
            float3 q=frac(p.xyx*.1031);
            q+=dot(q,q.yzx+33.33);
            return frac((q.x+q.y)*q.z);
        }
        float noise(float2 p) {
            float2 b=floor(p), f=frac(p);
            f=f*f*(3-2*f);
            return lerp(lerp(n(b),n(b+float2(1,0)),f.x),lerp(n(b+float2(0,1)),n(b+1),f.x),f.y);
        }
        float4 frag(Output i):SV_Target {
            float2 uv=i.uv;
            float2 p=float2(uv.x*6,uv.y*2-_Time.y*2);
            float curl=noise(p)*.32+noise(p*2.6)*.18+noise(p*6)*.06;
            float heat=(.38+curl-uv.y-1.46*pow(abs(uv.x-.5),1.7))*2.3;
            float falloff=smoothstep(0,.18,uv.y)*smoothstep(0,.24,min(uv.x,1-uv.x));
            float3 color=lerp(float3(1,.042,.001),float3(1,.63,.091),saturate(heat-.32));
            return float4(color*smoothstep(0,.5,heat)*falloff*saturate(_HouseLights*1.45),1);
        }
        ENDCG
    }
 }
}
