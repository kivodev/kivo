Shader "Kivo/Ringed" {
 // A planet or moon on a card, with optional rings. Rings and planet shade each other.
 Properties {
    _Dark("Dark bands",Color)=(.3,.1,.05,1) _Pale("Pale bands",Color)=(1,.8,.5,1)
    _Sun("Toward the sun",Vector)=(1,0,0,0) _Ring("Outer edge, card reach, seen through dusk",Vector)=(0,1.08,0,0)
 }
 SubShader {
    Tags { "Queue"="Transparent-10" }
    Cull Off ZWrite Off Blend One OneMinusSrcAlpha
    Pass {
        CGPROGRAM
        #pragma vertex vert
        #pragma fragment frag
        #pragma target 3.0
        #pragma multi_compile_instancing
        #include "UnityCG.cginc"
        #include "Stars.cginc"
        struct Input { float4 vertex:POSITION; float2 uv:TEXCOORD0; UNITY_VERTEX_INPUT_INSTANCE_ID };
        struct Output { float4 pos:SV_POSITION; float2 uv:TEXCOORD0; UNITY_VERTEX_OUTPUT_STEREO };
        float4 _Dark,_Pale,_Sun,_Ring;
        float _HouseLights;
        Output vert(Input i) {
            Output o;
            UNITY_SETUP_INSTANCE_ID(i);
            UNITY_INITIALIZE_OUTPUT(Output,o);
            UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
            o.pos=UnityObjectToClipPos(i.vertex);
            o.uv=(i.uv*2-1)*_Ring.y;
            return o;
        }
        static const float3 pole=float3(0,.966,.259);
        // How solid the rings are at one distance from the planet's centre.
        float ring(float r,float pixel) {
            if (_Ring.x<=0) return 0;
            float t=(r-1.28)/(_Ring.x-1.28);
            float fine=lerp(noise2(float2(t*46,3)),.5,saturate(pixel*40));
            float body=(.45+.55*noise2(float2(t*11,7)))*(.55+.45*fine);
            float gap=1-.88*exp2(-pow((t-.66)/.030,2));
            return body*gap*smoothstep(0,.10,t)*smoothstep(1,.93,t);
        }
        float4 frag(Output i):SV_Target {
            float2 p=i.uv;
            float pixel=length(fwidth(p));
            float r=length(p);
            float disc=smoothstep(1+pixel*.7,1-pixel*.7,r);
            float3 n=float3(p,sqrt(saturate(1-r*r)));
            // The globe itself, banded around its pole.
            float lat=dot(n,pole),lon=atan2(n.x,dot(n,float3(0,-pole.z,pole.y)))*sqrt(saturate(1.02-lat*lat));
            float v=noise2(float2(lon,lat)*float2(4,15));
            lat+=.026*v+.012*noise2(float2(lon*13,lat*46))+.005*noise2(float2(lon*38,lat*110));
            float bands=noise2(float2(lon*.30,lat*8+4))*.46+noise2(float2(lon*.9,lat*23))*.32+noise2(float2(lon*3,lat*71))*.22*saturate(1.4-pixel*30);
            float3 c=lerp(_Dark.rgb,_Pale.rgb,smoothstep(.20,.72,bands));
            float lit=dot(n,_Sun.xyz);
            float day=smoothstep(-.06,.32,lit)*saturate(lit*.75+.30);
            float down=dot(_Sun.xyz,pole),t=-dot(n,pole)/(abs(down)<.02?.02:down);
            if (t>0) day*=1-.72*ring(length(n+_Sun.xyz*t),pixel);
            float air=pow(1-n.z,3);
            c=c*(day+.012)+lerp(_Pale.rgb,float3(.45,.70,1),.6)*air*(.03+.45*day);
            if (_Ring.z>.5) {
                // In a bright sky only the lit part shows.
                float3 moon=_Pale.rgb*(.80+.30*noise2(p*3.1+5))*smoothstep(-.02,.22,lit)*disc;
                return float4(moon*(.06+.94*_HouseLights),0);
            }
            // Rings, in front of the lower half and behind the upper.
            float3 q=float3(p.x,p.y,-p.y*pole.y/pole.z);
            float a=ring(length(q),pixel*2)*.88;
            float along=dot(q,_Sun.xyz);
            float shade=along<0?smoothstep(.96,1.04,length(q-_Sun.xyz*along)):1;
            float3 ice=lerp(lerp(_Dark.rgb,_Pale.rgb,.55),float3(.72,.72,.74),.30)*(.62*shade+.018);
            float front=p.y<0?1:0;
            float hide=a*lerp(1-disc,1,front);
            float3 sum=c*disc*(1-hide)+ice*hide;
            float cover=1-(1-disc)*(1-hide);
            return float4(sum*(.06+.94*_HouseLights),cover);
        }
        ENDCG
    }
 }
}
