Shader "Kivo/Water" {
 
 Properties { _Blur("Reflection blur",Float)=1.1 }
 SubShader {
    Tags { "Queue"="Geometry+450" }
    Cull Off ZWrite Off Blend One OneMinusSrcAlpha
    Pass {
        CGPROGRAM
        #pragma vertex vert
        #pragma fragment frag
        #pragma target 3.0
        #pragma multi_compile_instancing
        #include "UnityCG.cginc"
        #include "Stars.cginc"
        struct Input { float4 vertex:POSITION; UNITY_VERTEX_INPUT_INSTANCE_ID };
        struct Output { float4 pos:SV_POSITION; float3 p:TEXCOORD0; float3 eye:TEXCOORD1; UNITY_VERTEX_OUTPUT_STEREO };
        float _HouseLights;
        Output vert(Input i) {
            Output o;
            UNITY_SETUP_INSTANCE_ID(i);
            UNITY_INITIALIZE_OUTPUT(Output,o);
            UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
            o.pos=UnityObjectToClipPos(i.vertex);
            o.p=i.vertex.xyz;
            o.eye=mul(unity_WorldToObject,float4(_WorldSpaceCameraPos,1)).xyz;
            return o;
        }
        float _Blur;
        sampler2D _ScreenGlow;
        float4 _ScreenShape; // centre height, distance, width, height
        // Laid over the upside-down shore: depth, ripples and the picture's reflection.
        float4 frag(Output i):SV_Target {
            float3 eye=i.eye-i.p;
            float far=length(eye);
            eye/=far;
            float2 q=i.p.xz;
            float2 r=float2(noise2(q*float2(1.3,3.1)+_Time.y*.21),noise2(q*float2(1.5,3.7)+9-_Time.y*.17))
                    +.5*float2(noise2(q*float2(4.1,8.3)-_Time.y*.3),noise2(q*float2(4.7,9.1)+_Time.y*.33))-.75;
            float3 n=normalize(float3(r.x*.05,1,r.y*.085));
            float fresnel=.05+.95*pow(1-saturate(eye.y),4);
            float3 ray=reflect(-eye,n);
            float2 hit=(i.p+ray*(_ScreenShape.y-i.p.z)/max(ray.z,.03)).xy;
            float2 uv=float2(hit.x/_ScreenShape.z+.5,(hit.y-_ScreenShape.x)/_ScreenShape.w+.5);
            float2 edge=smoothstep(-.06*_Blur,.06*_Blur,uv)*smoothstep(-.06*_Blur,.06*_Blur,1-uv);
            float seen=edge.x*edge.y*step(.03,ray.z)*step(i.p.z,_ScreenShape.y);
            float3 film=tex2Dlod(_ScreenGlow,float4(saturate(uv),0,_Blur)).rgb*seen;
            float depth=lerp(.72,.06,saturate(fresnel*1.5));
            float3 c=film*(.10+.75*fresnel)+float3(.0008,.0022,.0032)*depth*(.3+.7*_HouseLights);
            return float4(c,saturate(max(depth,seen*.85*saturate(dot(film,1)*5))));
        }
        ENDCG
    }
 }
}
