Shader "Kivo/Hall" {
 Properties {
    _Look("Mottle, film light, polish, sheen",Vector)=(.2,1,0,0)
    _Feel("Metal, pattern, roughness",Vector)=(0,0,2,0)
    [HideInInspector] _Cull("Cull",Float)=2
 }
 SubShader {
    Pass {
        Cull [_Cull]
        CGPROGRAM
        #pragma vertex vert
        #pragma fragment frag
        #pragma target 3.0
        #pragma multi_compile_instancing
        #include "UnityCG.cginc"
        struct Input {
            float4 vertex:POSITION; float3 normal:NORMAL; float4 tint:COLOR;
            float3 uv:TEXCOORD0; float4 light:TEXCOORD1;
            UNITY_VERTEX_INPUT_INSTANCE_ID
        };
        struct Output {
            float4 pos:SV_POSITION; float3 p:TEXCOORD0; float3 n:TEXCOORD1;
            float3 tint:TEXCOORD2; float4 light:TEXCOORD3; float3 uv:TEXCOORD4; float3 eye:TEXCOORD5;
            UNITY_VERTEX_OUTPUT_STEREO
        };
        float4 _Look,_Feel;
        float _HouseLights;
        float3 _Flame; // Colour of every fire this instant.
        sampler2D _ScreenGlow;
        float4 _ScreenShape; // centre height, distance, width, height

        Output vert(Input i) {
            Output o;
            UNITY_SETUP_INSTANCE_ID(i);
            UNITY_INITIALIZE_OUTPUT(Output,o);
            UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
            o.pos=UnityObjectToClipPos(i.vertex);
            o.p=i.vertex.xyz;
            o.n=i.normal;
            o.tint=GammaToLinearSpace(i.tint.rgb);
            o.light=i.light;
            o.uv=i.uv;
            o.eye=mul(unity_WorldToObject,float4(_WorldSpaceCameraPos,1)).xyz-i.vertex.xyz;
            return o;
        }
        float hash(float2 uv) {
            float3 p=frac(uv.xyx*.1031);
            p+=dot(p,p.yzx+33.33);
            return frac((p.x+p.y)*p.z);
        }
        float noise(float2 uv) {
            float2 p=floor(uv),s=frac(uv);
            s=s*s*(3-2*s);
            return lerp(lerp(hash(p),hash(p+float2(1,0)),s.x),lerp(hash(p+float2(0,1)),hash(p+1),s.x),s.y);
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
        // What a polished surface sees of the picture along a ray.
        float3 mirror(float3 p,float3 ray,float rough) {
            float2 hit=(p+ray*(_ScreenShape.y-p.z)/max(ray.z,.03)).xy;
            float2 uv=float2(hit.x/_ScreenShape.z+.5,(hit.y-_ScreenShape.x)/_ScreenShape.w+.5);
            float soft=.05+.05*rough;
            float2 edge=smoothstep(-soft,soft,uv)*smoothstep(-soft,soft,1-uv);
            return tex2Dlod(_ScreenGlow,float4(saturate(uv),0,rough)).rgb*edge.x*edge.y*step(.03,ray.z);
        }
        float4 frag(Output i):SV_Target {
            float3 p=i.p,n=normalize(i.n),eye=normalize(i.eye);
            float2 uv=i.uv.xy;
            float footprint=max(length(ddx(uv)),length(ddy(uv)));
            float close=saturate(1.2-footprint*26);
            float3 albedo=i.tint;
            float pattern=_Feel.y;
            float ao=i.light.a;
            if (pattern>.5 && pattern<1.5) {
                // Reeded plaster: shallow upright flutes.
                float wave=uv.x*20.944*max(1,_Feel.w);
                float fade=saturate(1.3-footprint*7*max(1,_Feel.w));
                n=normalize(n+cross(n,float3(0,1,0))*sin(wave)*.5*fade);
                albedo*=1-.32*fade*saturate(-cos(wave));
            } else if (pattern>1.5 && pattern<2.5) {
                // Woven carpet: small interlocking fans, two close tones.
                float2 q=uv*1.6; q.x+=.5*fmod(floor(q.y),2);
                float2 f=frac(q)-float2(.5,0);
                float r=length(f);
                float ring=smoothstep(.055,.03,abs(r-.42))+smoothstep(.045,.02,abs(r-.26));
                albedo=lerp(albedo,albedo*float3(2.1,1.7,1.0),ring*.42*saturate(1.3-footprint*5));
            } else if (pattern>2.5 && pattern<3.5) {
                // Gravel.
                float g=hash(floor(uv*46))*.6+noise(uv*17)*.5;
                albedo*=lerp(1,.45+g,saturate(1.3-footprint*30));
                albedo*=.72+.5*noise(uv*.55);
            } else if (pattern>3.5 && pattern<4.5) {
                // Timber.
                float bend=noise(uv*float2(1.1,.6))*2;
                albedo*=.62+.55*noise(float2(uv.x*38*close+bend*4,uv.y*1.7+bend))+.16*noise(uv*float2(120,5))*close;
            } else if (pattern>5.5) {
                // Desert rock: bands of rust, rose and sand that dip and pinch.
                float h=p.y+noise(p.xz*.11)*1.7+noise(p.xz*.6+p.y*.4)*.22;
                float band=noise(float2(h*1.25,3))*.6+noise(float2(h*4.6,9))*.4;
                albedo*=lerp(float3(.72,.5,.46),float3(1.18,1.12,1.0),smoothstep(.25,.75,band));
                albedo*=1-.3*smoothstep(.62,.7,noise(float2(h*7.3,21)))*saturate(1.3-footprint*3);
                albedo*=.86+.28*lerp(.5,noise(float2(uv.x*2.6,uv.y*13)),saturate(1.2-footprint*8));
            } else if (pattern>4.5) {
                // Picnic check.
                float2 g=smoothstep(.46,.5,abs(frac(uv*3.2)-.5)+.23);
                albedo*=.42+.55*g.x+.55*g.y;
            }
            float tone=noise(uv*.83+7)*.55+noise(uv*3.3)*.3+lerp(.5,noise(uv*41),close)*.3-.575;
            albedo*=1+_Look.x*tone*1.6;

            float3 house=(i.light.rgb+_Flame*i.uv.z)*(.09+1.06*_HouseLights);
            float3 film=screenLight(p,n)*ao*_Look.y;
            float facing=saturate(dot(n,eye));
            float rim=pow(1-facing,3);
            float3 c=albedo*(house+film);
            // Pile catches light at grazing angles.
            c+=(albedo*.8+.012)*(house+film)*rim*_Look.w;
            float3 ray=reflect(-eye,n);
            float glint=_Look.z*(.06+.94*pow(1-facing,4));
            glint=lerp(glint,_Look.z,_Feel.x);
            float3 seen=mirror(p,ray,_Feel.z)*lerp(.35,1,ao);
            float warm=pow(saturate(ray.y*.5+.55),3)*1.4+pow(saturate(1-abs(ray.y-.15)*2.2),6)*2.2;
            seen+=house*lerp(.1,warm,_Feel.x);
            c+=seen*glint*lerp(1,albedo*3.2,_Feel.x);
            // A dither step hides banding across dark walls.
            c+=(hash(i.pos.xy)-.5)*(.0012+.011*sqrt(saturate(c.g)));
            return float4(max(0,c),1);
        }
        ENDCG
    }
 }
}
