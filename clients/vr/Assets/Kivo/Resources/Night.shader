Shader "Kivo/Night" {
 // _Painted: 1 is the plaster sky of a picture palace, 0 is open country.
 Properties { _Painted("Painted",Float)=0 }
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
        struct Input { float4 vertex:POSITION; UNITY_VERTEX_INPUT_INSTANCE_ID };
        struct Output { float4 pos:SV_POSITION; float3 d:TEXCOORD0; UNITY_VERTEX_OUTPUT_STEREO };
        float _HouseLights,_Painted;
        Output vert(Input i) {
            Output o;
            UNITY_SETUP_INSTANCE_ID(i);
            UNITY_INITIALIZE_OUTPUT(Output,o);
            UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
            o.pos=UnityObjectToClipPos(i.vertex);
            o.d=i.vertex.xyz;
            return o;
        }
        float3 hash3(float3 p) {
            p=frac(p*float3(.1031,.1030,.0973));
            p+=dot(p,p.yxz+33.33);
            return frac((p.xxy+p.yxx)*p.zyx);
        }
        float noise(float3 q) {
            float3 p=floor(q),s=frac(q);
            s=s*s*(3-2*s);
            float4 a=float4(hash3(p).x,hash3(p+float3(1,0,0)).x,hash3(p+float3(0,1,0)).x,hash3(p+float3(1,1,0)).x);
            float4 b=float4(hash3(p+float3(0,0,1)).x,hash3(p+float3(1,0,1)).x,hash3(p+float3(0,1,1)).x,hash3(p+1).x);
            a=lerp(a,b,s.z);
            return lerp(lerp(a.x,a.y,s.x),lerp(a.z,a.w,s.x),s.y);
        }
        // One star per cell, never drawn smaller than a pixel so it cannot sparkle as the head moves.
        float3 stars(float3 d,float cells,float share,float size,float pixel) {
            float3 id=floor(d*cells);
            float3 r=hash3(id+cells);
            if (r.x>share) return 0;
            float3 at=normalize((id+.3+.4*hash3(id+91.7))/cells);
            float reach=max(size,pixel*.85);
            float s=saturate(1-length(d-at)/reach);
            float power=(.1+pow(r.y,7)*4.5)*(size*size)/(reach*reach);
            return s*s*power*lerp(float3(1,.79,.58),float3(.68,.83,1),r.z);
        }
        float4 frag(Output i):SV_Target {
            float3 d=normalize(i.d);
            float pixel=length(fwidth(d));
            float up=d.y;
            float dimmed=.3+.7*_HouseLights;
            float3 c;
            float cloud=noise(d*3.1+4)*.6+noise(d*7.3)*.28+noise(d*16)*.12;
            if (_Painted>.5) {
                c=lerp(float3(.030,.034,.105),float3(.0035,.0065,.026),smoothstep(-.02,.62,up));
                c+=float3(.085,.036,.050)*exp2(-7*max(0,up+.02))*(.6+.6*cloud);
                c*=.72+.66*smoothstep(.38,.72,cloud);
            } else {
                c=lerp(float3(.016,.021,.043),float3(.0015,.003,.0105),smoothstep(0,.5,up));
                // A small town beyond the hills, and the galaxy overhead.
                c+=float3(.115,.052,.022)*exp2(-13*max(0,up))*pow(saturate(dot(normalize(d.xz+1e-4),normalize(float2(-.85,.6)))*.5+.5),7);
                float band=dot(d,normalize(float3(.62,.34,-.55)));
                float dust=smoothstep(.36,.68,noise(d*5.2+2)*.62+noise(d*13)*.38);
                c+=float3(.017,.018,.027)*exp2(-band*band*26)*(.25+1.3*(1-dust))*smoothstep(-.02,.3,up);
            }
            float veil=smoothstep(.0,.2,up);
            float3 points=stars(d,23,.30,.0027,pixel)+stars(d.zxy,51,.22,.0015,pixel)*.8;
            if (_Painted<.5) points+=stars(d.yzx,97,.26,.0010,pixel)*.8;
            c+=points*veil*(_Painted>.5?.62:.85);
            if (_Painted<.5) {
                // Two ridges of dark hills, the nearer one wooded.
                float a=atan2(d.x,d.z);
                float far=.052+.03*noise(float3(a*2.3,3,1))+.012*noise(float3(a*9,1,5));
                float near=.018+.026*noise(float3(a*3.7,8,2))+.011*noise(float3(a*52,2,2));
                c=lerp(c,float3(.0065,.0085,.017),smoothstep(far+pixel,far-pixel,up));
                c=lerp(c,float3(.0022,.0032,.0052),smoothstep(near+pixel,near-pixel,up));
            }
            c*=dimmed;
            float speck=frac(sin(dot(i.pos.xy,float2(12.9898,78.233)))*43758.5453);
            c+=(speck-.5)*(.0012+.011*sqrt(saturate(c.b)));
            return float4(max(0,c),1);
        }
        ENDCG
    }
 }
}
