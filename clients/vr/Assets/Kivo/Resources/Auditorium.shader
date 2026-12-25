Shader "Kivo/Auditorium" {
 Properties { _Color("Finish",Color)=(1,1,1,1) _Grain("Timber",Float)=0 }
 SubShader {
    Pass {
        CGPROGRAM
        #pragma vertex vert
        #pragma fragment frag
        #pragma multi_compile_instancing
        #include "UnityCG.cginc"
        struct Input { float4 vertex:POSITION; float3 normal:NORMAL; UNITY_VERTEX_INPUT_INSTANCE_ID };
        struct Output { float4 pos:SV_POSITION; float3 p:TEXCOORD0; float3 n:TEXCOORD1; UNITY_VERTEX_OUTPUT_STEREO };
        float3 _Color;
        float _HouseLights, _Grain;
        Output vert(Input i) {
            Output o;
            UNITY_SETUP_INSTANCE_ID(i);
            UNITY_INITIALIZE_OUTPUT(Output,o);
            UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
            o.pos=UnityObjectToClipPos(i.vertex);
            o.p=i.vertex.xyz;
            o.n=i.normal;
            return o;
        }
        float grain(float2 uv) {
            float3 p=frac(floor(uv).xyx*.1031);
            p+=dot(p,p.yzx+33.33);
            return frac((p.x+p.y)*p.z);
        }
        float4 frag(Output i):SV_Target {
            float3 p=i.p,n=normalize(i.n);
            float3 amber=float3(1,.454,.135);
            float x=abs(p.x);
            float height=p.y+1.2+.49*floor(.5+p.z/1.62);
            float3 illumination=float3(.41,.435,.517)*(.25+.6*saturate(n.y*.72+n.z*.48+.24));
            float weave=grain((p.xy+p.z*float2(.19,.81))*327);
            float shade=.93+.14*weave;
            if (x>9.43) {
                float station=clamp(floor(p.z/3.24+.5),-2,3);
                float2 q=float2(p.z-station*3.24,p.y-1.7+station*.98);
                float beam=exp2(-3.9*abs(q.y)-q.x*q.x*5.2);
                float cone=exp2(-1.6*abs(q.y)-q.x*q.x*4/(.32+abs(q.y)));
                float cove=exp2(-2*abs(7.58-p.y));
                illumination=amber*(.09+1.4*cove+(beam*7+cone*2.4)*step(9.93,x));
                illumination*=.32+.68*abs(n.x);
                shade*=.85+.3*grain(float2(p.z*163,p.y*1.85));
                shade*=smoothstep(-.65,1.6,height);
            } else {
                float along=abs(frac((p.z-.22)*1.851852)-.5);
                float stepGlow=exp2(-4*abs(x-5.25)-6*max(0,height)-along*3);
                illumination+=amber*(.066+stepGlow*6+exp2(-.88*abs(9-x)));
                float seat=abs(frac(p.x/1.05+.5)-.5);
                float ao=1-smoothstep(.35,.46,seat)*.46;
                if (height<1.35 && p.z<7.29 && p.z>-7.28 && abs(x-5.25)>.64)
                    shade*=ao*(.37+.63*smoothstep(.1,1.19,height));
            }
            if (_Grain>.5) shade*=.75+.25*abs(n.x);
            float3 light=illumination*(.09+1.06*_HouseLights);
            return float4(_Color*light*shade,1);
        }
        ENDCG
    }
 }
}
