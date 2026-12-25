Shader "Kivo/Dusk" {
 SubShader {
    Tags { "Queue"="Background" }
    Cull Front ZWrite Off
    Pass {
        CGPROGRAM
        #pragma vertex vert
        #pragma fragment frag
        #pragma multi_compile_instancing
        #include "UnityCG.cginc"
        struct Input { float4 vertex:POSITION; UNITY_VERTEX_INPUT_INSTANCE_ID };
        struct Output { float4 pos:SV_POSITION; float3 direction:TEXCOORD0; UNITY_VERTEX_OUTPUT_STEREO };
        float _HouseLights;
        Output vert(Input i) {
            Output o;
            UNITY_SETUP_INSTANCE_ID(i);
            UNITY_INITIALIZE_OUTPUT(Output,o);
            UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
            o.pos=UnityObjectToClipPos(i.vertex);
            o.direction=i.vertex.xyz;
            return o;
        }
        float noise(float x) {
            float2 p=frac((floor(x)+float2(0,1))*.1031);
            p*=p+33.33;
            p=frac(p*(p+1));
            return lerp(p.x,p.y,smoothstep(0,1,frac(x)));
        }
        float rangeHeight(float x) {
            return .11*noise(x)+.054*noise(x*3)+.022*noise(x*12)+.009*noise(x*50);
        }
        float4 frag(Output i):SV_Target {
            float3 d=normalize(i.direction);
            float x=atan2(d.z,d.x)*6;
            float horizon=d.y+.045;
            float h=abs(horizon);
            float shimmer=noise(h*470+x*.38);
            if (horizon<0) h+=.014*shimmer;
            float sun=pow(saturate(dot(d,normalize(float3(-1,.072,.28)))),22);
            float3 c=lerp(float3(1,.56,.31),float3(.091,.151,.284),smoothstep(.01,.46,h));
            c+=sun*float3(.75,.282,.09);
            c=lerp(c,float3(.372,.29,.29),step(h,.088+rangeHeight(x+22)));
            c=lerp(c,float3(.164,.162,.227),step(h,.047+rangeHeight(x*1.52)*.67));
            c=lerp(c,float3(.042,.068,.119),step(h,rangeHeight(x*2.41+9)*.49));
            if (horizon<0) c=c*.5+float3(.06,.078,.12)+shimmer*sun*.064;
            return float4(c*(.11+.83*_HouseLights),1);
        }
        ENDCG
    }
 }
}
