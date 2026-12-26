Shader "Kivo/Regolith" {
 SubShader {
  Pass {
   CGPROGRAM
   #pragma vertex vert
   #pragma fragment frag
   #pragma multi_compile_instancing
   #include "UnityCG.cginc"
   struct Input {float4 vertex:POSITION; float3 normal:NORMAL; float4 tint:COLOR; UNITY_VERTEX_INPUT_INSTANCE_ID};
   struct Output {float4 pos:SV_POSITION; float3 p:TEXCOORD0; float3 n:TEXCOORD1; half2 shade:TEXCOORD2; UNITY_VERTEX_OUTPUT_STEREO};
   float _HouseLights;
   Output vert(Input i) {
    Output o;
    UNITY_SETUP_INSTANCE_ID(i);
    UNITY_INITIALIZE_OUTPUT(Output,o);
    UNITY_INITIALIZE_VERTEX_OUTPUT_STEREO(o);
    o.pos=UnityObjectToClipPos(i.vertex);
    o.p=i.vertex.xyz; o.n=i.normal; o.shade=i.tint.rg;
    return o;
   }
   float grain(float2 uv) {
    float3 p=frac(floor(uv).xyx*.1031);
    p+=dot(p,p.yzx+33.33);
    return frac((p.x+p.y)*p.z);
   }
   half4 frag(Output i):SV_Target {
    float2 uv=i.p.xz+i.p.y*float2(.42,.75);
    float dist=length(i.p);
    half rough=(grain(uv*114)-.5)*saturate(1-dist*.13)+(grain(uv*33)-.5)*saturate(1-dist*.035)*.42;
    half3 N=normalize(i.n);
    half direct=saturate(dot(N,half3(-.976,.22,0))+.12*rough)*smoothstep(.26,.86,i.shade.x);
    half3 light=half3(.026,.034,.055)*(.58+.42*N.y)+half3(.97,.924,.88)*direct;
    return half4(light*(.57+.23*rough)*i.shade.y*(_HouseLights+.055),1);
   }
   ENDCG
  }
 }
}
