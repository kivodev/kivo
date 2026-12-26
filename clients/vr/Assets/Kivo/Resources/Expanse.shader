Shader "Kivo/Expanse" {
 // Open ground, either lunar dust or wind-blown sand. Long shadows are baked per vertex.
 Properties {
    _Tone("Ground",Vector)=(.4,.39,.38,0) _Sun("Sunlight",Vector)=(1,1,1,0) _Toward("Toward the sun",Vector)=(0,1,0,0)
    _Sky("Sky light",Vector)=(.02,.02,.03,0) _Fill("Soft light from behind",Vector)=(0,0,0,0)
    _Haze("Distance, density",Vector)=(0,0,0,0) _Sand("Sand",Float)=0
 }
 SubShader {
    Pass {
        CGPROGRAM
        #pragma vertex vert
        #pragma fragment frag
        #pragma target 3.0
        #pragma multi_compile_instancing
        #include "UnityCG.cginc"
        #include "Stars.cginc"
        struct Input { float4 vertex:POSITION; float3 normal:NORMAL; float2 uv:TEXCOORD0; UNITY_VERTEX_INPUT_INSTANCE_ID };
        struct Output { float4 pos:SV_POSITION; float3 p:TEXCOORD0; float3 n:TEXCOORD1; float sun:TEXCOORD2; UNITY_VERTEX_OUTPUT_STEREO };
        float4 _Tone,_Sun,_Toward,_Sky,_Fill,_Haze,_ScreenShape;
        float _Sand,_HouseLights;
        sampler2D _ScreenGlow;
        Output vert(Input i) {
            Output o;
            UNITY_SETUP_INSTANCE_ID(i);
            UNITY_INITIALIZE_OUTPUT(Output,o);
            UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
            o.pos=UnityObjectToClipPos(i.vertex);
            o.p=i.vertex.xyz; o.n=i.normal; o.sun=i.uv.x;
            return o;
        }
        // Slope of smooth value noise.
        float2 slope(float2 q) {
            float2 b=floor(q),f=frac(q),u=f*f*(3-2*f),du=6*f*(1-f);
            float A=hash3(float3(b,2)).x,B=hash3(float3(b+float2(1,0),2)).x,C=hash3(float3(b+float2(0,1),2)).x,D=hash3(float3(b+1,2)).x;
            return du*(float2(B-A,C-A)+(A-B-C+D)*u.yx);
        }
        // Small old craters, one to a cell, most of them barely there.
        float2 pits(float2 q) {
            float3 r=hash3(float3(floor(q),7));
            float2 v=frac(q)-.5-(r.xy-.5)*.34;
            float size=.07+.24*r.z*r.z*r.z,l=length(v)+1e-4,e=l/size;
            float bowl=e*smoothstep(1.12,.80,e),rim=-exp2(-(e-1)*4.5)*smoothstep(.88,1.15,e);
            return v/l*(bowl*.62+rim*.30)*(.35+.65*r.x)*step(.25,r.y);
        }
        // The picture as three upright panels of light, each in its own average colour.
        float3 screenLight(float3 p,float3 n) {
            float3 sum=0;
            float area=_ScreenShape.z*_ScreenShape.w/3;
            for (int k=0;k<3;k++) {
                float3 to=float3((k-1)*_ScreenShape.z/3,_ScreenShape.x,_ScreenShape.y)-p;
                float d2=dot(to,to);
                to/=sqrt(d2);
                float3 c=tex2Dlod(_ScreenGlow,float4((k+.5)/3,.5,0,4.2)).rgb;
                sum+=c*saturate(dot(n,to)*.88+.12)*saturate(to.z*1.1+.04)/(d2+area*.32);
            }
            return sum*area*.32;
        }
        float4 frag(Output i):SV_Target {
            float3 p=i.p;
            float2 q=p.xz;
            float dist=length(q),foot=length(fwidth(q))+1e-5;
            float2 g=0;
            float tone=1;
            if (_Sand<.5) {
                g+=slope(q*.10+1)*.34+slope(q*.31+6)*.20*saturate(1.6-foot*.3);
                g+=slope(q*1.1+3)*.055*saturate(1.5-foot*1.1);
                g+=slope(q*3.7)*.070*saturate(1.5-foot*3.7);
                g+=slope(q*13)*.085*saturate(1.5-foot*13);
                g+=slope(q*47)*.095*saturate(1.5-foot*47);
                g+=pits(q*.23+5)*saturate(1.6-foot*.9)+pits(q*.71)*saturate(1.6-foot*2.4)+pits(q*2.3+9)*.8*saturate(1.6-foot*8);
                tone=.80+.24*noise2(q*.09)+.16*noise2(q*.8);
            } else {
                // Wind ripples wander, fork and fade on steep faces.
                float bend=noise2(q*.35)*5+noise2(q*1.3)*1.5;
                float phase=dot(q,float2(.42,.91))*44+bend*2.6;
                float ripple=cos(phase)+.35*cos(phase*2+1);
                g+=float2(.42,.91)*ripple*.046*saturate(1.25-foot*17)*smoothstep(.18,.80,noise2(q*.33+8))*smoothstep(.80,.95,normalize(i.n).y);
                g+=slope(q*.9)*.016*saturate(1.4-foot*2)+slope(q*70)*.05*saturate(1.4-foot*70);
                tone=.90+.14*noise2(q*.12)+.08*noise2(q*1.7);
            }
            float3 n=normalize(normalize(i.n)-float3(g.x,0,g.y));
            float sun=saturate(dot(n,_Toward.xyz))*smoothstep(.02,.98,i.sun);
            // Distant ground beyond the picture stays in shade, whatever the hills do.
            sun*=lerp(1,smoothstep(.12,.50,1-p.z/max(dist,1)),smoothstep(30,80,dist));
            float back=saturate(dot(n,normalize(float3(.62,.34,-.70))));
            float3 light=_Sky.rgb*(.55+.45*n.y)+_Fill.rgb*back+_Sun.rgb*sun;
            float3 c=_Tone.rgb*tone*light*(.10+.90*_HouseLights);
            c+=_Tone.rgb*tone*screenLight(p,n)*1.5;
            c=lerp(c,_Haze.rgb*(.22+.78*_HouseLights),1-exp2(-dist*_Haze.w));
            float speck=frac(sin(dot(i.pos.xy,float2(12.9898,78.233)))*43758.5453);
            c+=(speck-.5)*(.0010+.010*sqrt(saturate(c.g)));
            return float4(max(0,c),1);
        }
        ENDCG
    }
 }
}
