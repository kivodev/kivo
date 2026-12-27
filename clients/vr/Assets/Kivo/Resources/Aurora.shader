Shader "Kivo/Aurora" {
 Properties { _Aurora("Strength of the lights",Float)=1 }
 SubShader {
    Tags { "Queue"="Geometry+400" }
    Cull Front ZWrite Off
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
        // Curtains hang along slow arcs around the northern sky.
        float3 aurora(float3 d) {
            float a=atan2(d.x,d.z),t=_Time.y;
            float3 sum=0;
            float north=smoothstep(-.95,-.35,cos(a));
            for (int k=0;k<3;k++) {
                float base=.13+.12*k+.075*sin(a*1.6+k*2.1+t*.041)+.10*(noise2(float2(a*2.3+k*7,t*.035))-.5)+.022*sin(a*13+k+t*.11);
                float e=(d.y-base)/(.30+.09*k);
                if (e<=0) continue;
                float swirl=noise2(float2(a*7+k*3,t*.07));
                float rays=.32+1.1*noise2(float2(a*34+swirl*7+k*11,t*.09))*(.55+.45*noise2(float2(a*105+swirl*9,k)));
                float gate=smoothstep(.22,.72,noise2(float2(a*1.25+k*5.3,t*.026+k)));
                float body=smoothstep(0,.075,e)*exp2(-e*3.3);
                float3 hue=lerp(float3(.07,.95,.42),float3(.10,.55,.62),smoothstep(.1,.45,e));
                hue=lerp(hue,float3(.50,.13,.66),smoothstep(.35,1.0,e));
                sum+=hue*body*lerp(rays,.75,saturate(e*.55))*gate;
            }
            return sum*north*.42;
        }
        float _Aurora;
        float3 heaven(float3 d,float pixel) {
            float3 c=lerp(float3(.011,.026,.040),float3(.0016,.0035,.0125),smoothstep(0,.5,d.y));
            float3 veil=aurora(d)*_Aurora;
            c+=float3(.012,.075,.048)*exp2(-7*d.y)*(.6+.4*d.z)*lerp(.18,1,_Aurora);
            c+=starfield(d,pixel)*.8*smoothstep(0,.12,d.y)*saturate(1-dot(veil,1)*.8);
            return c+veil;
        }
        float _Water;
        float4 frag(Output i):SV_Target {
            float3 d=normalize(i.p);
            float pixel=length(fwidth(d));
            float still=1;
            if (d.y<0) {
                // Below the horizon is the lake, holding the same sky.
                float2 q=d.xz*(-_Water/max(-d.y,.004));
                float calm=saturate(1.2-length(q)*.012);
                float2 ripple=float2(noise2(q*float2(.9,2.1)+_Time.y*.12),noise2(q*float2(1.1,2.6)+7-_Time.y*.10))-.5;
                d.y=max(.001,-d.y+ripple.y*.05*calm);
                d.x+=ripple.x*.03*calm;
                d=normalize(d);
                pixel*=1.6;
                still=.72;
            }
            float3 c=heaven(d,pixel)*still*(.3+.7*_HouseLights);
            float speck=frac(sin(dot(i.pos.xy,float2(12.9898,78.233)))*43758.5453);
            c+=(speck-.5)*(.0012+.011*sqrt(saturate(c.g)));
            return float4(max(0,c),1);
        }
        ENDCG
    }
 }
}
